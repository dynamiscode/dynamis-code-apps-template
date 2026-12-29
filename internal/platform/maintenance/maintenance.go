package maintenance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

const (
	transientRetention = 30 * 24 * time.Hour
	historyRetention   = 365 * 24 * time.Hour
	replayRetention    = 7 * 24 * time.Hour
)

type Result struct {
	AuditEvents          int64 `json:"auditEvents"`
	MFAChallenges        int64 `json:"mfaChallenges"`
	Sessions             int64 `json:"sessions"`
	Invitations          int64 `json:"invitations"`
	APITokens            int64 `json:"apiTokens"`
	SCIMTokens           int64 `json:"scimTokens"`
	OIDCTransactions     int64 `json:"oidcTransactions"`
	InvitationHandoffs   int64 `json:"invitationHandoffs"`
	EmailVerifications   int64 `json:"emailVerifications"`
	PasswordResets       int64 `json:"passwordResets"`
	Idempotency          int64 `json:"idempotencyRecords"`
	UseCaseIdempotency   int64 `json:"useCaseIdempotencyRecords"`
	ClientRealtimeReplay int64 `json:"clientRealtimeReplay"`
	Notifications        int64 `json:"notifications"`
	WebhookDeliveries    int64 `json:"webhookDeliveries"`
	WebhookEvents        int64 `json:"webhookEvents"`
	BackgroundJobs       int64 `json:"backgroundJobs"`
}

func Run(
	ctx context.Context,
	db *sql.DB,
	driver config.DatabaseDriver,
	now time.Time,
	auditRetention time.Duration,
) (Result, error) {
	now = now.UTC()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback()

	result := Result{}
	cutoff := cutoffStamp(now)
	transientCutoff := cutoffStamp(now.Add(-transientRetention))
	historyCutoff := cutoffStamp(now.Add(-historyRetention))
	deletions := []struct {
		query string
		args  []any
		count *int64
	}{
		{"DELETE FROM idempotency_records WHERE " + atOrBefore("expires_at"), []any{cutoff}, &result.Idempotency},
		{"DELETE FROM use_case_idempotency_records WHERE " + atOrBefore("expires_at"), []any{cutoff}, &result.UseCaseIdempotency},
		{"DELETE FROM oidc_transactions WHERE " + atOrBefore("expires_at"), []any{cutoff}, &result.OIDCTransactions},
		{"DELETE FROM invitation_return_handoffs WHERE " + atOrBefore("expires_at"), []any{cutoff}, &result.InvitationHandoffs},
		{"DELETE FROM mfa_challenges WHERE " + atOrBefore("expires_at") + " OR " + atOrBefore("consumed_at"), []any{cutoff, transientCutoff}, &result.MFAChallenges},
		{"DELETE FROM email_verifications WHERE " + atOrBefore("expires_at") + " OR " + atOrBefore("consumed_at"), []any{cutoff, transientCutoff}, &result.EmailVerifications},
		{"DELETE FROM password_resets WHERE " + atOrBefore("expires_at") + " OR " + atOrBefore("consumed_at"), []any{cutoff, transientCutoff}, &result.PasswordResets},
		{"DELETE FROM sessions WHERE " + atOrBefore("expires_at") + " OR " + atOrBefore("revoked_at"), []any{cutoff, transientCutoff}, &result.Sessions},
		{`DELETE FROM invitations WHERE ` + atOrBefore("created_at") + ` AND
			(accepted_at IS NOT NULL OR expired_at IS NOT NULL OR revoked_at IS NOT NULL)`, []any{historyCutoff}, &result.Invitations},
		{`DELETE FROM api_tokens WHERE ` + atOrBefore("created_at") + ` AND
			(revoked_at IS NOT NULL OR ` + atOrBefore("expires_at") + `)`, []any{historyCutoff, cutoff}, &result.APITokens},
		{"DELETE FROM scim_tokens WHERE " + atOrBefore("created_at") + " AND revoked_at IS NOT NULL", []any{historyCutoff}, &result.SCIMTokens},
		{"DELETE FROM client_events WHERE " + atOrBefore("occurred_at"), []any{cutoffStamp(now.Add(-replayRetention))}, &result.ClientRealtimeReplay},
		{"DELETE FROM notifications WHERE " + atOrBefore("created_at"), []any{historyCutoff}, &result.Notifications},
		{"DELETE FROM webhook_deliveries WHERE status <> 'pending' AND " + atOrBefore("created_at"), []any{historyCutoff}, &result.WebhookDeliveries},
		// Runs after the delivery prune, so events whose deliveries are gone are
		// removed here. Events that still have deliveries are kept.
		{`DELETE FROM webhook_events WHERE ` + atOrBefore("created_at") + ` AND NOT EXISTS (
			SELECT 1 FROM webhook_deliveries d WHERE d.event_id = webhook_events.id)`, []any{historyCutoff}, &result.WebhookEvents},
		{"DELETE FROM background_jobs WHERE status IN ('succeeded', 'failed') AND " + atOrBefore("completed_at"), []any{historyCutoff}, &result.BackgroundJobs},
		{"DELETE FROM audit_events WHERE " + atOrBefore("created_at"), []any{cutoffStamp(now.Add(-auditRetention))}, &result.AuditEvents},
	}
	for _, deletion := range deletions {
		execResult, err := tx.ExecContext(
			ctx, database.Rebind(driver, deletion.query), deletion.args...,
		)
		if err != nil {
			return Result{}, err
		}
		*deletion.count, err = execResult.RowsAffected()
		if err != nil {
			return Result{}, err
		}
	}
	metadata, err := json.Marshal(result)
	if err != nil {
		return Result{}, err
	}
	_, err = tx.ExecContext(ctx, database.Rebind(driver, `
		INSERT INTO audit_events (
			event_type, actor_user_id, auth_method, workspace_id,
			target_type, target_key, action, outcome, request_id,
			source_address, metadata, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), "maintenance.retention_pruned", nil, "system", nil,
		"instance", nil, "maintenance.prune", "success", nil, nil,
		string(metadata), stamp(now))
	if err != nil {
		return Result{}, fmt.Errorf("record retention audit: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Result{}, err
	}
	return result, nil
}

// Right-pad stored UTC fractions to nanoseconds for an exact comparison without rewriting rows.
func atOrBefore(column string) string {
	return "substr(" + column + ", 1, 19) || '.' || substr(replace(substr(" + column + ", 21), 'Z', '') || '000000000', 1, 9) <= ?"
}

func cutoffStamp(value time.Time) string {
	return value.Format("2006-01-02T15:04:05.000000000")
}

func stamp(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}
