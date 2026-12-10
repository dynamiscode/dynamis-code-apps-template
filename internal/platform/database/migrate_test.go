package database

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestSQLiteConfigurationAndMigrations(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "app.db")
	db, err := Open(context.Background(), config.Database{
		Driver:       config.SQLite,
		SQLitePath:   path,
		MaxOpenConns: 4,
		MaxIdleConns: 2,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}

	var foreignKeys int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	var journalMode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	migrations, err := loadIdentifiedMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != len(migrations) {
		t.Fatalf("applied migrations = %d, want %d: %v", count, len(migrations), err)
	}
}

func TestSQLiteBackgroundJobsMigrationBackfillsPendingWebhook(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	legacy := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	for _, name := range []string{
		"migrations/template_20200101000001_88b68a73-fa0c-4a31-bbb5-fff5b05284b5_foundation.sql", "migrations/template_20200101000002_05f71cc6-db77-4e11-ba44-be76b202d9a5_identity.sql",
		"migrations/template_20200101000003_2d1747ea-cc9a-4827-9954-6ba087ca2f11_items_http.sql", "migrations/template_20200101000004_d5694132-8ab0-411e-935a-9865de186cba_item_events.sql",
		"migrations/template_20200101000005_e7417ac7-d5d8-4d12-a9e7-5df5cca8bbdc_oidc_flow.sql", "migrations/template_20200101000006_3fd3d661-30cc-4e6c-b212-63fecef09ef2_localization.sql",
		"migrations/template_20200101000007_14eb9899-550b-494a-b78f-8a75ef3bd059_account_notifications.sql", "migrations/template_20200101000008_a2d18f72-2409-4be8-a6a6-f2ce6a255369_webhooks.sql",
		"migrations/template_20200101000009_4e9361e2-19f8-41f8-83ed-557b9b4ffdbc_nullable_item_creator.sql",
	} {
		data, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		legacy[name] = &fstest.MapFile{Data: data}
	}
	ctx := context.Background()
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: legacy}); err != nil {
		t.Fatal(err)
	}
	var workspaceID int64
	if err := db.QueryRow(
		"INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id",
		"Migration", "2026-08-28T00:00:00Z",
	).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	var webhookID int64
	if err := db.QueryRow(`
		INSERT INTO webhooks (workspace_id, name, url, secret_ciphertext, events, created_at)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, "Webhook", "https://example.com/hook", "ciphertext", `["item.created"]`, "2026-08-28T00:00:00Z").Scan(&webhookID); err != nil {
		t.Fatal(err)
	}
	var eventID int64
	if err := db.QueryRow(`
		INSERT INTO webhook_events (workspace_id, event_type, created_at)
		VALUES (?, ?, ?) RETURNING id
	`, workspaceID, "item.created", "2026-08-28T00:00:00Z").Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	var deliveryID int64
	if err := db.QueryRow(`
		INSERT INTO webhook_deliveries (
			webhook_id, event_id, event_type, payload, attempt_count,
			status, next_attempt_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, webhookID, eventID, "item.created", `{}`, 2, "pending", "2026-08-28T00:00:01Z", "2026-08-28T00:00:00Z").Scan(&deliveryID); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	var gotWorkspaceID, jobID int64
	var kind, key, payload, status string
	var attempts int
	wantKey := strconv.FormatInt(deliveryID, 10)
	if err := db.QueryRow(`
		SELECT id, workspace_id, kind, deduplication_key, payload, status, attempt_count
		FROM background_jobs WHERE deduplication_key = ?
	`, wantKey).Scan(&jobID, &gotWorkspaceID, &kind, &key, &payload, &status, &attempts); err != nil {
		t.Fatal(err)
	}
	wantPayload := `{"deliveryId":` + wantKey + `}`
	if jobID < 1 || gotWorkspaceID != workspaceID || kind != "webhook.delivery" || key != wantKey ||
		payload != wantPayload || status != "pending" || attempts != 2 {
		t.Fatalf("backfilled job = %d, %d, %q, %q, %q, %q, %d", jobID, gotWorkspaceID, kind, key, payload, status, attempts)
	}
}
func TestMigrateFromSelectedMigrationSource(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { db.Close() })

	const migrationID = "11111111-1111-4111-8111-111111111111"
	selected := MigrationSource{
		FS: fstest.MapFS{
			"migration_reviews.json": {Data: []byte(`{"reviews":[]}`)},
			streamFile("template", "20260101000000", migrationID, "selected"): {
				Data: []byte("CREATE TABLE selected_feature (id INTEGER PRIMARY KEY, hook TEXT);"),
			},
		},
		Hooks: []MigrationHook{{
			ID: migrationID,
			Apply: func(ctx context.Context, tx *sql.Tx, _ config.DatabaseDriver) error {
				_, err := tx.ExecContext(ctx, "INSERT INTO selected_feature (id, hook) VALUES (1, 'applied')")
				return err
			},
		}},
	}
	if err := MigrateFrom(context.Background(), db, config.SQLite, selected); err != nil {
		t.Fatalf("MigrateFrom() error = %v", err)
	}

	var got string
	if err := db.QueryRow("SELECT hook FROM selected_feature WHERE id = 1").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "applied" {
		t.Fatalf("hook value = %q, want applied", got)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'omitted_feature'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("omitted feature table count = %d, want 0", count)
	}
}

func TestMigrateFromRejectsDuplicateMigrationID(t *testing.T) {
	t.Parallel()

	first := MigrationSource{FS: fstest.MapFS{
		"migration_reviews.json": {Data: []byte(`{"reviews":[]}`)},
		streamFile("template", "20240101000000", identityA, "first"): migrationSQL("SELECT 1"),
	}}
	second := MigrationSource{FS: fstest.MapFS{
		"migration_reviews.json": {Data: []byte(`{"reviews":[]}`)},
		streamFile("company", "20240102000000", identityA, "second"): migrationSQL("SELECT 2"),
	}}
	err := MigrateFrom(context.Background(), nil, config.SQLite, first, second)
	if err == nil {
		t.Fatal("MigrateFrom() accepted duplicate migration ID")
	}
}

func TestLoadMigrationsRejectsDuplicateID(t *testing.T) {
	t.Parallel()

	_, err := loadIdentifiedMigrations(fstest.MapFS{
		streamFile("template", "20240101000000", identityA, "first"): migrationSQL("SELECT 1"),
		streamFile("company", "20240102000000", identityA, "second"): migrationSQL("SELECT 2"),
	})
	if err == nil {
		t.Fatal("loadIdentifiedMigrations() accepted duplicate ID")
	}
}

func TestSQLiteMigrationFailureRollsBack(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { db.Close() })

	err = migrateFS(context.Background(), db, config.SQLite, MigrationSource{FS: fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)},
		"migrations/template_20260101000000_11111111-1111-4111-8111-111111111111_interrupted.sql": {Data: []byte(
			"CREATE TABLE interrupted (id TEXT); INSERT INTO missing_table VALUES (1);",
		)},
	}})
	if err == nil {
		t.Fatal("migrateFS() error = nil, want failure")
	}
	var count int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'interrupted'",
	).Scan(&count); err != nil {
		t.Fatalf("query interrupted table: %v", err)
	}
	if count != 0 {
		t.Fatalf("interrupted table count = %d, want 0", count)
	}
}

func TestOpenRejectsPostgresURLWithoutLeakingSecret(t *testing.T) {
	t.Parallel()

	secret := "super-secret"
	_, err := Open(context.Background(), config.Database{
		Driver:       config.Postgres,
		URL:          "postgres://user:" + secret + "@%",
		MaxOpenConns: 1,
		MaxIdleConns: 1,
	})
	if err == nil {
		t.Fatal("Open() error = nil, want validation error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("Open() error leaked DATABASE_URL secret: %v", err)
	}
}
