package intake

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// SetIntakeEmailAuthority designates a member-owned token for intake emails.
func (s *Service) SetIntakeEmailAuthority(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, token identity.APITokenID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "workspace_email:update"); err != nil {
		return err
	}
	if token == 0 {
		if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `DELETE FROM workspace_intake_email_authority WHERE workspace_id = ?`), workspace); err != nil {
			return err
		}
		return tx.Commit()
	}
	principal, err := s.auth.BackgroundPrincipalInTx(ctx, tx, workspace, actor.UserID, token)
	if err != nil {
		return err
	}
	if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, principal, workspace, "clients:read"); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO workspace_intake_email_authority (workspace_id, user_id, token_id) VALUES (?, ?, ?) ON CONFLICT (workspace_id) DO UPDATE SET user_id = excluded.user_id, token_id = excluded.token_id`), workspace, actor.UserID, token)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// IntakeEmailAuthority returns the currently designated token, or 0 when
// intake email delivery is disabled. Gated on workspace_email:update, like
// the legacy settings page.
func (s *Service) IntakeEmailAuthority(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (identity.APITokenID, error) {
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, "workspace_email:update"); err != nil {
		return 0, err
	}
	var token int64
	err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT token_id FROM workspace_intake_email_authority WHERE workspace_id = ?`), workspace).Scan(&token)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return identity.APITokenID(token), nil
}

// FailedEmailDeliveries reports whether this workspace has retryable intake emails.
func (s *Service) FailedEmailDeliveries(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	if s.queue == nil {
		_, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, "workspace_email:update")
		return false, err
	}
	ids, err := jobs.ListFailedIntakeEmails(ctx, s.queue, s.auth, actor, workspace)
	return len(ids) > 0, err
}

// RetryFailedEmailDeliveries retries eligible intake emails without exposing job IDs.
func (s *Service) RetryFailedEmailDeliveries(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) error {
	if s.queue == nil {
		_, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, "workspace_email:update")
		return err
	}
	ids, err := jobs.ListFailedIntakeEmails(ctx, s.queue, s.auth, actor, workspace)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := jobs.RetryIntakeEmail(ctx, s.queue, s.auth, actor, workspace, id); err != nil {
			return err
		}
	}
	return nil
}
