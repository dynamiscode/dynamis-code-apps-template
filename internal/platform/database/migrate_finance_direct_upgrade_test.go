package database

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestSQLiteFinanceDirectUpgrade(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "finance-upgrade.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testFinanceDirectUpgrade(t, db, config.SQLite)
}

func TestPostgresFinanceDirectUpgrade(t *testing.T) {
	url := os.Getenv("POSTGRES_FINANCE_UPGRADE_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_FINANCE_UPGRADE_TEST_URL requires a dedicated empty database")
	}
	db, err := Open(context.Background(), config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema()`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("upgrade database is not empty: %d %v", tables, err)
	}
	testFinanceDirectUpgrade(t, db, config.Postgres)
}

func testFinanceDirectUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := migrationSource(fstest.MapFS{})
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	cutoff := ""
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), "_finance_direct_movements.sql") {
			cutoff = entry.Name()
			break
		}
	}
	if cutoff == "" {
		t.Fatal("finance movement migration missing")
	}
	for _, entry := range entries {
		if entry.Name() >= cutoff {
			continue
		}
		path := "migrations/" + entry.Name()
		data, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, MigrationSource{FS: before}); err != nil {
		t.Fatal(err)
	}
	var workspace, account int64
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Finance upgrade','2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO finance_accounts (workspace_id,name,currency,opening_amount_minor,opening_on,opening_reference,created_by,created_at,operation_key) VALUES ($1,'Bank','USD',100,'2020-01-01','Statement',1,'2026','opening') RETURNING id`, workspace).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_account_movements (workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES ($1,$2,100,'2020-01-01','opening','',1,'2026','opening')`, workspace, account); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	var balance, direct, links int
	if err := db.QueryRowContext(ctx, `SELECT SUM(amount_minor) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2`, workspace, account).Scan(&balance); err != nil || balance != 100 {
		t.Fatalf("opening balance: %d %v", balance, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_direct_movements`).Scan(&direct); err != nil || direct != 0 {
		t.Fatalf("direct records: %d %v", direct, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entry_links`).Scan(&links); err != nil || links != 0 {
		t.Fatalf("transaction links: %d %v", links, err)
	}
}
