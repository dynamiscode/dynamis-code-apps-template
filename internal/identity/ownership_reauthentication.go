package identity

import (
	"context"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// BeginOwnershipReauthentication starts an OIDC login bound to the current session.
func (r *OIDCRegistry) BeginOwnershipReauthentication(ctx context.Context, s *Service, sessionSecret string, workspaceID WorkspaceID, operation string, target MemberID) (OIDCTransaction, string, error) {
	session, err := s.AuthenticateSession(ctx, sessionSecret)
	if err != nil {
		return OIDCTransaction{}, "", err
	}
	provider, ok := r.providers[session.OIDCProviderID]
	if session.AuthMethod != "oidc" || !ok {
		return OIDCTransaction{}, "", ErrInvalidCredentials
	}
	if operation != "propose" && operation != "accept" {
		return OIDCTransaction{}, "", ErrForbidden
	}
	var transferID string
	if operation == "accept" {
		if err := s.queryRow(ctx, s.db, `SELECT t.target_member_id, t.transfer_id FROM workspace_ownership_transfers t JOIN workspace_members m ON m.workspace_id = t.workspace_id AND m.id = t.target_member_id AND m.user_id = t.target_user_id WHERE t.workspace_id = ? AND t.target_user_id = ? AND t.expires_at > ?`, workspaceID, session.UserID, timestamp(s.now().UTC())).Scan(&target, &transferID); err != nil {
			return OIDCTransaction{}, "", ErrForbidden
		}
	} else {
		var exists int
		if err := s.queryRow(ctx, s.db, `SELECT 1 FROM workspace_members owner JOIN workspace_members target ON target.workspace_id = owner.workspace_id WHERE owner.workspace_id = ? AND owner.user_id = ? AND owner.role = 'owner' AND target.id = ? AND target.user_id <> owner.user_id`, workspaceID, session.UserID, target).Scan(&exists); err != nil {
			return OIDCTransaction{}, "", ErrForbidden
		}
	}
	transaction, err := s.beginOIDCTransactionFor(ctx, provider.id, session.ID, OIDCPurposeLink, session.UserID, provider.redirectURI)
	if err != nil {
		return OIDCTransaction{}, "", err
	}
	if _, err := s.exec(ctx, s.db, `INSERT INTO ownership_oidc_requests (state_hash, workspace_id, operation, target_member_id, transfer_id) VALUES (?, ?, ?, ?, ?)`, hashSecret(transaction.State), workspaceID, operation, target, transferID); err != nil {
		return OIDCTransaction{}, "", err
	}
	url := provider.oauth.AuthCodeURL(transaction.State, oauth2.S256ChallengeOption(transaction.PKCEVerifier), oauth2.SetAuthURLParam("nonce", transaction.Nonce), oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
	return transaction, url, nil
}

// CompleteOwnershipReauthentication exchanges the callback once and returns a session-bound, single-use proof.
func (r *OIDCRegistry) CompleteOwnershipReauthentication(ctx context.Context, s *Service, sessionSecret, state, verifier, nonce, code string) (string, error) {
	session, err := s.AuthenticateSession(ctx, sessionSecret)
	if err != nil {
		return "", err
	}
	provider, ok := r.providers[session.OIDCProviderID]
	if session.AuthMethod != "oidc" || !ok {
		return "", ErrInvalidCredentials
	}
	transaction, err := s.consumeOIDCTransactionFlow(ctx, provider.id, session.ID, state, verifier, nonce, provider.redirectURI)
	if err != nil || transaction.Purpose != OIDCPurposeLink || transaction.UserID != session.UserID {
		return "", ErrOIDCTransaction
	}
	var workspaceID WorkspaceID
	var operation, transferID string
	var target MemberID
	if err := s.queryRow(ctx, s.db, `DELETE FROM ownership_oidc_requests WHERE state_hash = ? RETURNING workspace_id, operation, target_member_id, transfer_id`, hashSecret(state)).Scan(&workspaceID, &operation, &target, &transferID); err != nil {
		return "", ErrOIDCTransaction
	}
	token, err := provider.oauth.Exchange(oidc.ClientContext(ctx, provider.client), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", ErrInvalidCredentials
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return "", ErrInvalidCredentials
	}
	idToken, err := provider.verifier.Verify(oidc.ClientContext(ctx, provider.client), raw)
	if err != nil || idToken.Issuer != provider.issuer || idToken.Subject == "" || idToken.Nonce != nonce {
		return "", ErrInvalidCredentials
	}
	var claims struct {
		AuthTime int64 `json:"auth_time"`
	}
	if err := idToken.Claims(&claims); err != nil || claims.AuthTime == 0 {
		return "", ErrInvalidCredentials
	}
	now := s.now().UTC()
	authTime := time.Unix(claims.AuthTime, 0)
	if !validOwnershipAuthTime(authTime, transaction.ExpiresAt.Add(-defaultOIDCLifetime), now) {
		return "", ErrInvalidCredentials
	}
	var user UserID
	if err := s.queryRow(ctx, s.db, `SELECT user_id FROM external_identities WHERE provider_id = ? AND issuer = ? AND subject = ?`, provider.id, idToken.Issuer, idToken.Subject).Scan(&user); err != nil || user != session.UserID {
		return "", ErrInvalidCredentials
	}
	proof, err := newSecret()
	if err != nil {
		return "", err
	}
	if _, err := s.exec(ctx, s.db, `INSERT INTO ownership_reauthentication_proofs (secret_hash, user_id, session_id, workspace_id, operation, target_member_id, transfer_id, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, hashSecret(proof), user, session.ID, workspaceID, operation, target, transferID, timestamp(now.Add(2*time.Minute))); err != nil {
		return "", err
	}
	return proof, nil
}

func validOwnershipAuthTime(authTime, started, now time.Time) bool {
	return !authTime.Before(started.Add(-time.Second)) && !authTime.After(now.Add(30*time.Second)) && !authTime.Before(now.Add(-2*time.Minute))
}
