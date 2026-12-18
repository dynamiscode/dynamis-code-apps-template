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
)

var ErrCustomerGrant = errors.New("customer grant unavailable")

const customerGrantManage identity.Permission = "customer_grants:manage"

type CustomerGrantStatus struct {
	Email     string `json:"email"`
	Status    string `json:"status"`
	CanManage bool   `json:"canManage"`
}
type CustomerGrantInvitation struct {
	Code      string `json:"code"`
	ExpiresAt string `json:"expiresAt"`
}
type CustomerGrantReview struct {
	WorkspaceName string `json:"workspaceName"`
	ClientName    string `json:"clientName"`
	Email         string `json:"email"`
}

func (s *Service) CustomerGrantStatus(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ClientID) (CustomerGrantStatus, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CustomerGrantStatus{}, err
	}
	defer tx.Rollback()
	client, err := s.authorizedClient(ctx, tx, actor, workspace, id, clientRead)
	if err != nil {
		return CustomerGrantStatus{}, err
	}
	status := CustomerGrantStatus{Email: client.Email, Status: "none"}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, customerGrantManage)
	status.CanManage = err == nil && plan.Allows(clientAttributes(client))
	var email, expires string
	var accepted, revoked sql.NullString
	err = s.queryRow(ctx, tx, `SELECT email, expires_at, accepted_at, revoked_at FROM customer_grants WHERE workspace_id = ? AND client_id = ? ORDER BY created_at DESC, token_hash DESC LIMIT 1`, workspace, id).Scan(&email, &expires, &accepted, &revoked)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return status, err
	}
	if err == nil {
		switch {
		case revoked.Valid || email != client.Email:
			status.Status = "revoked"
		case accepted.Valid:
			status.Status = "accepted"
		case expires <= verificationTime(s.now()):
			status.Status = "expired"
		default:
			status.Status = "pending"
		}
	}
	return status, tx.Commit()
}

func (s *Service) IssueCustomerGrant(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ClientID, evidence string) (CustomerGrantInvitation, error) {
	evidence = strings.TrimSpace(evidence)
	if evidence == "" || len(evidence) > 1000 {
		return CustomerGrantInvitation{}, ErrCustomerGrant
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return CustomerGrantInvitation{}, err
	}
	code := base64.RawURLEncoding.EncodeToString(raw[:])
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CustomerGrantInvitation{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspace); err != nil {
		return CustomerGrantInvitation{}, err
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspace, id, customerGrantManage)
	if err != nil {
		return CustomerGrantInvitation{}, err
	}
	if !s.readableClient(ctx, tx, actor, workspace, client) || client.Email == "" || client.ArchivedAt != nil {
		return CustomerGrantInvitation{}, ErrCustomerGrant
	}
	lock, err := s.exec(ctx, tx, `UPDATE clients SET email = email WHERE workspace_id = ? AND id = ? AND email = ?`, workspace, id, client.Email)
	if err != nil {
		return CustomerGrantInvitation{}, err
	}
	if n, _ := lock.RowsAffected(); n != 1 {
		return CustomerGrantInvitation{}, ErrCustomerGrant
	}
	now := s.now().UTC()
	var count int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM customer_grants WHERE workspace_id = ? AND client_id = ? AND created_at >= ?`, workspace, id, verificationTime(now.Add(-time.Hour))).Scan(&count); err != nil {
		return CustomerGrantInvitation{}, err
	}
	if count >= 3 {
		return CustomerGrantInvitation{}, ErrCustomerGrant
	}
	if _, err := s.exec(ctx, tx, `UPDATE customer_grants SET revoked_at = ? WHERE workspace_id = ? AND client_id = ? AND revoked_at IS NULL`, verificationTime(now), workspace, id); err != nil {
		return CustomerGrantInvitation{}, err
	}
	expiry := verificationTime(now.Add(24 * time.Hour))
	if _, err := s.exec(ctx, tx, `INSERT INTO customer_grants (token_hash, workspace_id, client_id, email, attested_by, evidence, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, identity.SecretHash(code), workspace, id, client.Email, actor.UserID, evidence, verificationTime(now), expiry); err != nil {
		return CustomerGrantInvitation{}, err
	}
	if err := s.recordAudit(ctx, tx, actor, workspace, identity.AuditContext{}, auditRecord{eventType: "customer_grant.issued", action: "customer_grant.issue", targetType: "client", targetKey: int64(id), metadata: "{}", at: now}); err != nil {
		return CustomerGrantInvitation{}, err
	}
	if err := tx.Commit(); err != nil {
		return CustomerGrantInvitation{}, err
	}
	return CustomerGrantInvitation{Code: code, ExpiresAt: expiry}, nil
}

func (s *Service) RevokeCustomerGrant(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ClientID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspace); err != nil {
		return err
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspace, id, customerGrantManage)
	if err != nil {
		return err
	}
	if !s.readableClient(ctx, tx, actor, workspace, client) {
		return ErrCustomerGrant
	}
	if _, err := s.exec(ctx, tx, `UPDATE clients SET email = email WHERE workspace_id = ? AND id = ?`, workspace, id); err != nil {
		return err
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE customer_grants SET revoked_at = ? WHERE workspace_id = ? AND client_id = ? AND revoked_at IS NULL`, verificationTime(now), workspace, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		if err := s.recordAudit(ctx, tx, actor, workspace, identity.AuditContext{}, auditRecord{eventType: "customer_grant.revoked", action: "customer_grant.revoke", targetType: "client", targetKey: int64(id), metadata: "{}", at: now}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CustomerCanAccessClient rechecks the current account and client addresses on every access.
func (s *Service) CustomerCanAccessClient(ctx context.Context, user identity.UserID, workspace identity.WorkspaceID, id ClientID) bool {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false
	}
	defer tx.Rollback()
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, "clients")
	if err != nil || !available {
		return false
	}
	var allowed int
	err = s.queryRow(ctx, tx, `SELECT 1 FROM customer_grants g JOIN clients c ON c.workspace_id = g.workspace_id AND c.id = g.client_id JOIN users u ON u.id = g.user_id WHERE g.workspace_id = ? AND g.client_id = ? AND g.user_id = ? AND g.accepted_at IS NOT NULL AND g.revoked_at IS NULL AND c.archived_at IS NULL AND c.email = g.email AND u.email = g.email AND u.email_verified_at IS NOT NULL LIMIT 1`, workspace, id, user).Scan(&allowed)
	return err == nil && allowed == 1 && tx.Commit() == nil
}

func (s *Service) customerGrantAttempt(ctx context.Context, user identity.UserID) error {
	now := s.now().UTC().Truncate(time.Minute)
	if _, err := s.exec(ctx, s.db, `DELETE FROM customer_grant_attempts WHERE window_start < ?`, verificationTime(now.Add(-24*time.Hour))); err != nil {
		return ErrCustomerGrant
	}
	window := verificationTime(now)
	result, err := s.exec(ctx, s.db, `INSERT INTO customer_grant_attempts (user_id, window_start, attempts) VALUES (?, ?, 1) ON CONFLICT (user_id, window_start) DO UPDATE SET attempts = customer_grant_attempts.attempts + 1 WHERE customer_grant_attempts.attempts < 20`, user, window)
	if err != nil {
		return ErrCustomerGrant
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return ErrCustomerGrant
	}
	return nil
}

func (s *Service) ReviewCustomerGrant(ctx context.Context, user identity.UserID, code string) (CustomerGrantReview, error) {
	if s.customerGrantAttempt(ctx, user) != nil || len(code) != 43 {
		return CustomerGrantReview{}, ErrCustomerGrant
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CustomerGrantReview{}, ErrCustomerGrant
	}
	defer tx.Rollback()
	var result CustomerGrantReview
	var workspace identity.WorkspaceID
	err = s.queryRow(ctx, tx, `SELECT w.name, c.display_name, g.email, g.workspace_id FROM customer_grants g JOIN clients c ON c.workspace_id = g.workspace_id AND c.id = g.client_id JOIN workspaces w ON w.id = g.workspace_id JOIN users u ON u.id = ? AND u.email = g.email AND u.email_verified_at IS NOT NULL WHERE g.token_hash = ? AND g.revoked_at IS NULL AND g.accepted_at IS NULL AND g.expires_at > ? AND c.email = g.email AND c.archived_at IS NULL`, user, identity.SecretHash(code), verificationTime(s.now())).Scan(&result.WorkspaceName, &result.ClientName, &result.Email, &workspace)
	if err != nil {
		return CustomerGrantReview{}, ErrCustomerGrant
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, "clients")
	if err != nil || !available || tx.Commit() != nil {
		return CustomerGrantReview{}, ErrCustomerGrant
	}
	return result, nil
}

func (s *Service) AcceptCustomerGrant(ctx context.Context, user identity.UserID, code string) error {
	if s.customerGrantAttempt(ctx, user) != nil || len(code) != 43 {
		return ErrCustomerGrant
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ErrCustomerGrant
	}
	defer tx.Rollback()
	var workspace identity.WorkspaceID
	var id ClientID
	var email string
	if err := s.queryRow(ctx, tx, `SELECT workspace_id, client_id, email FROM customer_grants WHERE token_hash = ?`, identity.SecretHash(code)).Scan(&workspace, &id, &email); err != nil {
		return ErrCustomerGrant
	}
	if err := s.admitMutation(ctx, tx, workspace); err != nil {
		return ErrCustomerGrant
	}
	lock, err := s.exec(ctx, tx, `UPDATE clients SET email = email WHERE workspace_id = ? AND id = ? AND email = ? AND archived_at IS NULL`, workspace, id, email)
	if err != nil {
		return ErrCustomerGrant
	}
	if n, _ := lock.RowsAffected(); n != 1 {
		return ErrCustomerGrant
	}
	now := verificationTime(s.now())
	result, err := s.exec(ctx, tx, `UPDATE customer_grants SET accepted_at = ?, user_id = ? WHERE token_hash = ? AND revoked_at IS NULL AND accepted_at IS NULL AND expires_at > ? AND EXISTS (SELECT 1 FROM users WHERE id = ? AND email = ? AND email_verified_at IS NOT NULL)`, now, user, identity.SecretHash(code), now, user, email)
	if err != nil {
		return ErrCustomerGrant
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return ErrCustomerGrant
	}
	if err := tx.Commit(); err != nil {
		return ErrCustomerGrant
	}
	return nil
}
