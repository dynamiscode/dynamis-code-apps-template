package workspaceai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

var testKey = []byte("01234567890123456789012345678901")

func testKeys() secretbox.Keyring {
	return secretbox.New(map[int][]byte{config.GeneralKeyVersion: testKey}, config.GeneralKeyVersion)
}

type fixture struct {
	service *Service
	db      *sql.DB
	owner   identity.Principal
	boot    identity.BootstrapResult
}

func newSQLiteFixture(t *testing.T, verified bool) fixture {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadSharedFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return newFixture(t, db, config.SQLite, verified)
}

func newFixture(t *testing.T, db *sql.DB, driver config.DatabaseDriver, verified bool) fixture {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{
		service: NewService(db, driver, auth, testKeys(), verified),
		db:      db, owner: owner, boot: boot,
	}
}

func newPostgresFixture(t *testing.T, verified bool) fixture {
	t.Helper()
	db := testdb.Postgres(t)
	return newFixture(t, db, config.Postgres, verified)
}

func insertMemberPrincipal(t *testing.T, f fixture, email string, role identity.Role) identity.Principal {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID int64
	if err := f.db.QueryRow(f.service.bind(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`), email, "unused-hash", now).Scan(&userID); err != nil {
		t.Fatalf("insert member user %s: %v", email, err)
	}
	if _, err := f.db.Exec(f.service.bind(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`), f.boot.WorkspaceID, userID, role, now); err != nil {
		t.Fatalf("insert member %s: %v", email, err)
	}
	return identity.Principal{UserID: identity.UserID(userID), WorkspaceID: f.boot.WorkspaceID, Role: role}
}

func validInput(revision int64, model, apiKey string) SaveInput {
	return SaveInput{
		Revision: revision, Provider: ProviderOpenAI, Model: model,
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000, APIKey: apiKey,
	}
}

func auditCount(t *testing.T, db *sql.DB, workspace identity.WorkspaceID) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE workspace_id = $1`, workspace).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestSaveMasksKeyAndSeparatesPreferenceFromActivationGate(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, false)
	initial, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Status != StatusDisabled || initial.Configured || initial.Revision != 0 || initial.ActivationGateOpen {
		t.Fatalf("initial settings = %+v", initial)
	}

	incomplete, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(0, "", ""), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if incomplete.Status != StatusConfigurationIncomplete || incomplete.APIKeySet || incomplete.Revision != 1 {
		t.Fatalf("incomplete settings = %+v", incomplete)
	}
	if _, err := f.service.Enable(ctx, f.owner, f.boot.WorkspaceID, incomplete.Revision, identity.AuditContext{}); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("enable incomplete error = %v, want ErrIncomplete", err)
	}

	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(incomplete.Revision, "gpt-approved", "sk-secret-value"), identity.AuditContext{RequestID: "req-1"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != StatusReady || !saved.APIKeySet || saved.SavedEnabled || saved.Revision != 2 {
		t.Fatalf("saved settings = %+v", saved)
	}
	encoded, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "sk-secret-value") {
		t.Fatalf("masked settings leaked credential: %s", encoded)
	}
	var ciphertext string
	var version int
	if err := f.db.QueryRow(`SELECT encrypted_api_key, secret_key_version FROM workspace_ai_settings WHERE workspace_id = $1`, f.boot.WorkspaceID).Scan(&ciphertext, &version); err != nil {
		t.Fatal(err)
	}
	if ciphertext == "" || strings.Contains(ciphertext, "sk-secret-value") || version != config.GeneralKeyVersion {
		t.Fatalf("stored credential is not sealed with the configured key: %q v%d", ciphertext, version)
	}
	if _, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}

	blocked, err := f.service.Enable(ctx, f.owner, f.boot.WorkspaceID, saved.Revision, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if blocked.Status != StatusActivationBlocked || !blocked.SavedEnabled || blocked.ActivationGateOpen {
		t.Fatalf("closed-gate enable = %+v", blocked)
	}

	if _, err := f.service.Disable(ctx, f.owner, f.boot.WorkspaceID, blocked.Revision, false, identity.AuditContext{}); !errors.Is(err, ErrConfirmationRequired) {
		t.Fatalf("unconfirmed disable error = %v, want confirmation required", err)
	}
	disabled, err := f.service.Disable(ctx, f.owner, f.boot.WorkspaceID, blocked.Revision, true, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if disabled.Status != StatusReady || disabled.SavedEnabled || disabled.Revision != 4 {
		t.Fatalf("disabled settings = %+v", disabled)
	}

	open := NewService(f.db, config.SQLite, f.service.auth, testKeys(), true)
	enabled, err := open.Enable(ctx, f.owner, f.boot.WorkspaceID, disabled.Revision, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if enabled.Status != StatusEnabled || !enabled.SavedEnabled || !enabled.ActivationGateOpen {
		t.Fatalf("open-gate enable = %+v", enabled)
	}
	if reopened, err := open.Get(ctx, f.owner, f.boot.WorkspaceID); err != nil || reopened.Status != StatusEnabled {
		t.Fatalf("reopened settings = %+v, err=%v", reopened, err)
	}

	rows, err := f.db.Query(`SELECT metadata FROM audit_events WHERE workspace_id = $1`, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var metadata string
		if err := rows.Scan(&metadata); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(metadata, "sk-secret-value") {
			t.Fatalf("audit metadata leaked credential: %s", metadata)
		}
	}
}

func TestSaveBlankKeyKeepsStoredCiphertextAndRotationReplacesIt(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, false)
	first, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(0, "gpt-one", "sk-first"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := f.db.QueryRow(`SELECT encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = $1`, f.boot.WorkspaceID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	kept, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(first.Revision, "gpt-two", ""), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if kept.Model != "gpt-two" || !kept.APIKeySet || kept.Revision != first.Revision+1 {
		t.Fatalf("blank-key save = %+v", kept)
	}
	var afterKeep string
	if err := f.db.QueryRow(`SELECT encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = $1`, f.boot.WorkspaceID).Scan(&afterKeep); err != nil {
		t.Fatal(err)
	}
	if afterKeep != before {
		t.Fatal("blank key replaced the stored ciphertext")
	}
	rotated, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(kept.Revision, "gpt-two", "sk-replacement"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var afterRotate string
	if err := f.db.QueryRow(`SELECT encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = $1`, f.boot.WorkspaceID).Scan(&afterRotate); err != nil {
		t.Fatal(err)
	}
	if afterRotate == before || !rotated.APIKeySet || rotated.Revision != kept.Revision+1 {
		t.Fatalf("rotation did not replace credential: %+v", rotated)
	}
}

func TestStaleSavePreservesPreviousConfigurationAndAudit(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, false)
	first, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(0, "gpt-one", "sk-first"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var ciphertextBefore string
	if err := f.db.QueryRow(`SELECT encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = $1`, f.boot.WorkspaceID).Scan(&ciphertextBefore); err != nil {
		t.Fatal(err)
	}
	auditsBefore := auditCount(t, f.db, f.boot.WorkspaceID)
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(first.Revision-1, "gpt-other", "sk-other"), identity.AuditContext{}); !errors.Is(err, ErrSettingsStale) {
		t.Fatalf("stale save error = %v, want ErrSettingsStale", err)
	}
	after, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Model != "gpt-one" || after.Revision != first.Revision {
		t.Fatalf("stale save changed settings: %+v", after)
	}
	var ciphertextAfter string
	if err := f.db.QueryRow(`SELECT encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = $1`, f.boot.WorkspaceID).Scan(&ciphertextAfter); err != nil {
		t.Fatal(err)
	}
	if ciphertextAfter != ciphertextBefore || auditCount(t, f.db, f.boot.WorkspaceID) != auditsBefore {
		t.Fatal("stale save changed credential or audit state")
	}
}

func TestFailedEncryptionAndAuditRollbackKeepPreviousState(t *testing.T) {
	exerciseRollback(t, newSQLiteFixture(t, false), "sqlite")
}

func TestFailedEncryptionAndAuditRollbackKeepPreviousStatePostgres(t *testing.T) {
	exerciseRollback(t, newPostgresFixture(t, false), "postgres")
}

func exerciseRollback(t *testing.T, f fixture, name string) {
	t.Helper()
	ctx := context.Background()
	first, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(0, "gpt-one", "sk-first"), identity.AuditContext{})
	if err != nil {
		t.Fatalf("%s seed: %v", name, err)
	}
	var ciphertextBefore string
	if err := f.db.QueryRow(f.service.bind(`SELECT encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = ?`), f.boot.WorkspaceID).Scan(&ciphertextBefore); err != nil {
		t.Fatal(err)
	}
	auditsBefore := auditCount(t, f.db, f.boot.WorkspaceID)

	noKey := NewService(f.db, f.service.driver, f.service.auth, secretbox.New(nil, 0), false)
	if _, err := noKey.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(first.Revision, "gpt-two", "sk-new"), identity.AuditContext{}); !errors.Is(err, ErrSecretKey) {
		t.Fatalf("%s encryption failure error = %v, want ErrSecretKey", name, err)
	}
	afterEncryption, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if afterEncryption.Model != "gpt-one" || afterEncryption.Revision != first.Revision {
		t.Fatalf("%s encryption failure changed settings: %+v", name, afterEncryption)
	}

	rename := func(from, to string) {
		if _, err := f.db.Exec(f.service.bind(`ALTER TABLE ` + from + ` RENAME TO ` + to)); err != nil {
			t.Fatalf("%s rename %s: %v", name, from, err)
		}
	}
	rename("audit_events", "audit_events_bak")
	_, saveErr := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(first.Revision, "gpt-two", "sk-second"), identity.AuditContext{})
	rename("audit_events_bak", "audit_events")
	if saveErr == nil {
		t.Fatalf("%s save succeeded despite audit failure", name)
	}
	afterAudit, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if afterAudit.Model != "gpt-one" || afterAudit.Revision != first.Revision || !afterAudit.APIKeySet {
		t.Fatalf("%s audit rollback settings = %+v", name, afterAudit)
	}
	var ciphertextAfter string
	if err := f.db.QueryRow(f.service.bind(`SELECT encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = ?`), f.boot.WorkspaceID).Scan(&ciphertextAfter); err != nil {
		t.Fatal(err)
	}
	if ciphertextAfter != ciphertextBefore || auditCount(t, f.db, f.boot.WorkspaceID) != auditsBefore {
		t.Fatalf("%s failed save changed credential or audit state", name)
	}
}

func TestOwnerOnlyAndWorkspaceIsolation(t *testing.T) {
	exercizeOwnerOnly(t, newSQLiteFixture(t, false), "sqlite")
}

func TestOwnerOnlyAndWorkspaceIsolationPostgres(t *testing.T) {
	exercizeOwnerOnly(t, newPostgresFixture(t, false), "postgres")
}

func exercizeOwnerOnly(t *testing.T, f fixture, name string) {
	t.Helper()
	ctx := context.Background()
	admin := insertMemberPrincipal(t, f, "admin@example.com", identity.Admin)
	member := insertMemberPrincipal(t, f, "member@example.com", identity.Member)
	viewer := insertMemberPrincipal(t, f, "viewer@example.com", identity.Viewer)
	outsider := identity.Principal{UserID: identity.UserID(999999), WorkspaceID: f.boot.WorkspaceID}
	for _, actor := range []identity.Principal{admin, member, viewer, outsider} {
		if _, err := f.service.Get(ctx, actor, f.boot.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s non-owner read error = %v, want forbidden", name, err)
		}
		if _, err := f.service.Save(ctx, actor, f.boot.WorkspaceID, validInput(0, "gpt-one", "sk-secret"), identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s non-owner save error = %v, want forbidden", name, err)
		}
		if _, err := f.service.Enable(ctx, actor, f.boot.WorkspaceID, 0, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s non-owner enable error = %v, want forbidden", name, err)
		}
		if _, err := f.service.Disable(ctx, actor, f.boot.WorkspaceID, 0, true, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s non-owner disable error = %v, want forbidden", name, err)
		}
	}
	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(0, "gpt-one", "sk-secret"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Get(ctx, admin, f.boot.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s admin read after configuration error = %v, want forbidden", name, err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var otherWorkspace int64
	if err := f.db.QueryRow(f.service.bind(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`), "Other", now).Scan(&otherWorkspace); err != nil {
		t.Fatalf("insert other workspace: %v", err)
	}
	if _, err := f.db.Exec(f.service.bind(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`), otherWorkspace, f.boot.UserID, identity.Owner, now); err != nil {
		t.Fatalf("insert other membership: %v", err)
	}
	otherOwner := identity.Principal{UserID: f.boot.UserID, WorkspaceID: identity.WorkspaceID(otherWorkspace), Role: identity.Owner}
	if _, err := f.service.Get(ctx, otherOwner, f.boot.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s cross-workspace read error = %v, want forbidden", name, err)
	}
	if _, err := f.service.Save(ctx, otherOwner, f.boot.WorkspaceID, validInput(saved.Revision, "gpt-two", ""), identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s cross-workspace save error = %v, want forbidden", name, err)
	}
	if _, err := f.service.Get(ctx, otherOwner, identity.WorkspaceID(otherWorkspace)); err != nil {
		t.Fatalf("%s other workspace read = %v", name, err)
	}
}

func TestUnavailableStatusWhenCredentialCannotBeRead(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, false)
	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, validInput(0, "gpt-one", "sk-first"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	unreadable := NewService(f.db, config.SQLite, f.service.auth, secretbox.New(nil, 0), false)
	settings, err := unreadable.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Status != StatusUnavailable || !settings.APIKeySet {
		t.Fatalf("unreadable settings = %+v", settings)
	}
	if _, err := unreadable.Enable(ctx, f.owner, f.boot.WorkspaceID, saved.Revision, identity.AuditContext{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("enable with unreadable credential error = %v, want ErrUnavailable", err)
	}
}

func TestValidationRejectsProviderModelBudgetAndKey(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, false)
	auditsBefore := auditCount(t, f.db, f.boot.WorkspaceID)
	bad := []SaveInput{
		{Provider: "other", Model: "m", WorkspaceMonthlyBudgetCents: 1, UserMonthlyBudgetCents: 1},
		{Provider: "openai", Model: "bad model", WorkspaceMonthlyBudgetCents: 1, UserMonthlyBudgetCents: 1},
		{Provider: "openai", Model: "m", WorkspaceMonthlyBudgetCents: -1, UserMonthlyBudgetCents: 1},
		{Provider: "openai", Model: "m", WorkspaceMonthlyBudgetCents: 1, UserMonthlyBudgetCents: 100_000_001},
		{Provider: "openai", Model: "m", WorkspaceMonthlyBudgetCents: 1, UserMonthlyBudgetCents: 1, APIKey: "bad\nkey"},
	}
	for _, input := range bad {
		var invalid *InvalidError
		if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{}); !errors.As(err, &invalid) || len(invalid.Fields) == 0 {
			t.Fatalf("invalid input %+v error = %v, want InvalidError", input, err)
		}
	}
	if audits := auditCount(t, f.db, f.boot.WorkspaceID); audits != auditsBefore {
		t.Fatalf("invalid saves changed audit count from %d to %d", auditsBefore, audits)
	}
}
