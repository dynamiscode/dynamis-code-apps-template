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
	before := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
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
		gap := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}, "migrations/000093_preset_gap_test.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE file_upgrade_preset_gap (id INTEGER);`)}}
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

func TestShippedFileUpgradePreservesData(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "shipped.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testShippedFileUpgrade(t, db, config.SQLite)
}

func TestPostgresShippedFileUpgradePreservesData(t *testing.T) {
	url := os.Getenv("POSTGRES_PREFEATURE_UPGRADE_URL")
	if url == "" {
		t.Skip("POSTGRES_PREFEATURE_UPGRADE_URL requires an empty dedicated database")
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
	testShippedFileUpgrade(t, db, config.Postgres)
}

func testShippedFileUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "000075" {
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
	var user, workspace int64
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('shipped@example.com', '2026') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Shipped', '2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(Rebind(driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', '2026')`), workspace, user); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(Rebind(driver, `INSERT INTO api_tokens (user_id, workspace_id, name, secret_hash, scopes, created_at) VALUES (?, ?, 'existing', 'existing-token-hash', '[]', '2026')`), user, workspace); err != nil {
		t.Fatal(err)
	}
	objectDir := t.TempDir()
	object := filepath.Join(objectDir, "object")
	if err := os.WriteFile(object, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ key, status string }{{"object", "ready"}, {"pending", "pending"}, {"failed", "failed"}} {
		_, err := db.Exec(Rebind(driver, `INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, detected_mime, size, sha256, status, created_at, updated_at) VALUES (?, ?, ?, 'old.txt', 'text/plain', 5, 'digest', ?, '2026', '2026')`), workspace, user, entry.key, entry.status)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateFS(ctx, db, driver, fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)},
		"migrations/11111111-1111-4111-8111-111111111111_interrupted.sql": {Data: []byte("-- migration: 11111111-1111-4111-8111-111111111111\n-- parent: legacy\nUPDATE workspace_members SET role = 'viewer'; INSERT INTO missing_table VALUES (1);")},
	}); err == nil {
		t.Fatal("interrupted upgrade unexpectedly succeeded")
	}
	var preserved int
	if err := db.QueryRow(Rebind(driver, `SELECT COUNT(*) FROM workspace_members m JOIN api_tokens t ON t.user_id = m.user_id AND t.workspace_id = m.workspace_id WHERE m.workspace_id = ? AND m.user_id = ? AND m.role = 'owner' AND t.secret_hash = 'existing-token-hash'`), workspace, user).Scan(&preserved); err != nil || preserved != 1 {
		t.Fatalf("interrupted upgrade changed membership or token: %d, %v", preserved, err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ key, status string }{{"object", "ready"}, {"pending", "pending"}, {"failed", "failed"}} {
		var count int
		err := db.QueryRow(Rebind(driver, `SELECT COUNT(*) FROM files f JOIN file_version_lineage l ON l.file_id = f.id WHERE f.workspace_id = ? AND f.owner_user_id = ? AND f.object_key = ? AND f.original_name = 'old.txt' AND f.detected_mime = 'text/plain' AND f.size = 5 AND f.sha256 = 'digest' AND f.status = ? AND f.created_at = '2026' AND f.updated_at = '2026' AND f.accounting_uncertain = 1 AND f.object_write_started = 1 AND f.staging_removed = 0 AND l.root_id = f.id AND l.version_number = 1`), workspace, user, entry.key, entry.status).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("shipped %s file preserved = %d: %v", entry.status, count, err)
		}
	}
	var members int
	if err := db.QueryRow(Rebind(driver, `SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ? AND role = 'owner'`), workspace, user).Scan(&members); err != nil || members != 1 {
		t.Fatalf("shipped membership preserved = %d: %v", members, err)
	}
	var tokens, relationships, limits int
	err = db.QueryRow(Rebind(driver, `SELECT (SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND workspace_id = ? AND secret_hash = 'existing-token-hash' AND revoked_at IS NULL), (SELECT COUNT(*) FROM managed_workspace_relationships WHERE workspace_id = ?), (SELECT COUNT(*) FROM managed_workspace_limits WHERE workspace_id = ?)`), user, workspace, workspace, workspace).Scan(&tokens, &relationships, &limits)
	if err != nil || tokens != 1 || relationships != 0 || limits != 0 {
		t.Fatalf("shipped token and unmanaged workspace: tokens=%d relationships=%d limits=%d: %v", tokens, relationships, limits, err)
	}
	content, err := os.ReadFile(object)
	if err != nil || string(content) != "hello" {
		t.Fatalf("shipped object contents = %q: %v", content, err)
	}
}
