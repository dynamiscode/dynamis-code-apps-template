package identity

import (
	"context"
	"database/sql"
)

func (s *Service) BeginManagedWorkspaceEmailVerification(ctx context.Context, token, binding string) (NewEmailVerification, error) {
	if token == "" || binding == "" {
		return NewEmailVerification{}, ErrInvalidInvitation
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return NewEmailVerification{}, err
	}
	defer tx.Rollback()
	now := s.now().UTC()
	var id int64
	var email, secretHash, bindingHash, expiresAt string
	if err := s.queryRow(ctx, tx, `SELECT i.id, i.email, i.secret_hash, h.binding_hash, i.expires_at FROM managed_workspace_invitation_handoffs h JOIN managed_workspace_invitations i ON i.id = h.invitation_id WHERE h.token_hash = ? AND h.consumed_at IS NULL AND h.expires_at > ? AND i.secret_hash IS NOT NULL AND i.expires_at > ? AND i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL`, hashSecret(token), timestamp(now), timestamp(now)).Scan(&id, &email, &secretHash, &bindingHash, &expiresAt); err != nil || !equalSecretHash(binding, bindingHash) {
		return NewEmailVerification{}, ErrInvalidInvitation
	}
	expires, err := parseTimestamp(expiresAt)
	if err != nil {
		return NewEmailVerification{}, err
	}
	if max := now.Add(accountTokenLifetime); expires.After(max) {
		expires = max
	}
	proof, err := newSecret()
	if err != nil {
		return NewEmailVerification{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_invitation_verifications (token_hash, invitation_id, invitation_secret_hash, expires_at) VALUES (?, ?, ?, ?)`, hashSecret(proof), id, secretHash, timestamp(expires)); err != nil {
		return NewEmailVerification{}, err
	}
	if err := tx.Commit(); err != nil {
		return NewEmailVerification{}, err
	}
	return NewEmailVerification{Email: email, Secret: proof, ExpiresAt: expires}, nil
}

func (s *Service) RegisterManagedWorkspaceInvitee(ctx context.Context, proof, password string) (UserID, InvitationReturnHandoff, error) {
	if proof == "" || len(password) < 12 || len(password) > 1024 {
		return 0, InvitationReturnHandoff{}, ErrInvalidInvitation
	}
	passwordHash, err := hashPassword(password, s.passwordParams)
	if err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	token, err := newSecret()
	if err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	binding, err := newSecret()
	if err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	defer tx.Rollback()
	now := s.now().UTC()
	var invitationID int64
	var email, expiresAt string
	if err := s.queryRow(ctx, tx, `SELECT i.id, i.email, i.expires_at FROM managed_workspace_invitation_verifications v JOIN managed_workspace_invitations i ON i.id = v.invitation_id AND i.secret_hash = v.invitation_secret_hash WHERE v.token_hash = ? AND v.expires_at > ? AND i.expires_at > ? AND i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL`, hashSecret(proof), timestamp(now), timestamp(now)).Scan(&invitationID, &email, &expiresAt); err != nil {
		return 0, InvitationReturnHandoff{}, ErrInvalidInvitation
	}
	result, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_verifications WHERE token_hash = ?`, hashSecret(proof))
	if err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return 0, InvitationReturnHandoff{}, ErrInvalidInvitation
	}
	var userID UserID
	if err := s.queryRow(ctx, tx, `INSERT INTO users (email, password_hash, email_verified_at, created_at) VALUES (?, ?, ?, ?) RETURNING id`, email, passwordHash, timestamp(now), timestamp(now)).Scan(&userID); err != nil {
		return 0, InvitationReturnHandoff{}, ErrInvalidInvitation
	}
	expires, err := parseTimestamp(expiresAt)
	if err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	if max := now.Add(invitationReturnLifetime); expires.After(max) {
		expires = max
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_invitation_handoffs (token_hash, binding_hash, invitation_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`, hashSecret(token), hashSecret(binding), invitationID, timestamp(now), timestamp(expires)); err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	if err := tx.Commit(); err != nil {
		return 0, InvitationReturnHandoff{}, err
	}
	return userID, InvitationReturnHandoff{Token: token, Binding: binding, ExpiresAt: expires}, nil
}

// ManagedInvitationForEmailVerification peeks at a proof token without
// consuming it, mirroring the validity query in
// RegisterManagedWorkspaceInvitee. It returns the invited email.
func (s *Service) ManagedInvitationForEmailVerification(ctx context.Context, proof string) (string, error) {
	if proof == "" {
		return "", ErrInvalidInvitation
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := s.now().UTC()
	var email string
	if err := s.queryRow(ctx, tx, `SELECT i.email FROM managed_workspace_invitation_verifications v JOIN managed_workspace_invitations i ON i.id = v.invitation_id AND i.secret_hash = v.invitation_secret_hash WHERE v.token_hash = ? AND v.expires_at > ? AND i.expires_at > ? AND i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL`, hashSecret(proof), timestamp(now), timestamp(now)).Scan(&email); err != nil {
		return "", ErrInvalidInvitation
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return email, nil
}
