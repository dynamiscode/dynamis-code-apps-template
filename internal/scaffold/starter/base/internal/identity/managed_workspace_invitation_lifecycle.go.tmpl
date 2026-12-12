package identity

import (
	"context"
	"database/sql"
	"time"
)

type ManagedWorkspaceInvitationSummary struct {
	ID              int64
	Email           string
	CreatedAt       time.Time
	ExpiresAt       time.Time
	Status          string
	DeliveryFailed  bool
	DeliveryUnknown bool
}

// Management writes lock the manager workspace before the target and graph.
func (s *Service) managedWorkspaceInvitationManager(ctx context.Context, tx *sql.Tx, actor Principal, permission Permission) error {
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, permission)
	if err != nil || (current.Role != Owner && current.Role != Admin) {
		return ErrForbidden
	}
	return nil
}

func (s *Service) ResendManagedWorkspaceInvitation(ctx context.Context, actor Principal, id int64, audit AuditContext) (string, error) {
	secret, err := newSecret()
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:resend"); err != nil {
		return "", err
	}
	if s.singleWorkspace.Load() {
		return "", ErrWorkspaceCreationDisabled
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET secret_hash = ?, invited_by_user_id = ?, delivery_status = 'unknown' WHERE id = ? AND managing_workspace_id = ? AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, hashSecret(secret), actor.UserID, id, actor.WorkspaceID, timestamp(now))
	if err != nil {
		return "", err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return "", ErrInvalidInvitation
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_handoffs WHERE invitation_id = ?`, id); err != nil {
		return "", err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_verifications WHERE invitation_id = ?`, id); err != nil {
		return "", err
	}
	if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, id, "resent", audit, now); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return secret, nil
}

func (s *Service) RevokeManagedWorkspaceInvitation(ctx context.Context, actor Principal, id int64, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:delete"); err != nil {
		return err
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET revoked_at = ?, secret_hash = NULL WHERE id = ? AND managing_workspace_id = ? AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, timestamp(now), id, actor.WorkspaceID, timestamp(now))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrInvalidInvitation
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_handoffs WHERE invitation_id = ?`, id); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_verifications WHERE invitation_id = ?`, id); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_offers WHERE invitation_id = ?`, id); err != nil {
		return err
	}
	if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, id, "revoked", audit, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) DeclineManagedWorkspaceInvitation(ctx context.Context, sessionSecret, token, binding string, audit AuditContext) error {
	session, err := s.AuthenticateSession(ctx, sessionSecret)
	if err != nil {
		return ErrInvalidInvitation
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	inv, err := s.managedWorkspaceInvitationOffer(ctx, tx, session, token, binding)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET declined_at = ?, secret_hash = NULL WHERE id = ? AND secret_hash IS NOT NULL AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, timestamp(now), inv.ID, timestamp(now))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrInvalidInvitation
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_handoffs WHERE invitation_id = ?`, inv.ID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_verifications WHERE invitation_id = ?`, inv.ID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_offers WHERE invitation_id = ?`, inv.ID); err != nil {
		return err
	}
	actor := Principal{UserID: session.UserID, WorkspaceID: inv.ManagingWorkspaceID, AuthMethod: session.AuthMethod}
	if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, inv.ID, "declined", audit, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListManagedWorkspaceInvitations(ctx context.Context, actor Principal) ([]ManagedWorkspaceInvitationSummary, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT id, email, created_at, expires_at, accepted_at, declined_at, revoked_at, delivery_failed_at, delivery_status FROM managed_workspace_invitations WHERE managing_workspace_id = ? ORDER BY created_at DESC, id DESC`), actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var invitations []ManagedWorkspaceInvitationSummary
	for rows.Next() {
		var inv ManagedWorkspaceInvitationSummary
		var createdAt, expiresAt string
		var acceptedAt, declinedAt, revokedAt, deliveryFailedAt, deliveryStatus sql.NullString
		if err := rows.Scan(&inv.ID, &inv.Email, &createdAt, &expiresAt, &acceptedAt, &declinedAt, &revokedAt, &deliveryFailedAt, &deliveryStatus); err != nil {
			return nil, err
		}
		inv.DeliveryFailed = deliveryFailedAt.Valid && (!deliveryStatus.Valid || deliveryStatus.String == "failed")
		inv.DeliveryUnknown = !deliveryStatus.Valid || deliveryStatus.String == "unknown"
		if inv.CreatedAt, err = parseTimestamp(createdAt); err != nil {
			return nil, err
		}
		if inv.ExpiresAt, err = parseTimestamp(expiresAt); err != nil {
			return nil, err
		}
		switch {
		case acceptedAt.Valid:
			inv.Status = "accepted"
		case declinedAt.Valid:
			inv.Status = "declined"
		case revokedAt.Valid:
			inv.Status = "revoked"
		case !now.Before(inv.ExpiresAt):
			inv.Status = "expired"
		default:
			inv.Status = "pending"
		}
		invitations = append(invitations, inv)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return invitations, nil
}
