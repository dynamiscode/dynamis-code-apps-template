package clients

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/portability"
)

// ExportClients implements portability.ClientSource. It reads the workspace's
// fields, choice options, and clients inside the export transaction, archived
// records included. Stored values are rekeyed from slot keys to field short IDs
// here, where the slot format is owned.
func (s *Service) ExportClients(
	ctx context.Context,
	tx *sql.Tx,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	limit int,
) (portability.ClientExport, error) {
	var result portability.ClientExport
	var slotIDs map[string]string
	fieldsPlan, fieldsErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientFieldsRead)
	if errors.Is(fieldsErr, identity.ErrForbidden) {
		fieldsPlan, fieldsErr = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, clientFieldsRead)
	}
	if fieldsErr != nil && !errors.Is(fieldsErr, identity.ErrForbidden) {
		return portability.ClientExport{}, fieldsErr
	}
	if fieldsErr == nil && fieldsPlan.Allows(identity.ResourceAttributes{}) {
		var err error
		result.ClientFields, slotIDs, err = s.exportFields(ctx, tx, workspaceID, limit)
		if err != nil {
			return portability.ClientExport{}, err
		}
		result.ClientFieldOptions, err = s.exportOptions(ctx, tx, workspaceID, limit)
		if err != nil {
			return portability.ClientExport{}, err
		}
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	if errors.Is(err, identity.ErrForbidden) {
		plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	}
	if errors.Is(err, identity.ErrForbidden) {
		return result, nil
	}
	if err != nil {
		return portability.ClientExport{}, err
	}
	result.Clients, err = s.exportClientRecords(ctx, tx, workspaceID, slotIDs, limit, plan)
	if err != nil {
		return portability.ClientExport{}, err
	}
	members, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "members:read")
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return portability.ClientExport{}, err
	}
	readMembers := err == nil && members.Allows(identity.ResourceAttributes{})
	readAll := false
	result.ClientTimeline, err = s.exportTimeline(ctx, tx, actor, workspaceID, limit, plan, readMembers)
	if err != nil {
		return portability.ClientExport{}, err
	}
	preferences, prefErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "communication_preferences:read")
	if errors.Is(prefErr, identity.ErrForbidden) {
		preferences, prefErr = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, "communication_preferences:read")
	}
	if prefErr != nil && !errors.Is(prefErr, identity.ErrForbidden) {
		return portability.ClientExport{}, prefErr
	}
	if prefErr == nil {
		result.CommunicationPreferences, err = s.exportCommunicationPreferences(ctx, tx, actor, workspaceID, limit, plan, preferences, readMembers)
		if err != nil {
			return portability.ClientExport{}, err
		}
		result.EmailDispatches, err = s.exportEmailDispatches(ctx, tx, workspaceID, limit, plan, preferences)
		if err != nil {
			return portability.ClientExport{}, err
		}
		result.OutboundMessages, err = s.exportOutboundMessages(ctx, tx, workspaceID, limit, plan, preferences)
		if err != nil {
			return portability.ClientExport{}, err
		}
	}
	for _, grant := range plan.Grants {
		if len(grant) == 0 {
			readAll = true
			break
		}
	}
	for i := range result.Clients {
		if result.Clients[i].CreatedByUserID != nil && *result.Clients[i].CreatedByUserID != actor.UserID && !readMembers {
			result.Clients[i].CreatedByUserID = nil
		}
		if !readAll {
			result.Clients[i].PossibleDuplicate = false
		}
	}
	return result, nil
}

func (s *Service) exportCommunicationPreferences(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int, clientsPlan, preferencesPlan identity.ResourceAccessPlan, readMembers bool) ([]portability.CommunicationPreference, error) {
	clientFilter, clientArgs := clientPredicate(clientsPlan)
	preferenceFilter, preferenceArgs := clientPredicate(preferencesPlan)
	args := []any{workspaceID}
	args = append(args, clientArgs...)
	args = append(args, preferenceArgs...)
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT e.id, e.client_id, e.actor_id, e.purpose, e.channel, e.decision, e.source, e.policy_version, e.wording, e.address, e.created_at FROM client_communication_preference_events e JOIN clients c ON c.id = e.client_id AND c.workspace_id = e.workspace_id WHERE e.workspace_id = ? AND `+clientFilter+` AND `+preferenceFilter+` ORDER BY e.id LIMIT ?`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]portability.CommunicationPreference, 0)
	for rows.Next() {
		var event portability.CommunicationPreference
		var clientID ClientID
		var actorID sql.NullInt64
		var created string
		if err := rows.Scan(&event.Version, &clientID, &actorID, &event.Purpose, &event.Channel, &event.Decision, &event.Source, &event.PolicyVersion, &event.Wording, &event.Address, &created); err != nil {
			return nil, err
		}
		event.ClientID = clientID.String()
		if actorID.Valid && (readMembers || identity.UserID(actorID.Int64) == actor.UserID) {
			id := identity.UserID(actorID.Int64)
			event.ActorID = &id
		}
		if event.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		result = append(result, event)
	}
	return result, rows.Err()
}

func (s *Service) exportEmailDispatches(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, limit int, clientsPlan, preferencesPlan identity.ResourceAccessPlan) ([]portability.EmailDispatch, error) {
	clientFilter, clientArgs := clientPredicate(clientsPlan)
	preferenceFilter, preferenceArgs := clientPredicate(preferencesPlan)
	args := []any{workspaceID}
	args = append(args, clientArgs...)
	args = append(args, preferenceArgs...)
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT d.id, d.client_id, d.purpose, d.channel, d.template, d.source_type, d.source_id, d.source_version, d.recipient_address, d.grant_version, d.status, d.attempt_count, d.last_error, d.provider_message_id, d.created_at, d.updated_at, d.first_attempt_at, d.last_attempt_at, d.completed_at FROM client_email_dispatches d JOIN clients c ON c.id = d.client_id AND c.workspace_id = d.workspace_id WHERE d.workspace_id = ? AND `+clientFilter+` AND `+preferenceFilter+` ORDER BY d.id LIMIT ?`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]portability.EmailDispatch, 0)
	for rows.Next() {
		var record emailDispatchRecord
		var created, updated string
		var firstAttempt, lastAttempt, completed sql.NullString
		if err := rows.Scan(&record.IDInt, &record.ClientIDInt, &record.Purpose, &record.Channel, &record.Template, &record.SourceType, &record.SourceID, &record.SourceVersion, &record.RecipientAddress, &record.GrantVersion, &record.Status, &record.AttemptCount, &record.LastError, &record.ProviderMessageID, &created, &updated, &firstAttempt, &lastAttempt, &completed); err != nil {
			return nil, err
		}
		var parseErr error
		if record.CreatedAt, parseErr = parseTime(created); parseErr != nil {
			return nil, parseErr
		}
		if record.UpdatedAt, parseErr = parseTime(updated); parseErr != nil {
			return nil, parseErr
		}
		if firstAttempt.Valid {
			value, err := parseTime(firstAttempt.String)
			if err != nil {
				return nil, err
			}
			record.FirstAttemptAt = &value
		}
		if lastAttempt.Valid {
			value, err := parseTime(lastAttempt.String)
			if err != nil {
				return nil, err
			}
			record.LastAttemptAt = &value
		}
		if completed.Valid {
			value, err := parseTime(completed.String)
			if err != nil {
				return nil, err
			}
			record.CompletedAt = &value
		}
		result = append(result, portability.EmailDispatch{
			ID:                fmt.Sprintf("%d", record.IDInt),
			ClientID:          record.ClientIDInt.String(),
			Purpose:           record.Purpose,
			Channel:           record.Channel,
			Template:          record.Template,
			SourceType:        record.SourceType,
			SourceID:          record.SourceID,
			SourceVersion:     record.SourceVersion,
			RecipientAddress:  record.RecipientAddress,
			GrantVersion:      record.GrantVersion,
			Status:            record.Status,
			AttemptCount:      record.AttemptCount,
			LastError:         record.LastError,
			ProviderMessageID: record.ProviderMessageID,
			CreatedAt:         record.CreatedAt,
			UpdatedAt:         record.UpdatedAt,
			FirstAttemptAt:    record.FirstAttemptAt,
			LastAttemptAt:     record.LastAttemptAt,
			CompletedAt:       record.CompletedAt,
		})
	}
	return result, rows.Err()
}

func (s *Service) exportOutboundMessages(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, limit int, clientsPlan, preferencesPlan identity.ResourceAccessPlan) ([]portability.OutboundMessage, error) {
	clientFilter, clientArgs := clientPredicate(clientsPlan)
	preferenceFilter, preferenceArgs := clientPredicate(preferencesPlan)
	args := []any{workspaceID}
	args = append(args, clientArgs...)
	args = append(args, preferenceArgs...)
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT m.id, m.client_id, m.purpose, m.channel, m.recipient_address, m.subject, m.body, m.grant_version, m.dispatch_id, m.reconciled_at, m.reconciliation_outcome, m.reconciliation_note, m.created_at, d.status, d.attempt_count, d.last_error, d.provider_message_id, d.updated_at, d.first_attempt_at, d.last_attempt_at, d.completed_at FROM client_outbound_messages m JOIN client_email_dispatches d ON d.id = m.dispatch_id AND d.workspace_id = m.workspace_id JOIN clients c ON c.id = m.client_id AND c.workspace_id = m.workspace_id WHERE m.workspace_id = ? AND `+clientFilter+` AND `+preferenceFilter+` ORDER BY m.id LIMIT ?`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]portability.OutboundMessage, 0)
	for rows.Next() {
		var record outboundMessageRecord
		var created, updated string
		var reconciled, firstAttempt, lastAttempt, completed sql.NullString
		if err := rows.Scan(&record.IDInt, &record.ClientIDInt, &record.Purpose, &record.Channel, &record.RecipientAddress, &record.Subject, &record.Body, &record.GrantVersion, &record.DispatchIDInt, &reconciled, &record.ReconciliationOutcome, &record.ReconciliationNote, &created, &record.Status, &record.AttemptCount, &record.LastError, &record.ProviderMessageID, &updated, &firstAttempt, &lastAttempt, &completed); err != nil {
			return nil, err
		}
		var parseErr error
		if record.CreatedAt, parseErr = parseTime(created); parseErr != nil {
			return nil, parseErr
		}
		if record.UpdatedAt, parseErr = parseTime(updated); parseErr != nil {
			return nil, parseErr
		}
		if reconciled.Valid {
			value, err := parseTime(reconciled.String)
			if err != nil {
				return nil, err
			}
			record.ReconciledAt = &value
		}
		if firstAttempt.Valid {
			value, err := parseTime(firstAttempt.String)
			if err != nil {
				return nil, err
			}
			record.FirstAttemptAt = &value
		}
		if lastAttempt.Valid {
			value, err := parseTime(lastAttempt.String)
			if err != nil {
				return nil, err
			}
			record.LastAttemptAt = &value
		}
		if completed.Valid {
			value, err := parseTime(completed.String)
			if err != nil {
				return nil, err
			}
			record.CompletedAt = &value
		}
		result = append(result, portability.OutboundMessage{
			ID: strconv.FormatInt(record.IDInt, 10), ClientID: record.ClientIDInt.String(),
			Purpose: record.Purpose, Channel: record.Channel, RecipientAddress: record.RecipientAddress,
			Subject: record.Subject, Body: record.Body, GrantVersion: record.GrantVersion,
			DispatchID: strconv.FormatInt(record.DispatchIDInt, 10), Status: record.Status,
			AttemptCount: record.AttemptCount, LastError: record.LastError, ProviderMessageID: record.ProviderMessageID,
			CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
			FirstAttemptAt: record.FirstAttemptAt, LastAttemptAt: record.LastAttemptAt, CompletedAt: record.CompletedAt,
			ReconciledAt: record.ReconciledAt, ReconciliationOutcome: record.ReconciliationOutcome, ReconciliationNote: record.ReconciliationNote,
		})
	}
	return result, rows.Err()
}

// exportFields returns every field and a map from each slot key to its field
// short ID. Archived fields stay in the map, so their stored values export too.
func (s *Service) exportFields(
	ctx context.Context,
	tx *sql.Tx,
	workspaceID identity.WorkspaceID,
	limit int,
) ([]portability.ClientField, map[string]string, error) {
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `
		SELECT id, workspace_id, label, field_type, slot, archived_at, created_at, updated_at
		FROM client_fields WHERE workspace_id = ? ORDER BY created_at, id LIMIT ?
	`), workspaceID, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	result := make([]portability.ClientField, 0)
	slotIDs := map[string]string{}
	for rows.Next() {
		var value portability.ClientField
		var fieldID FieldID
		var slot int
		var archivedAt sql.NullString
		var createdAt, updatedAt string
		if err := rows.Scan(
			&fieldID, &value.WorkspaceID, &value.Label, &value.Type, &slot,
			&archivedAt, &createdAt, &updatedAt,
		); err != nil {
			return nil, nil, err
		}
		if value.ArchivedAt, err = exportOptionalTime(archivedAt); err != nil {
			return nil, nil, err
		}
		if value.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, nil, err
		}
		if value.UpdatedAt, err = parseTime(updatedAt); err != nil {
			return nil, nil, err
		}
		value.ID = fieldID.String()
		slotIDs[slotKey(slot)] = value.ID
		result = append(result, value)
	}
	return result, slotIDs, rows.Err()
}

func (s *Service) exportOptions(
	ctx context.Context,
	tx *sql.Tx,
	workspaceID identity.WorkspaceID,
	limit int,
) ([]portability.ClientFieldOption, error) {
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `
		SELECT id, field_id, label, created_at
		FROM client_field_options o WHERE workspace_id = ?
			AND EXISTS (SELECT 1 FROM client_fields f WHERE f.id = o.field_id AND f.workspace_id = o.workspace_id)
		ORDER BY field_id, slot LIMIT ?
	`), workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]portability.ClientFieldOption, 0)
	for rows.Next() {
		var value portability.ClientFieldOption
		var optionID OptionID
		var fieldID FieldID
		var createdAt string
		if err := rows.Scan(&optionID, &fieldID, &value.Label, &createdAt); err != nil {
			return nil, err
		}
		value.ID = optionID.String()
		value.FieldID = fieldID.String()
		if value.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

// exportClientRecords returns every client, archived ones included.
func (s *Service) exportClientRecords(
	ctx context.Context,
	tx *sql.Tx,
	workspaceID identity.WorkspaceID,
	slotIDs map[string]string,
	limit int,
	plan identity.ResourceAccessPlan,
) ([]portability.ClientRecord, error) {
	predicate, args := clientPredicate(plan)
	args = append([]any{workspaceID}, args...)
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `
		SELECT id, workspace_id, created_by_user_id, display_name, email, phone, notes,
			archived_at, version, custom_values, created_at, updated_at, intake_consented_at, possible_duplicate, intake_consent_text, intake_consent_version
		FROM clients WHERE workspace_id = ? AND `+predicate+` ORDER BY created_at, id LIMIT ?
	`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]portability.ClientRecord, 0)
	for rows.Next() {
		var value portability.ClientRecord
		var clientID ClientID
		var createdByUserID sql.NullInt64
		var archivedAt, consentedAt, consentText, consentVersion sql.NullString
		var rawValues, createdAt, updatedAt string
		if err := rows.Scan(
			&clientID, &value.WorkspaceID, &createdByUserID, &value.DisplayName,
			&value.Email, &value.Phone, &value.Notes, &archivedAt, &value.Version,
			&rawValues, &createdAt, &updatedAt, &consentedAt, &value.PossibleDuplicate, &consentText, &consentVersion,
		); err != nil {
			return nil, err
		}
		if createdByUserID.Valid {
			creator := identity.UserID(createdByUserID.Int64)
			value.CreatedByUserID = &creator
		}
		if value.ArchivedAt, err = exportOptionalTime(archivedAt); err != nil {
			return nil, err
		}
		if value.IntakeConsentedAt, err = exportOptionalTime(consentedAt); err != nil {
			return nil, err
		}
		if consentText.Valid {
			value.IntakeConsentText = &consentText.String
		}
		if consentVersion.Valid {
			value.IntakeConsentVersion = &consentVersion.String
		}
		if value.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		if value.UpdatedAt, err = parseTime(updatedAt); err != nil {
			return nil, err
		}
		value.ID = clientID.String()
		if value.CustomValues, err = exportCustomValues(rawValues, slotIDs); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *Service) exportTimeline(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int, plan identity.ResourceAccessPlan, readMembers bool) ([]portability.ClientTimelineEntry, error) {
	predicate, args := clientPredicate(plan)
	args = append([]any{workspaceID, workspaceID}, args...)
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT id, client_id, author_id, entry_type, channel, direction, text,
		CASE WHEN EXISTS (SELECT 1 FROM client_timeline_entries original WHERE original.id = entry.corrects_id AND original.workspace_id = entry.workspace_id AND original.client_id = entry.client_id) THEN corrects_id END,
		created_at FROM client_timeline_entries entry WHERE workspace_id = ? AND client_id IN (SELECT id FROM clients WHERE workspace_id = ? AND `+predicate+`) ORDER BY created_at, id LIMIT ?`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]portability.ClientTimelineEntry, 0)
	for rows.Next() {
		var entry portability.ClientTimelineEntry
		var id TimelineEntryID
		var clientID ClientID
		var author, corrects sql.NullInt64
		var created string
		if err := rows.Scan(&id, &clientID, &author, &entry.Type, &entry.Channel, &entry.Direction, &entry.Text, &corrects, &created); err != nil {
			return nil, err
		}
		entry.ID, entry.ClientID = id.String(), clientID.String()
		if author.Valid && (readMembers || identity.UserID(author.Int64) == actor.UserID) {
			value := identity.UserID(author.Int64)
			entry.AuthorID = &value
		}
		if corrects.Valid {
			value := TimelineEntryID(corrects.Int64).String()
			entry.CorrectsID = &value
		}
		entry.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}

// exportCustomValues decodes a client's custom_values and rekeys them by field
// short ID. A slot with no field left is dropped, so no slot key leaves.
func exportCustomValues(raw string, slotIDs map[string]string) (map[string]string, error) {
	stored := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, err
	}
	values := make(map[string]string, len(stored))
	for slot, value := range stored {
		if fieldID, ok := slotIDs[slot]; ok {
			values[fieldID] = value
		}
	}
	return values, nil
}

func exportOptionalTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := parseTime(value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
