package replysources

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

var ErrReplySourceConflict = errors.New("reply source changed; review it again")
var ErrNotFound = errors.New("reply source or fact not found")
var ErrInvalidInput = errors.New("invalid reply source")

type CatalogFacts interface {
	Resolve(context.Context, *sql.Tx, identity.WorkspaceID, *ReplySource) error
}

type Service struct {
	db    *sql.DB
	auth  *identity.Service
	facts CatalogFacts
}

func NewService(db *sql.DB, auth *identity.Service) *Service {
	return &Service{db: db, auth: auth}
}

func (s *Service) SetCatalogFacts(facts CatalogFacts) {
	s.facts = facts
}

type ReplySource struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Question      string `json:"question"`
	Answer        string `json:"answer"`
	EntryID       *int64 `json:"entryId,omitempty"`
	PriceID       *int64 `json:"priceId,omitempty"`
	Revision      int64  `json:"revision"`
	Status        string `json:"status"`
	Content       string `json:"content"`
	EntryRevision *int64 `json:"entryRevision,omitempty"`
	PriceRevision *int64 `json:"priceRevision,omitempty"`
}

type ReplySourceInput struct {
	Kind     string `json:"kind"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	EntryID  *int64 `json:"entryId,omitempty"`
	PriceID  *int64 `json:"priceId,omitempty"`
}

func (s *Service) replySourceAuthorize(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, identity.WorkspaceUpdate)
	if err != nil {
		return err
	}
	if principal.Role != identity.Owner && principal.Role != identity.Admin {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) replySourceFactAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, kind string) error {
	permissions := []identity.Permission{}
	if kind != "answer" {
		permissions = append(permissions, "catalog_entries:read")
	}
	if kind == "catalog_price" {
		permissions = append(permissions, "prices:read", "currencies:read")
	}
	for _, permission := range permissions {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil {
			return err
		}
		if !plan.Allows(identity.ResourceAttributes{}) {
			return identity.ErrForbidden
		}
	}
	return nil
}

func (s *Service) replySourceContent(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, source *ReplySource) error {
	if source.Kind == "answer" {
		content, err := json.Marshal(struct {
			Question string `json:"question"`
			Answer   string `json:"answer"`
		}{source.Question, source.Answer})
		if err != nil {
			return err
		}
		source.Content = string(content)
		return nil
	}
	if err := s.replySourceFactAccess(ctx, tx, actor, workspace, source.Kind); err != nil {
		return err
	}
	if s.facts == nil {
		return identity.ErrForbidden
	}
	return s.facts.Resolve(ctx, tx, workspace, source)
}

func validReplySource(input ReplySourceInput) bool {
	switch input.Kind {
	case "answer":
		return strings.TrimSpace(input.Question) != "" && strings.TrimSpace(input.Answer) != "" && len(input.Question) <= 2000 && len(input.Answer) <= 10000 && input.EntryID == nil && input.PriceID == nil
	case "catalog_entry":
		return input.EntryID != nil && *input.EntryID > 0 && input.PriceID == nil && input.Question == "" && input.Answer == ""
	case "catalog_price":
		return input.EntryID != nil && *input.EntryID > 0 && input.PriceID != nil && *input.PriceID > 0 && input.Question == "" && input.Answer == ""
	default:
		return false
	}
}

func (s *Service) SaveReplySource(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, sourceID, revision int64, input ReplySourceInput) (int64, error) {
	if !validReplySource(input) {
		return 0, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := s.replySourceAuthorize(ctx, tx, actor, workspace); err != nil {
		return 0, err
	}
	if sourceID != 0 {
		if _, err := s.replySourceInTx(ctx, tx, actor, workspace, sourceID); err != nil {
			return 0, err
		}
	}
	source := ReplySource{Kind: input.Kind, Question: input.Question, Answer: input.Answer, EntryID: input.EntryID, PriceID: input.PriceID}
	if err := s.replySourceContent(ctx, tx, actor, workspace, &source); err != nil {
		return 0, err
	}
	if sourceID == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO reply_sources (workspace_id, kind, question, answer, catalog_entry_id, catalog_price_id) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, workspace, input.Kind, input.Question, input.Answer, input.EntryID, input.PriceID).Scan(&sourceID)
	} else {
		var result sql.Result
		result, err = tx.ExecContext(ctx, `UPDATE reply_sources SET kind=$1, question=$2, answer=$3, catalog_entry_id=$4, catalog_price_id=$5, revision=revision+1 WHERE workspace_id=$6 AND id=$7 AND revision=$8 AND archived_at IS NULL`, input.Kind, input.Question, input.Answer, input.EntryID, input.PriceID, workspace, sourceID, revision)
		if err == nil {
			var n int64
			n, err = result.RowsAffected()
			if err == nil && n != 1 {
				return 0, ErrReplySourceConflict
			}
		}
	}
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return sourceID, nil
}

func (s *Service) replySourceInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sourceID int64) (ReplySource, error) {
	var source ReplySource
	var archived sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, kind, question, answer, catalog_entry_id, catalog_price_id, revision, archived_at FROM reply_sources WHERE workspace_id=$1 AND id=$2`, workspace, sourceID).Scan(&source.ID, &source.Kind, &source.Question, &source.Answer, &source.EntryID, &source.PriceID, &source.Revision, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return source, ErrNotFound
	}
	if err != nil {
		return source, err
	}
	if err := s.replySourceFactAccess(ctx, tx, actor, workspace, source.Kind); err != nil {
		return source, err
	}
	if archived.Valid {
		source.Status = "Archived"
		return source, nil
	}
	err = s.replySourceContent(ctx, tx, actor, workspace, &source)
	if errors.Is(err, ErrNotFound) {
		source.Status = "Stale"
		return source, nil
	}
	if err != nil {
		return source, err
	}
	var revision int64
	var entryRevision, priceRevision sql.NullInt64
	var content string
	err = tx.QueryRowContext(ctx, `SELECT source_revision, catalog_entry_revision, catalog_price_revision, content FROM reply_source_approvals WHERE workspace_id=$1 AND source_id=$2 ORDER BY id DESC LIMIT 1`, workspace, sourceID).Scan(&revision, &entryRevision, &priceRevision, &content)
	if errors.Is(err, sql.ErrNoRows) {
		source.Status = "Draft"
		return source, nil
	}
	if err != nil {
		return source, err
	}
	if revision == source.Revision && nullableRevisionEqual(entryRevision, source.EntryRevision) && nullableRevisionEqual(priceRevision, source.PriceRevision) && content == source.Content {
		source.Status = "Approved"
	} else {
		source.Status = "Stale"
	}
	return source, nil
}

func nullableRevisionEqual(saved sql.NullInt64, current *int64) bool {
	return (!saved.Valid && current == nil) || (saved.Valid && current != nil && saved.Int64 == *current)
}

func (s *Service) PreviewReplySource(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, sourceID int64) (ReplySource, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return ReplySource{}, err
	}
	defer tx.Rollback()
	if err := s.replySourceAuthorize(ctx, tx, actor, workspace); err != nil {
		return ReplySource{}, err
	}
	source, err := s.replySourceInTx(ctx, tx, actor, workspace, sourceID)
	if err != nil {
		return ReplySource{}, err
	}
	if err := tx.Commit(); err != nil {
		return ReplySource{}, err
	}
	return source, nil
}

func (s *Service) ApproveReplySource(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, preview ReplySource) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.replySourceAuthorize(ctx, tx, actor, workspace); err != nil {
		return err
	}
	current, err := s.replySourceInTx(ctx, tx, actor, workspace, preview.ID)
	if err != nil {
		return err
	}
	if current.Status == "Archived" || current.Content == "" || current.Revision != preview.Revision || current.Content != preview.Content || !nullableRevisionEqual(sql.NullInt64{Int64: valueOrZero(preview.EntryRevision), Valid: preview.EntryRevision != nil}, current.EntryRevision) || !nullableRevisionEqual(sql.NullInt64{Int64: valueOrZero(preview.PriceRevision), Valid: preview.PriceRevision != nil}, current.PriceRevision) {
		return ErrReplySourceConflict
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO reply_source_approvals (workspace_id, source_id, source_revision, catalog_entry_revision, catalog_price_revision, content, actor_user_id, approved_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, workspace, current.ID, current.Revision, current.EntryRevision, current.PriceRevision, current.Content, actor.UserID, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func valueOrZero(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func (s *Service) ArchiveReplySource(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, sourceID, revision int64) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.replySourceAuthorize(ctx, tx, actor, workspace); err != nil {
		return err
	}
	if _, err := s.replySourceInTx(ctx, tx, actor, workspace, sourceID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE reply_sources SET archived_at=$1, revision=revision+1 WHERE workspace_id=$2 AND id=$3 AND revision=$4 AND archived_at IS NULL`, time.Now().UTC().Format(time.RFC3339Nano), workspace, sourceID, revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrReplySourceConflict
	}
	return tx.Commit()
}
