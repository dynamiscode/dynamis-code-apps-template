package database

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestSQLiteOnboardingPriorSchemaUpgrade(t *testing.T) {
	testOnboardingPriorSchemaUpgrade(t, identitySQLiteDB(t), config.SQLite)
}

func TestPostgresOnboardingPriorSchemaUpgrade(t *testing.T) {
	testOnboardingPriorSchemaUpgrade(t, identityPostgresDB(t), config.Postgres)
}

func testOnboardingPriorSchemaUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	prior := migrationSource(fstest.MapFS{})
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "template_20200101000254_" {
			continue
		}
		path := "migrations/" + entry.Name()
		data, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			t.Fatal(err)
		}
		prior[path] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, MigrationSource{FS: prior, Hooks: defaultMigrationHooks}); err != nil {
		t.Fatalf("apply prior migrations: %v", err)
	}
	var workspace, client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Synthetic upgrade workspace', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, Rebind(driver, `INSERT INTO clients (workspace_id, display_name, email, notes, version, created_at, updated_at) VALUES (?, 'Synthetic upgrade client', 'upgrade@example.test', 'preserve these notes', 7, '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z') RETURNING id`), workspace).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatalf("upgrade to onboarding: %v", err)
	}
	var workspaceName, clientName, email, notes string
	var clientWorkspace, version int64
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT w.name, c.workspace_id, c.display_name, c.email, c.notes, c.version FROM clients c JOIN workspaces w ON w.id = c.workspace_id WHERE c.id = ?`), client).Scan(&workspaceName, &clientWorkspace, &clientName, &email, &notes, &version); err != nil {
		t.Fatal(err)
	}
	if workspaceName != "Synthetic upgrade workspace" || clientWorkspace != workspace || clientName != "Synthetic upgrade client" || email != "upgrade@example.test" || notes != "preserve these notes" || version != 7 {
		t.Fatalf("existing data changed: workspace=%q workspaceID=%d client=%q email=%q notes=%q version=%d", workspaceName, clientWorkspace, clientName, email, notes, version)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM client_onboarding_events`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("onboarding history after upgrade: count=%d, err=%v", count, err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatalf("resume upgraded database: %v", err)
	}
}
