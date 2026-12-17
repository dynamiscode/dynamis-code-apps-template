package clients

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/mail"
)

var ErrEmailVerification = errors.New("email verification could not be completed")

const emailVerificationTimeLayout = "2006-01-02T15:04:05.000000000Z"

func verificationTime(t time.Time) string { return t.UTC().Format(emailVerificationTimeLayout) }

// EmailVerificationStatus describes verification of the current address only.
type EmailVerificationStatus struct {
	Verified   bool
	Method     string
	VerifiedAt *time.Time
}

// EmailVerification returns the current address's verification state to an authorized reader.
func (s *Service) EmailVerification(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID ClientID) (EmailVerificationStatus, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return EmailVerificationStatus{}, err
	}
	defer tx.Rollback()
	client, err := s.authorizedClient(ctx, tx, actor, workspace, clientID, clientRead)
	if err != nil {
		return EmailVerificationStatus{}, err
	}
	var email, method, created string
	err = s.queryRow(ctx, tx, `SELECT email, method, created_at FROM client_email_verification_history WHERE workspace_id = ? AND client_id = ? ORDER BY id DESC LIMIT 1`, workspace, clientID).Scan(&email, &method, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return EmailVerificationStatus{}, tx.Commit()
	}
	if err != nil {
		return EmailVerificationStatus{}, err
	}
	if email != client.Email || method == "address_changed" || email == "" {
		return EmailVerificationStatus{}, tx.Commit()
	}
	at, err := time.Parse(emailVerificationTimeLayout, created)
	if err != nil {
		return EmailVerificationStatus{}, err
	}
	if err := tx.Commit(); err != nil {
		return EmailVerificationStatus{}, err
	}
	return EmailVerificationStatus{Verified: true, Method: method, VerifiedAt: &at}, nil
}

// AttestEmail records staff evidence; it does not independently prove identity.
func (s *Service) AttestEmail(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID ClientID, evidence string) error {
	evidence = strings.TrimSpace(evidence)
	if evidence == "" || len(evidence) > 1000 {
		return ErrEmailVerification
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspace); err != nil {
		return err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, identity.WorkspaceUpdate); err != nil {
		return identity.ErrForbidden
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspace, clientID, clientUpdate)
	if err != nil {
		return err
	}
	if client.Email == "" {
		return ErrEmailVerification
	}
	result, err := s.exec(ctx, tx, `UPDATE clients SET email = email WHERE workspace_id = ? AND id = ? AND email = ?`, workspace, clientID, client.Email)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrEmailVerification
	}
	now := verificationTime(s.now())
	if _, err := s.exec(ctx, tx, `UPDATE client_email_challenges SET invalidated_at = ? WHERE workspace_id = ? AND client_id = ? AND consumed_at IS NULL AND invalidated_at IS NULL`, now, workspace, clientID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, actor_user_id, evidence, created_at) VALUES (?, ?, ?, 'attestation', ?, ?, ?)`, workspace, clientID, client.Email, actor.UserID, evidence, now); err != nil {
		return err
	}
	return tx.Commit()
}

// SendEmailVerification sends only a security code through the explicitly supplied sender.
func (s *Service) SendEmailVerification(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID ClientID, sender mail.Sender) error {
	if sender == nil {
		return ErrEmailVerification
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ErrEmailVerification
	}
	secret := base64.RawURLEncoding.EncodeToString(raw[:])
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspace); err != nil {
		return err
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspace, clientID, clientUpdate)
	if err != nil {
		return err
	}
	if client.Email == "" {
		return ErrEmailVerification
	}
	result, err := s.exec(ctx, tx, `UPDATE clients SET email = email WHERE workspace_id = ? AND id = ? AND email = ?`, workspace, clientID, client.Email)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrEmailVerification
	}
	now := s.now().UTC()
	var count int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM client_email_challenges WHERE workspace_id = ? AND client_id = ? AND created_at >= ?`, workspace, clientID, verificationTime(now.Add(-time.Hour))).Scan(&count); err != nil {
		return err
	}
	if count >= 3 {
		return ErrEmailVerification
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_challenges (token_hash, workspace_id, client_id, email, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`, identity.SecretHash(secret), workspace, clientID, client.Email, verificationTime(now), verificationTime(now.Add(24*time.Hour))); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := sender.Send(ctx, client.Email, "Verify your email address", "Your email verification code is: "+secret+"\nThis code expires in 24 hours."); err != nil {
		return ErrEmailVerification
	}
	return nil
}

// CompleteEmailVerification consumes a workspace-bound, unexpired code once.
func (s *Service) CompleteEmailVerification(ctx context.Context, workspace identity.WorkspaceID, secret string) error {
	if secret == "" {
		return ErrEmailVerification
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var clientID ClientID
	var email string
	err = s.queryRow(ctx, tx, `SELECT client_id, email FROM client_email_challenges WHERE workspace_id = ? AND token_hash = ?`, workspace, identity.SecretHash(secret)).Scan(&clientID, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEmailVerification
	}
	if err != nil {
		return err
	}
	result, err := s.exec(ctx, tx, `UPDATE clients SET email = email WHERE workspace_id = ? AND id = ? AND email = ?`, workspace, clientID, email)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrEmailVerification
	}
	now := verificationTime(s.now())
	result, err = s.exec(ctx, tx, `UPDATE client_email_challenges SET consumed_at = ? WHERE workspace_id = ? AND token_hash = ? AND email = ? AND consumed_at IS NULL AND invalidated_at IS NULL AND expires_at > ?`, now, workspace, identity.SecretHash(secret), email, now)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrEmailVerification
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, created_at) VALUES (?, ?, ?, 'challenge', ?)`, workspace, clientID, email, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) invalidateEmailVerification(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, clientID ClientID, email string, actor identity.UserID, now time.Time) error {
	at := verificationTime(now)
	if _, err := s.exec(ctx, tx, `UPDATE client_email_challenges SET invalidated_at = ? WHERE workspace_id = ? AND client_id = ? AND consumed_at IS NULL AND invalidated_at IS NULL`, at, workspace, clientID); err != nil {
		return err
	}
	_, err := s.exec(ctx, tx, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, actor_user_id, created_at) VALUES (?, ?, ?, 'address_changed', ?, ?)`, workspace, clientID, email, actor, at)
	return err
}
