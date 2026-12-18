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

func TestSupplierUpgradeSQLite(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "supplier.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testSupplierUpgrade(t, db, config.SQLite)
}
func TestSupplierUpgradePostgres(t *testing.T) {
	url := os.Getenv("POSTGRES_SUPPLIER_UPGRADE_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_SUPPLIER_UPGRADE_TEST_URL requires a dedicated empty database")
	}
	db, err := Open(context.Background(), config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema()`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("database must be empty: %d %v", tables, err)
	}
	testSupplierUpgrade(t, db, config.Postgres)
}
func testSupplierUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := migrationSource(fstest.MapFS{})
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "template_20200101000256" {
			continue
		}
		path := "migrations/" + entry.Name()
		data, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, MigrationSource{FS: before, Hooks: defaultMigrationHooks}); err != nil {
		t.Fatal(err)
	}
	var workspace, client int64
	if err := db.QueryRow(`INSERT INTO workspaces (name,created_at) VALUES ('Existing','2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO clients (workspace_id,display_name,version,created_at,updated_at) VALUES ($1,'Existing client',1,'2026','2026') RETURNING id`, workspace).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	var supplier int64
	if err := db.QueryRow(`INSERT INTO suppliers (workspace_id,name) VALUES ($1,'New supplier') RETURNING id`, workspace).Scan(&supplier); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO supplier_client_links (workspace_id,supplier_id,client_id) VALUES ($1,$2,$3)`, workspace, supplier, client); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.QueryRow(`SELECT c.display_name FROM clients c JOIN supplier_client_links l ON l.client_id=c.id WHERE l.supplier_id=$1`, supplier).Scan(&name); err != nil || name != "Existing client" {
		t.Fatalf("retained client: %q %v", name, err)
	}
}
