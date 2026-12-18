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

func TestSQLiteReceivablesUpgrade(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "receivables.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testReceivablesUpgrade(t, db, config.SQLite)
}
func TestPostgresReceivablesUpgrade(t *testing.T) {
	url := os.Getenv("POSTGRES_RECEIVABLES_UPGRADE_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_RECEIVABLES_UPGRADE_TEST_URL requires a dedicated empty database")
	}
	db, err := Open(context.Background(), config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=current_schema()`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("database must be empty: %d %v", tables, err)
	}
	testReceivablesUpgrade(t, db, config.Postgres)
}
func testReceivablesUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name >= "migrations/template_20200101000259" {
			continue
		}
		data, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, MigrationSource{FS: before}); err != nil {
		t.Fatal(err)
	}
	var workspace, client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces(name,created_at) VALUES('Legacy','2024-01-01') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,display_name,version,created_at,updated_at) VALUES($1,'Legacy client',1,'2024-01-01','2024-01-01') RETURNING id`, workspace).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.QueryRowContext(ctx, `SELECT display_name FROM clients WHERE workspace_id=$1 AND id=$2`, workspace, client).Scan(&name); err != nil || name != "Legacy client" {
		t.Fatalf("legacy client: %q %v", name, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_receivables(workspace_id,client_id,amount_minor,currency,issue_on,created_by,created_at) VALUES($1,$2,123,'USD','2024-01-01',1,'2024-01-01')`, workspace, client); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM clients WHERE workspace_id=$1 AND id=$2`, workspace, client); err == nil {
		t.Fatal("deleted client with financial history")
	}
}
