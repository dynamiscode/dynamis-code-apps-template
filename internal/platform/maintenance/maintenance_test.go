package maintenance

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestSQLiteRetention(t *testing.T) {
	db, err := database.Open(context.Background(), config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	testRetention(t, db, config.SQLite)
}

func TestPostgresRetention(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	db, err := database.Open(context.Background(), config.Database{
		Driver: config.Postgres, URL: url, MaxOpenConns: 2, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	testRetention(t, db, config.Postgres)
}

func testRetention(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	if err := database.Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 25, 12, 0, 0, 100_000_000, time.UTC)
	old := stamp(now.Add(-400 * 24 * time.Hour))
	future := stamp(now.Add(time.Hour))
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, database.Rebind(driver, query), args...); err != nil {
			t.Fatal(err)
		}
	}
	var userKey int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, "INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id"), "maint@example.com", old).Scan(&userKey); err != nil {
		t.Fatal(err)
	}
	var workspaceID int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, "INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id"), "Maintenance", old).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)", workspaceID, userKey, "owner", old)
	exec(`INSERT INTO sessions (id, user_id, secret_hash, csrf_hash, auth_method, created_at, expires_at, revoked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, "session-old", userKey, "session-secret", "csrf", "local", old, future, old)
	// Invitation and token keys are integers assigned by the database.
	var invitationID, tokenID int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO invitations (workspace_id, invited_by_user_id, email, role, secret_hash, created_at, expires_at, accepted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`), workspaceID, userKey, "old.com", "viewer", "invite-secret", old, old, old).Scan(&invitationID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO invitation_return_handoffs (token_hash, binding_hash, invitation_id, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`, "handoff-token-hash", "handoff-binding-hash", invitationID, old, old)
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO api_tokens (user_id, workspace_id, name, secret_hash, scopes, created_at, revoked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`), userKey, workspaceID, "old", "token-secret", "clients:read", old, old).Scan(&tokenID); err != nil {
		t.Fatal(err)
	}
	var scimOldID int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO scim_tokens (workspace_id, created_by_user_id, secret_hash, created_at, revoked_at)
		VALUES (?, ?, ?, ?, ?)
		RETURNING id`), workspaceID, userKey, "scim-secret", old, old).Scan(&scimOldID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO oidc_transactions (state_hash, provider_id, browser_session_hash, pkce_verifier_hash, nonce_hash, redirect_uri, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, "state-old", "provider", "browser", "pkce", "nonce", "https://example.com/callback", old, old)
	exec(`INSERT INTO mfa_challenges (id, token_hash, user_id, purpose, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`, "mfa-challenge-old", "mfa-token-hash", userKey, "login", old, old)
	exec(`INSERT INTO email_verifications (id, user_id, email, token_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`, "verification-old", userKey, "maint@example.com", "verification-secret", old, old)
	exec(`INSERT INTO password_resets (id, user_id, token_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`, "reset-old", userKey, "reset-secret", old, old)
	exec(`INSERT INTO idempotency_records (key_hash, principal_kind, principal_key, workspace_id, operation, request_hash, result_json, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, "key-old", "user", int64(userKey), workspaceID, "create", "request", "{}", old, old)
	exec(`INSERT INTO use_case_idempotency_records (key_hash, principal_kind, principal_key, workspace_id, operation, request_hash, result_json, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, "usecase-key-old", "user", int64(userKey), workspaceID, "clients_create", "request", "{}", old, old)
	var clientEventOldID int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO client_events (workspace_id, client_id, event_type, client_version, occurred_at)
		VALUES (?, ?, ?, ?, ?) RETURNING id`), workspaceID, 1, "created", 1, old).Scan(&clientEventOldID); err != nil {
		t.Fatal(err)
	}
	var notificationOldID int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO notifications (user_id, workspace_id, notification_type, title, body, created_at)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`), userKey, workspaceID, "system", "Old", "Old", old).Scan(&notificationOldID); err != nil {
		t.Fatal(err)
	}
	var webhookID, eventKey, deliveryID int64
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO webhooks (workspace_id, name, url, secret_ciphertext, events, created_at)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`), workspaceID, "old", "https://example.com/hook", "ciphertext", "[\"client.created\"]", old).Scan(&webhookID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO webhook_events (workspace_id, event_type, created_at)
		VALUES (?, ?, ?) RETURNING id`), workspaceID, "client.created", old).Scan(&eventKey); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, database.Rebind(driver, `INSERT INTO webhook_deliveries (webhook_id, event_id, event_type, payload, attempt_count, status, next_attempt_at, created_at, delivered_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`), webhookID, eventKey, "client.created", "{}", 1, "delivered", nil, old, old).Scan(&deliveryID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO background_jobs (workspace_id, kind, deduplication_key, payload, status, attempt_count, available_at, completed_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, workspaceID, "webhook.delivery", strconv.FormatInt(deliveryID, 10), "{}", "succeeded", 1, old, old, old)
	exec(`INSERT INTO audit_events (event_type, auth_method, target_type, action, outcome, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, "old", "system", "instance", "test", "success", "{}", old)
	// Assistant audit rows follow the same 365-day audit retention, separate
	// from conversation inactivity retention: a 400-day-old AI event is pruned
	// while a 100-day-old one remains even though it is older than 90 days.
	exec(`INSERT INTO audit_events (event_type, auth_method, target_type, action, outcome, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, "assistant.tool.executed", "session", "ai_tool_call", "clients_update", "success",
		`{"operation":"clients_update","prompt":"PROMPT-BODY-SECRET"}`, old)
	recentAI := stamp(now.Add(-100 * 24 * time.Hour))
	exec(`INSERT INTO audit_events (event_type, auth_method, target_type, action, outcome, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, "assistant.approval.executed", "session", "ai_approval", "clients_update", "success",
		`{"operation":"clients_update","decision":"approve"}`, recentAI)

	boundary := []struct {
		event string
		at    string
		kept  int
	}{
		{"before_cutoff", "2025-08-25T12:00:00.099999999Z", 0},
		{"equal_variable", "2025-08-25T12:00:00.1Z", 0},
		{"equal_fixed", "2025-08-25T12:00:00.100000000Z", 0},
		{"after_short_fraction", "2025-08-25T12:00:00.11Z", 1},
		{"after_one_nanosecond", "2025-08-25T12:00:00.100000001Z", 1},
	}
	for _, row := range boundary {
		exec(`INSERT INTO audit_events (event_type, auth_method, target_type, action, outcome, metadata, created_at)
			VALUES (?, 'system', 'instance', 'test', 'success', '{}', ?)`, row.event, row.at)
	}

	result, err := Run(ctx, db, driver, now, 365*24*time.Hour)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Sessions < 1 || result.Invitations < 1 || result.APITokens < 1 || result.SCIMTokens < 1 || result.EmailVerifications < 1 || result.PasswordResets < 1 || result.InvitationHandoffs < 1 || result.Notifications < 1 ||
		result.MFAChallenges < 1 ||
		result.OIDCTransactions < 1 || result.Idempotency < 1 || result.UseCaseIdempotency < 1 ||
		result.ClientRealtimeReplay < 1 || result.WebhookDeliveries < 1 || result.BackgroundJobs < 1 || result.AuditEvents < 1 {
		t.Fatalf("Run() result = %+v", result)
	}
	for table, key := range map[string]any{
		"sessions": "session-old", "invitations": invitationID,
		"invitation_return_handoffs": "handoff-token-hash",
		"api_tokens":                 tokenID, "scim_tokens": scimOldID, "oidc_transactions": "state-old",
		"mfa_challenges":      "mfa-challenge-old",
		"idempotency_records": "key-old", "use_case_idempotency_records": "usecase-key-old", "client_events": clientEventOldID,
		"notifications":       notificationOldID,
		"email_verifications": "verification-old", "password_resets": "reset-old",
	} {
		var count int
		column := "id"
		if table == "oidc_transactions" {
			column = "state_hash"
		} else if table == "invitation_return_handoffs" {
			column = "token_hash"
		} else if table == "idempotency_records" || table == "use_case_idempotency_records" {
			column = "key_hash"
		}
		query := database.Rebind(driver, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = ?", table, column))
		if err := db.QueryRowContext(ctx, query, key).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s count = %d, error = %v", table, count, err)
		}
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, database.Rebind(driver, "SELECT COUNT(*) FROM webhook_events WHERE id = ?"), eventKey).Scan(&eventCount); err != nil || eventCount != 0 || result.WebhookEvents < 1 {
		t.Fatalf("webhook_events count = %d, result = %+v, error = %v", eventCount, result, err)
	}
	var deliveryCount, jobCount int
	if err := db.QueryRowContext(ctx, database.Rebind(driver, "SELECT COUNT(*) FROM webhook_deliveries WHERE id = ?"), deliveryID).Scan(&deliveryCount); err != nil || deliveryCount != 0 {
		t.Fatalf("webhook_deliveries count = %d, error = %v", deliveryCount, err)
	}
	if err := db.QueryRowContext(ctx, database.Rebind(driver, "SELECT COUNT(*) FROM background_jobs WHERE deduplication_key = ?"), strconv.FormatInt(deliveryID, 10)).Scan(&jobCount); err != nil || jobCount != 0 {
		t.Fatalf("background_jobs count = %d, error = %v", jobCount, err)
	}
	for _, row := range boundary {
		var count int
		err := db.QueryRowContext(ctx, database.Rebind(driver,
			"SELECT COUNT(*) FROM audit_events WHERE event_type = ? AND created_at = ?"), row.event, row.at).Scan(&count)
		if err != nil || count != row.kept {
			t.Errorf("audit event %s at %s: count = %d, want %d, error = %v", row.event, row.at, count, row.kept, err)
		}
	}
	var auditCount int
	if err := db.QueryRowContext(ctx, database.Rebind(driver,
		"SELECT COUNT(*) FROM audit_events WHERE event_type = ? AND created_at = ?"),
		"maintenance.retention_pruned", stamp(now)).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("retention audit count = %d, error = %v", auditCount, err)
	}
	if err := db.QueryRowContext(ctx, database.Rebind(driver,
		"SELECT COUNT(*) FROM audit_events WHERE event_type = ? AND created_at = ?"),
		"assistant.tool.executed", old).Scan(&auditCount); err != nil || auditCount != 0 {
		t.Fatalf("old assistant audit count = %d, error = %v", auditCount, err)
	}
	if err := db.QueryRowContext(ctx, database.Rebind(driver,
		"SELECT COUNT(*) FROM audit_events WHERE event_type = ? AND created_at = ?"),
		"assistant.approval.executed", recentAI).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("recent assistant audit count = %d, error = %v", auditCount, err)
	}
}
