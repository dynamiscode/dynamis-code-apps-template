package clients

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

var ErrReviewCaseConflict = errors.New("review case changed or request key was reused")

type ReviewCaseID int64

func (v ReviewCaseID) String() string               { return id.EncodeKey(id.TypeReviewCase, int64(v)) }
func (v ReviewCaseID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseReviewCaseID(value string) (ReviewCaseID, error) {
	key, err := id.DecodeKey(id.TypeReviewCase, value)
	return ReviewCaseID(key), err
}

type ReviewCaseInput struct {
	ClientID   ClientID
	AssigneeID identity.UserID
	SourceID   *TimelineEntryID
	Reason     string
	NextAction string
	RequestKey string
}

type ReviewCase struct {
	ID           ReviewCaseID     `json:"id"`
	ClientID     ClientID         `json:"clientId"`
	ClientName   string           `json:"clientName,omitempty"`
	AssigneeID   identity.UserID  `json:"assigneeId"`
	CreatedByID  *identity.UserID `json:"createdById"`
	ResolvedByID *identity.UserID `json:"resolvedById"`
	SourceID     *TimelineEntryID `json:"sourceId"`
	Reason       string           `json:"reason"`
	NextAction   string           `json:"nextAction"`
	CreatedAt    string           `json:"createdAt"`
	Resolution   string           `json:"resolution"`
	ResolvedAt   string           `json:"resolvedAt"`
}

func reviewText(value string, max int) bool {
	return value != "" && utf8.ValidString(value) && utf8.RuneCountInString(value) <= max
}

func (s *Service) reviewCaseInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, caseID ReviewCaseID, permission identity.Permission) (ReviewCase, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
	if err != nil {
		return ReviewCase{}, err
	}
	var value ReviewCase
	var assignee, source, creator, resolver sql.NullInt64
	var resolution, resolvedAt sql.NullString
	err = s.queryRow(ctx, tx, `SELECT c.id, c.client_id, c.assignee_id, c.source_timeline_entry_id, c.created_by_user_id, c.reason, c.next_action, c.created_at, r.actor_user_id, r.note, r.created_at FROM review_cases c LEFT JOIN review_case_resolutions r ON r.case_id = c.id AND r.workspace_id = c.workspace_id WHERE c.workspace_id = ? AND c.id = ?`, workspaceID, caseID).Scan(&value.ID, &value.ClientID, &assignee, &source, &creator, &value.Reason, &value.NextAction, &value.CreatedAt, &resolver, &resolution, &resolvedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ReviewCase{}, ErrNotFound
	}
	if err != nil {
		return ReviewCase{}, err
	}
	if assignee.Valid {
		value.AssigneeID = identity.UserID(assignee.Int64)
	}
	if !plan.Allows(identity.ResourceAttributes{AssignedTo: value.AssigneeID}) {
		return ReviewCase{}, ErrNotFound
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, value.ClientID, clientRead)
	if err != nil {
		return ReviewCase{}, err
	}
	value.ClientName = client.DisplayName
	if source.Valid {
		sourceID := TimelineEntryID(source.Int64)
		value.SourceID = &sourceID
	}
	if resolution.Valid {
		value.Resolution = resolution.String
	}
	if resolvedAt.Valid {
		value.ResolvedAt = resolvedAt.String
	}
	readMembers, _ := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	if !readMembers && value.AssigneeID != actor.UserID {
		value.AssigneeID = 0
	}
	if creator.Valid && (readMembers || creator.Int64 == int64(actor.UserID)) {
		user := identity.UserID(creator.Int64)
		value.CreatedByID = &user
	}
	if resolver.Valid && (readMembers || resolver.Int64 == int64(actor.UserID)) {
		user := identity.UserID(resolver.Int64)
		value.ResolvedByID = &user
	}
	return value, nil
}

// ListReviewCases returns only cases whose client and case are currently readable.
func (s *Service) ListReviewCases(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, assigneeID identity.UserID, resolved bool, limit, page int) ([]ReviewCase, error) {
	if limit < 1 || limit > 100 || page < 1 || page > MaxListPage {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	cases, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "review_cases:read")
	if err != nil {
		return nil, err
	}
	clients, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	if err != nil {
		return nil, err
	}
	readMembers, _ := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	if assigneeID != 0 && assigneeID != actor.UserID && !readMembers {
		return nil, identity.ErrForbidden
	}
	clientSQL, clientArgs := clientPredicate(clients)
	var alternatives []string
	var caseArgs []any
	for _, grant := range cases.Grants {
		if len(grant) == 0 {
			alternatives = []string{"1 = 1"}
			caseArgs = nil
			break
		}
		valid := true
		for _, condition := range grant {
			if condition != identity.RoleConditionAssignedToCurrentMember {
				valid = false
			}
		}
		if valid {
			alternatives = append(alternatives, "c.assignee_id = ?")
			caseArgs = append(caseArgs, cases.UserID)
		}
	}
	if len(alternatives) == 0 {
		return nil, identity.ErrForbidden
	}
	query := `SELECT c.id FROM review_cases c LEFT JOIN review_case_resolutions r ON r.case_id = c.id AND r.workspace_id = c.workspace_id WHERE c.workspace_id = ? AND c.client_id IN (SELECT id FROM clients WHERE workspace_id = ? AND ` + clientSQL + `) AND (` + strings.Join(alternatives, " OR ") + `)`
	args := []any{workspaceID, workspaceID}
	args = append(args, clientArgs...)
	args = append(args, caseArgs...)
	if clientID != 0 {
		query += ` AND c.client_id = ?`
		args = append(args, clientID)
	}
	if assigneeID != 0 {
		query += ` AND c.assignee_id = ?`
		args = append(args, assigneeID)
	}
	if resolved {
		query += ` AND r.id IS NOT NULL`
	} else {
		query += ` AND r.id IS NULL`
	}
	query += ` ORDER BY c.created_at DESC, c.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, (page-1)*limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
	if err != nil {
		return nil, err
	}
	var ids []ReviewCaseID
	for rows.Next() {
		var key ReviewCaseID
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, key)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	result := make([]ReviewCase, 0, len(ids))
	for _, key := range ids {
		value, err := s.reviewCaseInTx(ctx, tx, actor, workspaceID, key, "review_cases:read")
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) GetReviewCase(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, caseID ReviewCaseID) (ReviewCase, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return ReviewCase{}, err
	}
	defer tx.Rollback()
	value, err := s.reviewCaseInTx(ctx, tx, actor, workspaceID, caseID, "review_cases:read")
	if err != nil {
		return ReviewCase{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReviewCase{}, err
	}
	return value, nil
}

func (s *Service) CreateReviewCase(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ReviewCaseInput, audit identity.AuditContext) (ReviewCase, error) {
	input.Reason, input.NextAction, input.RequestKey = strings.TrimSpace(input.Reason), strings.TrimSpace(input.NextAction), strings.TrimSpace(input.RequestKey)
	if !reviewText(input.Reason, 2000) || !reviewText(input.NextAction, 2000) || !reviewText(input.RequestKey, 200) || input.AssigneeID == 0 {
		return ReviewCase{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ReviewCase{}, err
	}
	defer tx.Rollback()
	if err = s.admitMutation(ctx, tx, workspaceID); err != nil {
		return ReviewCase{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "review_cases:create")
	if err != nil || !plan.Allows(identity.ResourceAttributes{AssignedTo: input.AssigneeID}) {
		return ReviewCase{}, identity.ErrForbidden
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, input.ClientID, clientRead)
	if err != nil {
		return ReviewCase{}, err
	}
	assignee := identity.Principal{UserID: input.AssigneeID, WorkspaceID: workspaceID}
	assigneePlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, assignee, workspaceID, "review_cases:read")
	if err != nil || !assigneePlan.Allows(identity.ResourceAttributes{AssignedTo: input.AssigneeID}) {
		return ReviewCase{}, ErrInvalidInput
	}
	if _, err = s.authorizedClient(ctx, tx, assignee, workspaceID, client.ID, clientRead); err != nil {
		return ReviewCase{}, ErrInvalidInput
	}
	if input.SourceID != nil {
		var exists int
		if err = s.queryRow(ctx, tx, `SELECT 1 FROM client_timeline_entries WHERE workspace_id = ? AND client_id = ? AND id = ?`, workspaceID, input.ClientID, *input.SourceID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return ReviewCase{}, ErrInvalidInput
		} else if err != nil {
			return ReviewCase{}, err
		}
	}
	var key ReviewCaseID
	var originalClient ClientID
	var originalAssignee identity.UserID
	var originalSource, originalActor sql.NullInt64
	var reason, action string
	now := s.now().UTC()
	query := `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, source_timeline_entry_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (workspace_id, request_key) DO NOTHING RETURNING id`
	err = s.queryRow(ctx, tx, query, workspaceID, input.ClientID, input.AssigneeID, actor.UserID, input.SourceID, input.Reason, input.NextAction, input.RequestKey, formatTime(now)).Scan(&key)
	created := err == nil
	if errors.Is(err, sql.ErrNoRows) {
		err = s.queryRow(ctx, tx, `SELECT id, client_id, assignee_id, source_timeline_entry_id, created_by_user_id, reason, next_action FROM review_cases WHERE workspace_id = ? AND request_key = ?`, workspaceID, input.RequestKey).Scan(&key, &originalClient, &originalAssignee, &originalSource, &originalActor, &reason, &action)
		if err != nil {
			return ReviewCase{}, err
		}
		if !originalActor.Valid || originalActor.Int64 != int64(actor.UserID) || originalClient != input.ClientID || originalAssignee != input.AssigneeID || reason != input.Reason || action != input.NextAction || originalSource.Valid != (input.SourceID != nil) || (input.SourceID != nil && originalSource.Int64 != int64(*input.SourceID)) {
			return ReviewCase{}, ErrReviewCaseConflict
		}
	} else if err != nil {
		return ReviewCase{}, err
	}
	if created {
		if err = s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "review_case.created", action: "review_case.create", targetType: "review_case", targetKey: int64(key), metadata: "{}", at: now}); err != nil {
			return ReviewCase{}, err
		}
	}
	value, err := s.reviewCaseInTx(ctx, tx, actor, workspaceID, key, "review_cases:read")
	if err != nil {
		return ReviewCase{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReviewCase{}, err
	}
	return value, nil
}

func (s *Service) ResolveReviewCase(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, caseID ReviewCaseID, requestKey, note string, audit identity.AuditContext) (result ReviewCase, resultErr error) {
	defer func() {
		var state interface{ SQLState() string }
		if errors.As(resultErr, &state) && state.SQLState() == "40001" {
			resultErr = ErrReviewCaseConflict
		}
	}()
	requestKey, note = strings.TrimSpace(requestKey), strings.TrimSpace(note)
	if !reviewText(requestKey, 200) || !reviewText(note, 2000) {
		return ReviewCase{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ReviewCase{}, err
	}
	defer tx.Rollback()
	if err = s.admitMutation(ctx, tx, workspaceID); err != nil {
		return ReviewCase{}, err
	}
	if _, err = s.reviewCaseInTx(ctx, tx, actor, workspaceID, caseID, "review_cases:resolve"); err != nil {
		return ReviewCase{}, err
	}
	now := s.now().UTC()
	var inserted int64
	err = s.queryRow(ctx, tx, `INSERT INTO review_case_resolutions (workspace_id, case_id, actor_user_id, note, request_key, created_at) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING RETURNING id`, workspaceID, caseID, actor.UserID, note, requestKey, formatTime(now)).Scan(&inserted)
	if errors.Is(err, sql.ErrNoRows) {
		var savedKey, savedNote string
		var savedActor sql.NullInt64
		if err = s.queryRow(ctx, tx, `SELECT request_key, note, actor_user_id FROM review_case_resolutions WHERE workspace_id = ? AND case_id = ?`, workspaceID, caseID).Scan(&savedKey, &savedNote, &savedActor); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ReviewCase{}, ErrReviewCaseConflict
			}
			return ReviewCase{}, err
		}
		if savedKey != requestKey || savedNote != note || !savedActor.Valid || savedActor.Int64 != int64(actor.UserID) {
			return ReviewCase{}, ErrReviewCaseConflict
		}
	} else if err != nil {
		return ReviewCase{}, err
	} else {
		if err = s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "review_case.resolved", action: "review_case.resolve", targetType: "review_case", targetKey: int64(caseID), metadata: "{}", at: now}); err != nil {
			return ReviewCase{}, err
		}
	}
	value, err := s.reviewCaseInTx(ctx, tx, actor, workspaceID, caseID, "review_cases:read")
	if err != nil {
		return ReviewCase{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReviewCase{}, err
	}
	return value, nil
}
