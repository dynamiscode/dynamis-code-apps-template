package database

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestCreatorBackfillUsesOnlyUnambiguousCreationAudit(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "upgrade.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testCreatorBackfillUpgrade(t, db, config.SQLite)
}

func testCreatorBackfillUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "000076" {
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
	var creator, currentOwner int64
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('creator@example.com', '2026') RETURNING id`).Scan(&creator); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('owner@example.com', '2026') RETURNING id`).Scan(&currentOwner); err != nil {
		t.Fatal(err)
	}
	var known, ambiguous, missing int64
	for _, id := range []*int64{&known, &ambiguous, &missing} {
		if err := db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES ('private', 'en', '2026') RETURNING id`).Scan(id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(Rebind(driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', '2026')`), *id, currentOwner); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{known, ambiguous, ambiguous} {
		if _, err := db.Exec(Rebind(driver, `INSERT INTO audit_events (event_type, actor_user_id, auth_method, workspace_id, target_type, target_key, action, outcome, metadata, created_at) VALUES ('workspace.created', ?, 'session', ?, 'workspace', ?, 'workspace.create', 'success', '{}', '2026')`), creator, id, id); err != nil {
			t.Fatal(err)
		}
	}
	after := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	for _, entry := range entries {
		if entry.Name() >= "000090" || entry.Name() >= "000078" && entry.Name() < "000079" {
			continue
		}
		path := "migrations/" + entry.Name()
		data, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			t.Fatal(err)
		}
		after[path] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, after); err != nil {
		t.Fatal(err)
	}
	var got int64
	if err := db.QueryRow(Rebind(driver, `SELECT creator_user_id FROM workspace_creator_attributions WHERE workspace_id = ?`), known).Scan(&got); err != nil || got != creator {
		t.Fatalf("verified creator=%d: %v", got, err)
	}
	var count int
	if err := db.QueryRow(Rebind(driver, `SELECT COUNT(*) FROM workspace_creator_attributions WHERE workspace_id IN (?, ?)`), ambiguous, missing).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unverified attribution count=%d: %v", count, err)
	}
	gap := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}, "migrations/000078_late.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE creator_upgrade_gap_test (id INTEGER);`)}}
	for _, entry := range entries {
		if entry.Name() >= "000078" && entry.Name() < "000079" {
			path := "migrations/" + entry.Name()
			data, err := fs.ReadFile(migrationFiles, path)
			if err != nil {
				t.Fatal(err)
			}
			gap = fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}, path: &fstest.MapFile{Data: data}}
		}
	}
	if err := migrateFS(ctx, db, driver, gap); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version IN (78, 79)`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("out-of-order versions=%d: %v", count, err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationVersionGapIsAppliedLater(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "gap.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	later := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}, "migrations/000079_later.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE later_version (id INTEGER);`)}}
	if err := migrateFS(ctx, db, config.SQLite, later); err != nil {
		t.Fatal(err)
	}
	later["migrations/000078_earlier.sql"] = &fstest.MapFile{Data: []byte(`CREATE TABLE earlier_version (id INTEGER);`)}
	if err := migrateFS(ctx, db, config.SQLite, later); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version IN (78, 79)`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("applied versions=%d: %v", count, err)
	}
}
