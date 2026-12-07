package identity

import (
	"context"
	"database/sql"
)

func (s *Service) RecordManagedWorkspaceInvitationDelivery(ctx context.Context, actor Principal, invitationID int64, secret string, failed bool, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return err
	}
	now := s.now().UTC()
	var failedAt any
	if failed {
		failedAt = timestamp(now)
	}
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET delivery_failed_at = ? WHERE id = ? AND managing_workspace_id = ? AND secret_hash = ?`, failedAt, invitationID, actor.WorkspaceID, hashSecret(secret))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrInvalidInvitation
	}
	if failed {
		if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, invitationID, "delivery_failed", audit, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}
