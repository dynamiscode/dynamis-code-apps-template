package clients

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

// RecordResendWebhookEvent maps a verified Resend event to one dispatch
// outcome inside the ingestion transaction. Unknown message ids are ignored;
// cross-workspace message ids never match because every query is scoped.
func (s *Service) RecordResendWebhookEvent(ctx context.Context, tx *sql.Tx, event workspaceemail.ResendWebhookEvent) error {
	if tx == nil || event.WorkspaceID == 0 || event.ProviderEventID == "" || event.ProviderMessageID == "" || event.OccurredAt.IsZero() {
		return ErrInvalidInput
	}
	detail := ""
	switch event.Outcome {
	case workspaceemail.ResendWebhookOutcomeAccepted:
		detail = "provider-accepted"
	case workspaceemail.ResendWebhookOutcomeDelivered:
		detail = "provider-delivered"
	case workspaceemail.ResendWebhookOutcomeFailed:
		detail = "provider-failed"
	case workspaceemail.ResendWebhookOutcomeUnknown:
		detail = "provider-unknown"
	default:
		return ErrInvalidInput
	}
	var dispatchID int64
	err := s.queryRow(ctx, tx, `SELECT id FROM client_email_dispatches WHERE workspace_id = ? AND provider_message_id = ? ORDER BY id DESC LIMIT 1`, event.WorkspaceID, event.ProviderMessageID).Scan(&dispatchID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := event.OccurredAt.UTC()
	result, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, provider_event_id, created_at) VALUES (?, ?, 'outcome', ?, ?, ?, ?) ON CONFLICT (workspace_id, provider_event_id) DO NOTHING`, event.WorkspaceID, dispatchID, event.Outcome, detail, event.ProviderEventID, formatTime(now))
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err != nil {
		return err
	} else if rows == 0 {
		return nil
	}
	switch event.Outcome {
	case workspaceemail.ResendWebhookOutcomeAccepted:
		_, err = s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'accepted', last_error = '', updated_at = ?, completed_at = COALESCE(completed_at, ?) WHERE workspace_id = ? AND id = ? AND status IN ('dispatching', 'unknown')`, formatTime(now), formatTime(now), event.WorkspaceID, dispatchID)
	case workspaceemail.ResendWebhookOutcomeDelivered:
		_, err = s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'delivered', last_error = '', updated_at = ?, completed_at = COALESCE(completed_at, ?) WHERE workspace_id = ? AND id = ? AND status IN ('dispatching', 'unknown', 'accepted', 'delivered')`, formatTime(now), formatTime(now), event.WorkspaceID, dispatchID)
	case workspaceemail.ResendWebhookOutcomeFailed:
		_, err = s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'failed', last_error = 'provider-failed', updated_at = ? WHERE workspace_id = ? AND id = ? AND status IN ('dispatching', 'unknown', 'accepted')`, formatTime(now), event.WorkspaceID, dispatchID)
	case workspaceemail.ResendWebhookOutcomeUnknown:
		// Record evidence only; a non-terminal provider signal must not rewrite dispatch state.
	}
	return err
}
