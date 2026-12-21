package clients

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

var ErrPromotionalWithdrawal = errors.New("promotional withdrawal could not be completed")

// IssuePromotionalWithdrawal creates a single-use capability token bound to
// the client's current promotional email grant. The raw token is returned only
// to the caller and only its hash is stored. DCS-517 owns embedding the link in
// outbound email and serializing dispatch with withdrawal.
func (s *Service) IssuePromotionalWithdrawal(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) (string, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err = s.admitMutation(ctx, tx, workspaceID); err != nil {
		return "", err
	}
	client, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:create")
	if err != nil {
		return "", err
	}
	if _, err = s.exec(ctx, tx, `UPDATE clients SET version = version WHERE workspace_id = ? AND id = ?`, workspaceID, clientID); err != nil {
		return "", err
	}
	var version int64
	var address, decision, grantCreated string
	err = s.queryRow(ctx, tx, `SELECT id, address, decision, created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = 'promotional' AND channel = 'email' ORDER BY id DESC LIMIT 1`, workspaceID, clientID).Scan(&version, &address, &decision, &grantCreated)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrPromotionalWithdrawal
	}
	if err != nil {
		return "", err
	}
	if address == "" || address != client.Email || decision != "granted" {
		return "", ErrPromotionalWithdrawal
	}
	var changed int
	if err = s.queryRow(ctx, tx, `SELECT COUNT(*) FROM client_email_verification_history WHERE workspace_id = ? AND client_id = ? AND method = 'address_changed' AND created_at >= ?`, workspaceID, clientID, grantCreated).Scan(&changed); err != nil {
		return "", err
	}
	if changed > 0 {
		return "", ErrPromotionalWithdrawal
	}
	var raw [32]byte
	if _, err = rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	if _, err = s.exec(ctx, tx, `INSERT INTO client_promotional_withdrawal_tokens (token_hash, workspace_id, client_id, address, grant_version, created_at) VALUES (?, ?, ?, ?, ?, ?)`, identity.SecretHash(token), workspaceID, clientID, address, version, formatTime(s.now().UTC())); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return token, nil
}

// WithdrawPromotionalPermission consumes a capability token once while its
// bound address and promotional grant version are still current. Invalid,
// repeated, stale, and changed-address tokens return ErrPromotionalWithdrawal
// so callers can produce one generic outcome.
func (s *Service) WithdrawPromotionalPermission(ctx context.Context, token string) (err error) {
	if raw, decodeErr := base64.RawURLEncoding.DecodeString(token); decodeErr != nil || len(raw) != 32 || len(token) != 43 {
		return ErrPromotionalWithdrawal
	}
	for attempt := range 5 {
		err = s.withdrawPromotionalPermissionOnce(ctx, token)
		if err == nil || !serializationFailure(err) {
			return err
		}
		if attempt == 4 {
			return ErrPromotionalWithdrawal
		}
	}
	return ErrPromotionalWithdrawal
}

func (s *Service) withdrawPromotionalPermissionOnce(ctx context.Context, token string) (err error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var workspaceID identity.WorkspaceID
	var clientID ClientID
	var address string
	var version int64
	err = s.queryRow(ctx, tx, `SELECT workspace_id, client_id, address, grant_version FROM client_promotional_withdrawal_tokens WHERE token_hash = ? AND consumed_at IS NULL AND invalidated_at IS NULL`, identity.SecretHash(token)).Scan(&workspaceID, &clientID, &address, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPromotionalWithdrawal
	}
	if err != nil {
		return err
	}
	if err = s.admitMutation(ctx, tx, workspaceID); err != nil {
		return err
	}
	if _, err = s.exec(ctx, tx, `UPDATE clients SET version = version WHERE workspace_id = ? AND id = ?`, workspaceID, clientID); err != nil {
		return err
	}
	var currentAddress, decision, grantAddress, policy, wording, grantCreated string
	var currentVersion int64
	if err = s.queryRow(ctx, tx, `SELECT email FROM clients WHERE workspace_id = ? AND id = ?`, workspaceID, clientID).Scan(&currentAddress); err != nil {
		return err
	}
	if err = s.queryRow(ctx, tx, `SELECT id, address, decision, policy_version, wording, created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = 'promotional' AND channel = 'email' ORDER BY id DESC LIMIT 1`, workspaceID, clientID).Scan(&currentVersion, &grantAddress, &decision, &policy, &wording, &grantCreated); err != nil {
		return err
	}
	if currentVersion != version || decision != "granted" || currentAddress != address || grantAddress != address {
		return ErrPromotionalWithdrawal
	}
	var changed int
	if err = s.queryRow(ctx, tx, `SELECT COUNT(*) FROM client_email_verification_history WHERE workspace_id = ? AND client_id = ? AND method = 'address_changed' AND created_at >= ?`, workspaceID, clientID, grantCreated).Scan(&changed); err != nil {
		return err
	}
	if changed > 0 {
		return ErrPromotionalWithdrawal
	}
	nowTime := s.now().UTC()
	now := formatTime(nowTime)
	result, err := s.exec(ctx, tx, `UPDATE client_promotional_withdrawal_tokens SET consumed_at = ? WHERE token_hash = ? AND consumed_at IS NULL AND invalidated_at IS NULL`, now, identity.SecretHash(token))
	if err != nil {
		return err
	}
	if changedRows, err := result.RowsAffected(); err != nil || changedRows != 1 {
		return ErrPromotionalWithdrawal
	}
	if _, err = s.exec(ctx, tx, `INSERT INTO client_communication_preference_events (workspace_id, client_id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at) VALUES (?, ?, NULL, 'promotional', 'email', 'withdrawn', 'Recipient unsubscribe link', ?, ?, ?, ?)`, workspaceID, clientID, policy, wording, address, now); err != nil {
		return err
	}
	if err = s.suppressPendingEmailDispatchesTx(ctx, tx, workspaceID, clientID, EmailDispatchPurposePromotional, "withdrawn", nowTime); err != nil {
		return err
	}
	return tx.Commit()
}
