package identity

import (
	"context"
	"database/sql"
)

// BeginInvitationEmailVerification sends proof to the invited address before a password can be chosen.
func (s *Service) BeginInvitationEmailVerification(ctx context.Context, secret string) (NewEmailVerification, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return NewEmailVerification{}, err
	}
	defer tx.Rollback()
	invitation, err := s.findInvitation(ctx, tx, secret)
	if err != nil {
		return NewEmailVerification{}, ErrInvalidInvitation
	}
	proof, err := newSecret()
	if err != nil {
		return NewEmailVerification{}, err
	}
	expires := s.now().UTC().Add(accountTokenLifetime)
	if invitation.ExpiresAt.Before(expires) {
		expires = invitation.ExpiresAt
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO invitation_email_verifications (token_hash, invitation_id, invitation_secret_hash, expires_at) VALUES (?, ?, ?, ?)`, hashSecret(proof), invitation.ID, hashSecret(secret), timestamp(expires)); err != nil {
		return NewEmailVerification{}, err
	}
	if err := tx.Commit(); err != nil {
		return NewEmailVerification{}, err
	}
	return NewEmailVerification{Email: invitation.Email, Secret: proof, ExpiresAt: expires}, nil
}

func (s *Service) invitationForEmailVerification(ctx context.Context, tx *sql.Tx, proof string) (Invitation, error) {
	if proof == "" {
		return Invitation{}, ErrInvalidInvitation
	}
	var invitationID InvitationID
	var expiresAt string
	var consumedAt sql.NullString
	if err := s.queryRow(ctx, tx, `
		SELECT v.invitation_id, v.expires_at, v.consumed_at
		FROM invitation_email_verifications v JOIN invitations i ON i.id = v.invitation_id
		WHERE v.token_hash = ? AND v.invitation_secret_hash = i.secret_hash
	`, hashSecret(proof)).Scan(&invitationID, &expiresAt, &consumedAt); err != nil {
		return Invitation{}, invitationDatabaseError(err, ErrInvalidInvitation)
	}
	expires, err := parseTimestamp(expiresAt)
	if err != nil || consumedAt.Valid || !s.now().UTC().Before(expires) {
		return Invitation{}, ErrInvalidInvitation
	}
	return s.invitationByID(ctx, tx, invitationID)
}

// InvitationForEmailVerification returns an active offer for a verified email link.
func (s *Service) InvitationForEmailVerification(ctx context.Context, proof string) (Invitation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Invitation{}, err
	}
	defer tx.Rollback()
	invitation, err := s.invitationForEmailVerification(ctx, tx, proof)
	if err != nil {
		return Invitation{}, err
	}
	if err := tx.Commit(); err != nil {
		return Invitation{}, err
	}
	return invitation, nil
}
