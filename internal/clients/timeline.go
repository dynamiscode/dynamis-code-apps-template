package clients

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

var (
	ErrTimelineTextRequired = fmt.Errorf("%w: timeline text is required", ErrInvalidInput)
	ErrTimelineTextTooLong  = fmt.Errorf("%w: timeline text exceeds 2000 characters", ErrInvalidInput)
	ErrTimelineType         = fmt.Errorf("%w: unknown timeline type", ErrInvalidInput)
	ErrTimelineChannel      = fmt.Errorf("%w: unknown timeline channel", ErrInvalidInput)
	ErrTimelineCorrection   = fmt.Errorf("%w: correction must reference an entry of this client", ErrInvalidInput)
)

type TimelineEntryID int64

func (v TimelineEntryID) String() string               { return id.EncodeKey(id.TypeClientTimelineEntry, int64(v)) }
func (v TimelineEntryID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseTimelineEntryID(value string) (TimelineEntryID, error) {
	key, err := id.DecodeKey(id.TypeClientTimelineEntry, value)
	return TimelineEntryID(key), err
}

type TimelineInput struct {
	Type       string
	Channel    string
	Text       string
	Direction  string
	RequestKey string
	CorrectsID *TimelineEntryID
}

type TimelineEntry struct {
	ID         TimelineEntryID  `json:"id"`
	ClientID   ClientID         `json:"clientId"`
	AuthorID   *identity.UserID `json:"authorId"`
	Type       string           `json:"type"`
	Channel    string           `json:"channel"`
	Direction  string           `json:"direction,omitempty"`
	Text       string           `json:"text"`
	CorrectsID *TimelineEntryID `json:"correctsId"`
	CreatedAt  time.Time        `json:"createdAt"`
}

func (s *Service) AddTimelineEntry(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, input TimelineInput, audit identity.AuditContext) (TimelineEntry, error) {
	switch input.Type {
	case "note", "call", "visit", "document", "update", "change", "delay", "message":
	default:
		return TimelineEntry{}, ErrTimelineType
	}
	switch input.Channel {
	case "", "phone", "whatsapp", "email", "in_person", "other":
	default:
		return TimelineEntry{}, ErrTimelineChannel
	}
	if input.Type == "message" {
		if (input.Direction != "incoming" && input.Direction != "outgoing") || input.Channel == "" || len(input.RequestKey) == 0 || len(input.RequestKey) > 128 {
			return TimelineEntry{}, ErrInvalidInput
		}
	} else if input.Direction != "" || input.RequestKey != "" {
		return TimelineEntry{}, ErrInvalidInput
	}
	input.Text = strings.TrimSpace(input.Text)
	if input.Text == "" {
		return TimelineEntry{}, ErrTimelineTextRequired
	}
	if !utf8.ValidString(input.Text) {
		return TimelineEntry{}, ErrInvalidInput
	}
	if utf8.RuneCountInString(input.Text) > 2000 {
		return TimelineEntry{}, ErrTimelineTextTooLong
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return TimelineEntry{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return TimelineEntry{}, err
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientUpdate)
	if err != nil {
		return TimelineEntry{}, err
	}
	readable := s.readableClient(ctx, tx, actor, workspaceID, client)
	if input.CorrectsID != nil && !readable {
		return TimelineEntry{}, ErrNotFound
	}
	if input.CorrectsID != nil {
		var exists int
		err = s.queryRow(ctx, tx, `SELECT 1 FROM client_timeline_entries WHERE workspace_id = ? AND client_id = ? AND id = ?`, workspaceID, clientID, *input.CorrectsID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return TimelineEntry{}, ErrTimelineCorrection
		}
		if err != nil {
			return TimelineEntry{}, err
		}
	}
	now := s.now().UTC()
	entry := TimelineEntry{ClientID: clientID, AuthorID: &actor.UserID, Type: input.Type, Channel: input.Channel, Direction: input.Direction, Text: input.Text, CorrectsID: input.CorrectsID, CreatedAt: now}
	var requestKey any
	if input.RequestKey != "" {
		requestKey = input.RequestKey
	}
	err = s.queryRow(ctx, tx, `INSERT INTO client_timeline_entries (workspace_id, client_id, author_id, entry_type, channel, direction, text, corrects_id, created_at, request_key) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (workspace_id, client_id, request_key) WHERE request_key IS NOT NULL DO NOTHING RETURNING id`, workspaceID, clientID, actor.UserID, input.Type, input.Channel, input.Direction, input.Text, input.CorrectsID, formatTime(now), requestKey).Scan(&entry.ID)
	if errors.Is(err, sql.ErrNoRows) {
		var author, corrects sql.NullInt64
		var kind, channel, direction, text, created string
		err = s.queryRow(ctx, tx, `SELECT id, author_id, entry_type, channel, direction, text, corrects_id, created_at FROM client_timeline_entries WHERE workspace_id = ? AND client_id = ? AND request_key = ?`, workspaceID, clientID, input.RequestKey).Scan(&entry.ID, &author, &kind, &channel, &direction, &text, &corrects, &created)
		if err != nil {
			return TimelineEntry{}, err
		}
		if !author.Valid || identity.UserID(author.Int64) != actor.UserID || kind != input.Type || channel != input.Channel || direction != input.Direction || text != input.Text || corrects.Valid != (input.CorrectsID != nil) || (corrects.Valid && corrects.Int64 != int64(*input.CorrectsID)) {
			return TimelineEntry{}, ErrInvalidInput
		}
		entry.CreatedAt, err = parseTime(created)
		if err != nil {
			return TimelineEntry{}, err
		}
		if !readable {
			return TimelineEntry{}, nil
		}
		return entry, nil
	}
	if err != nil {
		return TimelineEntry{}, err
	}
	if _, err = s.recordChange(ctx, tx, workspaceID, clientID, "timeline_added", client.Version, now); err != nil {
		return TimelineEntry{}, err
	}
	if err = s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "client.timeline_added", action: "client.timeline.add", targetType: "client", targetKey: int64(clientID), metadata: "{}", at: now}); err != nil {
		return TimelineEntry{}, err
	}
	if err = tx.Commit(); err != nil {
		return TimelineEntry{}, err
	}
	if !readable {
		return TimelineEntry{}, nil
	}
	return entry, nil
}

func (s *Service) ListTimelineEntries(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) ([]TimelineEntry, error) {
	return s.listTimelineEntries(ctx, actor, workspaceID, clientID, 0, 0, false, "")
}

// ListTimelineEntriesPage returns a bounded, 1-based page in timeline order.
func (s *Service) ListTimelineEntriesPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, limit, page int) ([]TimelineEntry, error) {
	if limit < 1 || limit > 100 || page < 1 || page > 1000000 {
		return nil, ErrInvalidInput
	}
	return s.listTimelineEntries(ctx, actor, workspaceID, clientID, limit, (page-1)*limit, false, "")
}

// ListTimelineEntriesNewestPage returns a bounded, 1-based page in newest-first order.
func (s *Service) ListTimelineEntriesNewestPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, limit, page int) ([]TimelineEntry, error) {
	if limit < 1 || limit > 100 || page < 1 || page > 1000000 {
		return nil, ErrInvalidInput
	}
	return s.listTimelineEntries(ctx, actor, workspaceID, clientID, limit, (page-1)*limit, true, "")
}

// SearchTimelineEntries returns up to 50 newest matches and whether another page exists.
func (s *Service) SearchTimelineEntries(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, text string, page int) ([]TimelineEntry, bool, error) {
	text = strings.TrimSpace(text)
	if page < 1 || page > 1000000 || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 2000 {
		return nil, false, ErrInvalidInput
	}
	entries, err := s.listTimelineEntries(ctx, actor, workspaceID, clientID, 51, (page-1)*50, true, text)
	if err != nil {
		return nil, false, err
	}
	if len(entries) > 50 {
		return entries[:50], page < 1000000, nil
	}
	return entries, false, nil
}

// TimelineEntryNewestPage finds the page containing an entry in newest-first order.
func (s *Service) TimelineEntryNewestPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, entryID TimelineEntryID, limit int) (int, error) {
	if limit < 1 || limit > 100 {
		return 0, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead); err != nil {
		return 0, err
	}
	var created string
	err = s.queryRow(ctx, tx, `SELECT created_at FROM client_timeline_entries WHERE workspace_id = ? AND client_id = ? AND id = ?`, workspaceID, clientID, entryID).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	var newer int
	err = s.queryRow(ctx, tx, `SELECT COUNT(*) FROM (SELECT 1 FROM client_timeline_entries WHERE workspace_id = ? AND client_id = ? AND (created_at > ? OR (created_at = ? AND id > ?)) LIMIT ?) AS newer_entries`, workspaceID, clientID, created, created, entryID, 1000000*limit).Scan(&newer)
	if err != nil {
		return 0, err
	}
	if newer == 1000000*limit {
		return 0, ErrInvalidInput
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return newer/limit + 1, nil
}

func (s *Service) listTimelineEntries(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, limit, offset int, newestFirst bool, search string) ([]TimelineEntry, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead); err != nil {
		return nil, err
	}
	memberPlan, memberErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "members:read")
	readMembers := memberErr == nil && memberPlan.Allows(identity.ResourceAttributes{})
	query := `SELECT id, author_id, entry_type, channel, direction, text, corrects_id, created_at FROM client_timeline_entries WHERE workspace_id = ? AND client_id = ?`
	args := []any{workspaceID, clientID}
	if search != "" {
		query += ` AND LOWER(text) LIKE LOWER(?) ESCAPE '!'`
		search = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search)
		args = append(args, "%"+search+"%")
	}
	if newestFirst {
		query += ` ORDER BY created_at DESC, id DESC`
	} else {
		query += ` ORDER BY created_at, id`
	}
	if limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := make([]TimelineEntry, 0)
	for rows.Next() {
		var entry TimelineEntry
		var author, corrects sql.NullInt64
		var created string
		if err = rows.Scan(&entry.ID, &author, &entry.Type, &entry.Channel, &entry.Direction, &entry.Text, &corrects, &created); err != nil {
			return nil, err
		}
		entry.ClientID = clientID
		if author.Valid && (readMembers || identity.UserID(author.Int64) == actor.UserID) {
			value := identity.UserID(author.Int64)
			entry.AuthorID = &value
		}
		if corrects.Valid {
			value := TimelineEntryID(corrects.Int64)
			entry.CorrectsID = &value
		}
		entry.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return entries, nil
}
