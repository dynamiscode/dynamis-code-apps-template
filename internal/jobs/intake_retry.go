package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// ListFailedIntakeEmails returns opaque IDs without exposing client or recipient data.
func ListFailedIntakeEmails(ctx context.Context, queue *Queue, auth *identity.Service, actor identity.Principal, workspace identity.WorkspaceID) ([]string, error) {
	if _, err := auth.AuthorizePrincipal(ctx, actor, workspace, "workspace_email:update"); err != nil {
		return nil, err
	}
	rows, err := queue.db.QueryContext(ctx, database.Rebind(queue.driver, `SELECT id, payload FROM background_jobs WHERE workspace_id = ? AND kind = ? AND status = 'failed' AND last_error = 'email-authorization' ORDER BY id`), workspace, EmailJobKind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var key int64
		var payload string
		if err := rows.Scan(&key, &payload); err != nil {
			return nil, err
		}
		var message Email
		if err := json.Unmarshal([]byte(payload), &message); err != nil || message.Intake == nil {
			continue
		}
		result = append(result, id.EncodeKey(id.TypeJob, key))
	}
	return result, rows.Err()
}

// RetryIntakeEmail rechecks both the manager and the original delivery authority.
func RetryIntakeEmail(ctx context.Context, queue *Queue, auth *identity.Service, actor identity.Principal, workspace identity.WorkspaceID, jobID string) error {
	key, err := id.DecodeKey(id.TypeJob, jobID)
	if err != nil {
		return identity.ErrForbidden
	}
	tx, err := queue.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	manager, err := auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "workspace_email:update")
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, database.Rebind(queue.driver, `UPDATE background_jobs SET status = status WHERE id = ? AND workspace_id = ? AND kind = ? AND status = 'failed' AND last_error = 'email-authorization'`), key, workspace, EmailJobKind)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return identity.ErrForbidden
	}
	var payload string
	if err := tx.QueryRowContext(ctx, database.Rebind(queue.driver, `SELECT payload FROM background_jobs WHERE id = ? AND workspace_id = ?`), key, workspace).Scan(&payload); err != nil {
		return err
	}
	var message Email
	if err := json.Unmarshal([]byte(payload), &message); err != nil || message.Intake == nil {
		return identity.ErrForbidden
	}
	recipients := message.Recipients
	if message.Recipient != "" {
		recipients = append(recipients, message.Recipient)
	}
	if len(recipients) == 0 {
		return identity.ErrForbidden
	}
	for _, recipient := range recipients {
		allowed, err := intakeEmailAllowed(ctx, tx, queue, auth, workspace, message.Intake, recipient)
		if err != nil {
			return err
		}
		if !allowed {
			return identity.ErrForbidden
		}
	}
	result, err = tx.ExecContext(ctx, database.Rebind(queue.driver, `UPDATE background_jobs SET status = 'pending', attempt_count = 0, available_at = ?, completed_at = NULL, last_error = NULL WHERE id = ? AND workspace_id = ? AND status = 'failed'`), stamp(time.Now()), key, workspace)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return errors.New("email retry unavailable")
	}
	if err := auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "intake.email.retry", ActorUserID: manager.UserID, AuthMethod: manager.AuthMethod,
		WorkspaceID: workspace, TargetType: "background_job", TargetKey: key,
		Action: "intake.email.retry", Outcome: "success", CreatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	select {
	case queue.wake <- struct{}{}:
	default:
	}
	return nil
}
