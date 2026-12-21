package clients

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// CommunicationPreference is an immutable staff attestation, not customer proof
// or evidence that the current email address has been verified.
type CommunicationPreference struct {
	Version       int64            `json:"version"`
	ClientID      ClientID         `json:"clientId"`
	ActorID       *identity.UserID `json:"actorId"`
	Purpose       string           `json:"purpose"`
	Channel       string           `json:"channel"`
	Decision      string           `json:"decision"`
	Source        string           `json:"source"`
	PolicyVersion string           `json:"policyVersion"`
	Wording       string           `json:"wording"`
	Address       string           `json:"address"`
	CreatedAt     time.Time        `json:"createdAt"`
}

type CommunicationPreferenceInput struct {
	Purpose         string
	Channel         string
	Decision        string
	Source          string
	PolicyVersion   string
	Wording         string
	ExpectedVersion int64
}

func (s *Service) preferenceClient(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, permission identity.Permission) (Client, error) {
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead)
	if err != nil {
		return Client{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
	if err != nil || !plan.Allows(clientAttributes(client)) {
		return Client{}, identity.ErrForbidden
	}
	return client, nil
}

// CurrentCommunicationPreferences reads both current decisions in one snapshot.
func (s *Service) CurrentCommunicationPreferences(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) (map[string]CommunicationPreference, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	client, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:read")
	if err != nil {
		return nil, false, err
	}
	plan, planErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "communication_preferences:create")
	canRecord := planErr == nil && plan.Allows(clientAttributes(client))
	readMembers, _ := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	result := make(map[string]CommunicationPreference)
	for _, purpose := range []string{"operational", "promotional"} {
		var event CommunicationPreference
		var author sql.NullInt64
		var created string
		err := s.queryRow(ctx, tx, `SELECT id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = ? AND channel = 'email' ORDER BY id DESC LIMIT 1`, workspaceID, clientID, purpose).Scan(&event.Version, &author, &event.Purpose, &event.Channel, &event.Decision, &event.Source, &event.PolicyVersion, &event.Wording, &event.Address, &created)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		event.ClientID = clientID
		if author.Valid && (readMembers || identity.UserID(author.Int64) == actor.UserID) {
			id := identity.UserID(author.Int64)
			event.ActorID = &id
		}
		if event.CreatedAt, err = parseTime(created); err != nil {
			return nil, false, err
		}
		result[purpose] = event
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return result, canRecord, nil
}

// RecordCommunicationPreference appends a version-checked attestation.
func (s *Service) RecordCommunicationPreference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, input CommunicationPreferenceInput, audit identity.AuditContext) (event CommunicationPreference, err error) {
	input.Source = strings.TrimSpace(input.Source)
	input.PolicyVersion = strings.TrimSpace(input.PolicyVersion)
	input.Wording = strings.TrimSpace(input.Wording)
	if (input.Purpose != "operational" && input.Purpose != "promotional") || input.Channel != "email" || (input.Decision != "granted" && input.Decision != "withdrawn") || input.ExpectedVersion < 0 {
		return event, ErrInvalidInput
	}
	for _, text := range []string{input.Source, input.PolicyVersion, input.Wording} {
		if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 2000 {
			return event, ErrInvalidInput
		}
	}
	defer func() {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "40001" {
			err = ErrPreconditionFailed
		}
	}()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return event, err
	}
	defer tx.Rollback()
	if err = s.admitMutation(ctx, tx, workspaceID); err != nil {
		return event, err
	}
	client, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:create")
	if err != nil {
		return event, err
	}
	// Serialize changes for the same client before checking the expected version.
	if _, err = s.exec(ctx, tx, `UPDATE clients SET version = version WHERE workspace_id = ? AND id = ?`, workspaceID, clientID); err != nil {
		return event, err
	}
	var current int64
	if err = s.queryRow(ctx, tx, `SELECT COALESCE(MAX(id), 0) FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = ? AND channel = ?`, workspaceID, clientID, input.Purpose, input.Channel).Scan(&current); err != nil {
		return event, err
	}
	if current != input.ExpectedVersion {
		return event, ErrPreconditionFailed
	}
	now := s.now().UTC()
	event = CommunicationPreference{ClientID: clientID, ActorID: &actor.UserID, Purpose: input.Purpose, Channel: input.Channel, Decision: input.Decision, Source: input.Source, PolicyVersion: input.PolicyVersion, Wording: input.Wording, Address: client.Email, CreatedAt: now}
	if err = s.queryRow(ctx, tx, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, workspaceID, clientID, actor.UserID, input.Purpose, input.Channel, input.Decision, input.Source, input.PolicyVersion, input.Wording, client.Email, formatTime(now)).Scan(&event.Version); err != nil {
		return CommunicationPreference{}, err
	}
	if input.Purpose == "promotional" && input.Channel == "email" {
		if _, err = s.exec(ctx, tx, `UPDATE client_promotional_withdrawal_tokens SET invalidated_at = ? WHERE workspace_id = ? AND client_id = ? AND consumed_at IS NULL AND invalidated_at IS NULL`, formatTime(now), workspaceID, clientID); err != nil {
			return CommunicationPreference{}, err
		}
		if input.Decision == "withdrawn" {
			if err = s.suppressPendingEmailDispatchesTx(ctx, tx, workspaceID, clientID, EmailDispatchPurposePromotional, "withdrawn", now); err != nil {
				return CommunicationPreference{}, err
			}
		}
	}
	if s.communicationPreferenceHook != nil {
		if err = s.communicationPreferenceHook(ctx, tx, workspaceID, clientID, input.Purpose, input.Decision); err != nil {
			return CommunicationPreference{}, err
		}
	}
	if err = s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "client.communication_preference_recorded", action: "client.communication_preference.record", targetType: "client", targetKey: int64(clientID), metadata: "{}", at: now}); err != nil {
		return CommunicationPreference{}, err
	}
	if err = tx.Commit(); err != nil {
		return CommunicationPreference{}, err
	}
	return event, nil
}

// ListCommunicationPreferences returns a bounded page of newest attestations.
func (s *Service) ListCommunicationPreferences(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, limit, page int) ([]CommunicationPreference, error) {
	if limit < 1 || limit > 100 || page < 1 || page > 1000000 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:read"); err != nil {
		return nil, err
	}
	readMembers, _ := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`), workspaceID, clientID, limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]CommunicationPreference, 0)
	for rows.Next() {
		var event CommunicationPreference
		var author sql.NullInt64
		var created string
		if err = rows.Scan(&event.Version, &author, &event.Purpose, &event.Channel, &event.Decision, &event.Source, &event.PolicyVersion, &event.Wording, &event.Address, &created); err != nil {
			return nil, err
		}
		event.ClientID = clientID
		if author.Valid && (readMembers || identity.UserID(author.Int64) == actor.UserID) {
			id := identity.UserID(author.Int64)
			event.ActorID = &id
		}
		if event.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		events = append(events, event)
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
	return events, nil
}
