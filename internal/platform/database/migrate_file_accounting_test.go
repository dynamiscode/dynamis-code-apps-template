package database

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestFileAccountingMigrationPreservesReservations(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "upgrade.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testFileAccountingUpgrade(t, db, config.SQLite)
}

func TestPostgresFileAccountingMigrationPreservesReservations(t *testing.T) {
	url := os.Getenv("POSTGRES_FILE_ACCOUNTING_UPGRADE_URL")
	if url == "" {
		t.Skip("POSTGRES_FILE_ACCOUNTING_UPGRADE_URL requires an empty dedicated database")
	}
	db, err := Open(context.Background(), config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 2, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema()`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("upgrade database is not empty: tables=%d, %v", tables, err)
	}
	testFileAccountingUpgrade(t, db, config.Postgres)
}

func testFileAccountingUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := fstest.MapFS{}
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "000094" {
			continue
		}
		path := "migrations/" + entry.Name()
		data, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, before); err != nil {
		t.Fatal(err)
	}
	var workspace, file int64
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Upgrade', '2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(Rebind(driver, `INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at, tracked_staging, operation_key_hash, operation_request_hash, outcome) VALUES (?, 'opaque', 'old.txt', 7, 'failed', '2026', '2026', 1, 'key-hash', 'request-hash', 'limit') RETURNING id`), workspace).Scan(&file); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ key, status string }{{"ready-object", "ready"}, {"legacy-staging", "pending"}} {
		if _, err := db.Exec(Rebind(driver, `INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, ?, 'old.txt', 5, ?, '2026', '2026')`), workspace, entry.key, entry.status); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	var presetVersion int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 93`).Scan(&presetVersion); err != nil {
		t.Fatal(err)
	}
	if presetVersion == 0 {
		gap := fstest.MapFS{"migrations/000093_preset_gap_test.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE file_upgrade_preset_gap (id INTEGER);`)}}
		if err := migrateFS(ctx, db, driver, gap); err != nil {
			t.Fatalf("apply earlier preset-version gap after 94: %v", err)
		}
	}
	var flagged int
	if err := db.QueryRow(`SELECT COUNT(*) FROM files WHERE object_key IN ('ready-object', 'legacy-staging') AND size = 5 AND accounting_uncertain = 1`).Scan(&flagged); err != nil || flagged != 2 {
		t.Fatalf("legacy objects flagged = %d, %v", flagged, err)
	}
	var size int64
	var key, request, outcome string
	var terminal sql.NullString
	var uncertain int
	if err := db.QueryRow(Rebind(driver, `SELECT size, operation_key_hash, operation_request_hash, outcome, terminal_error, accounting_uncertain FROM files WHERE id = ?`), file).Scan(&size, &key, &request, &outcome, &terminal, &uncertain); err != nil {
		t.Fatal(err)
	}
	if size != 7 || key != "key-hash" || request != "request-hash" || outcome != "limit" || terminal.Valid || uncertain != 0 {
		t.Fatalf("migrated file = %d %q %q %q %+v %d", size, key, request, outcome, terminal, uncertain)
	}
	for _, value := range []string{"invalid", "object_limit"} {
		if _, err := db.Exec(Rebind(driver, `UPDATE files SET outcome = 'failed', terminal_error = ? WHERE id = ?`), value, file); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(Rebind(driver, `UPDATE files SET terminal_error = 'unknown' WHERE id = ?`), file); err == nil {
		t.Fatal("invalid terminal outcome was accepted")
	}
}
