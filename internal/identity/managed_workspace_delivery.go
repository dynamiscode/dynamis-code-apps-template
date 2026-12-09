package identity

import (
	"context"
	"database/sql"
)

func ManagedInvitationDeliveryReference(secret string) string {
	return managedInvitationDeliveryReferenceFromHash(hashSecret(secret))
}

func managedInvitationDeliveryReferenceFromHash(secretHash string) string {
	return hashSecret("managed-invitation-delivery-v1:" + secretHash)
}

func (s *Service) managedInvitationDeliveryAttempt(ctx context.Context, tx *sql.Tx, actor Principal, invitationID int64) (string, string, sql.NullString, sql.NullString, error) {
	var secretHash, email string
	var status, failedAt sql.NullString
	err := s.queryRow(ctx, tx, `SELECT secret_hash, email, delivery_status, delivery_failed_at FROM managed_workspace_invitations WHERE id = ? AND managing_workspace_id = ? AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, invitationID, actor.WorkspaceID, timestamp(s.now().UTC())).Scan(&secretHash, &email, &status, &failedAt)
	if err == sql.ErrNoRows {
		return "", "", status, failedAt, ErrInvalidInvitation
	}
	return secretHash, email, status, failedAt, err
}

func (s *Service) ManagedInvitationDeliveryLookup(ctx context.Context, actor Principal, invitationID int64) (string, string, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return "", "", err
	}
	secretHash, email, _, _, err := s.managedInvitationDeliveryAttempt(ctx, tx, actor, invitationID)
	if err != nil {
		return "", "", err
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	return managedInvitationDeliveryReferenceFromHash(secretHash), email, nil
}

func (s *Service) ConfirmManagedInvitationSubmitted(ctx context.Context, actor Principal, invitationID int64, reference string, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return err
	}
	secretHash, _, status, failedAt, err := s.managedInvitationDeliveryAttempt(ctx, tx, actor, invitationID)
	if err != nil {
		return err
	}
	if reference != managedInvitationDeliveryReferenceFromHash(secretHash) {
		return ErrInvalidInvitation
	}
	if status.Valid && status.String == "submitted" && !failedAt.Valid {
		return tx.Commit()
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET delivery_status = 'submitted', delivery_failed_at = NULL WHERE id = ? AND managing_workspace_id = ? AND secret_hash = ? AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, invitationID, actor.WorkspaceID, secretHash, timestamp(now))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrInvalidInvitation
	}
	if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, invitationID, "delivery_submitted", audit, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) RecordManagedWorkspaceInvitationDelivery(ctx context.Context, actor Principal, invitationID int64, secret string, failed bool, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return err
	}
	if failed {
		var status sql.NullString
		err := s.queryRow(ctx, tx, `SELECT delivery_status FROM managed_workspace_invitations WHERE id = ? AND managing_workspace_id = ? AND secret_hash = ?`, invitationID, actor.WorkspaceID, hashSecret(secret)).Scan(&status)
		if err == sql.ErrNoRows {
			return ErrInvalidInvitation
		}
		if err != nil {
			return err
		}
		if status.Valid && status.String == "submitted" {
			return tx.Commit()
		}
	}
	now := s.now().UTC()
	var failedAt any
	status := "submitted"
	if failed {
		failedAt = timestamp(now)
		status = "failed"
	}
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET delivery_failed_at = ?, delivery_status = ? WHERE id = ? AND managing_workspace_id = ? AND secret_hash = ?`, failedAt, status, invitationID, actor.WorkspaceID, hashSecret(secret))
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
