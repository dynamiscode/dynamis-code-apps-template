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

func TestSQLiteRevisionMigrationUpgrade(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "revision-upgrade.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testRevisionMigrationUpgrade(t, db, config.SQLite)
}

func TestPostgresRevisionMigrationUpgrade(t *testing.T) {
	url := os.Getenv("POSTGRES_REVISION_UPGRADE_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_REVISION_UPGRADE_TEST_URL requires a dedicated empty database")
	}
	db, err := Open(context.Background(), config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema()`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("upgrade database is not empty: tables=%d, %v", tables, err)
	}
	testRevisionMigrationUpgrade(t, db, config.Postgres)
}

func TestSQLiteFreshRevisionTriggers(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "revision-fresh.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		INSERT INTO workspaces (id, name, created_at) VALUES (1, 'Child', '2026'), (2, 'Manager', '2026');
		INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (1, 2, '2026');
		INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES (1, 'EUR', 2, FALSE);
		INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (1, 7);
		INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (1, 'catalog');`)
	if err != nil {
		t.Fatal(err)
	}
	queries := []string{
		`SELECT currency_revision FROM workspaces WHERE id = 1`,
		`SELECT revision FROM managed_limits_revision WHERE workspace_id = 1`,
		`SELECT revision FROM managed_feature_revisions WHERE workspace_id = 1 AND feature = 'catalog'`,
	}
	if _, err := fs.Stat(migrationFiles, "migrations/template_20200101000143_95cef402-7461-4eaf-a7b1-eafc7fa19c95_catalog_price_revisions.sql"); err == nil {
		if _, err := db.Exec(`INSERT INTO catalog_entries (id, workspace_id, name, duration_minutes) VALUES (1, 1, 'Consultation', 45);
			INSERT INTO catalog_prices (id, entry_id, mode, amount, currency, variant, eligibility) VALUES (1, 1, 'fixed', '12.50', 'EUR', 'standard', 'all');`); err != nil {
			t.Fatal(err)
		}
		queries = append(queries, `SELECT revision FROM catalog_price_revision_seeds WHERE price_id = 1`)
	}
	for _, query := range queries {
		var revision int
		if err := db.QueryRow(query).Scan(&revision); err != nil || revision != 1 {
			t.Fatalf("%s: revision=%d, want 1: %v", query, revision, err)
		}
	}
}

func testRevisionMigrationUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := migrationSource(fstest.MapFS{})
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "template_20200101000140" {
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
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(Rebind(driver, query), args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	insertID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := db.QueryRow(Rebind(driver, query), args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return id
	}
	assertValue := func(query string, want int64, args ...any) {
		t.Helper()
		var got int64
		if err := db.QueryRow(Rebind(driver, query), args...).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: got %d, want %d: %v", query, got, want, err)
		}
	}
	workspace := insertID(`INSERT INTO workspaces (name, created_at) VALUES ('Child', '2026') RETURNING id`)
	manager := insertID(`INSERT INTO workspaces (name, created_at) VALUES ('Manager', '2026') RETURNING id`)
	exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, '2026')`, workspace, manager)
	exec(`INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES (?, 'USD', 2, TRUE)`, workspace)
	var entry, price int64
	_, catalogErr := fs.Stat(migrationFiles, "migrations/template_20200101000143_95cef402-7461-4eaf-a7b1-eafc7fa19c95_catalog_price_revisions.sql")
	if catalogErr == nil {
		entry = insertID(`INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Consultation', 45) RETURNING id`, workspace)
		price = insertID(`INSERT INTO catalog_prices (entry_id, mode, amount, currency, variant, eligibility) VALUES (?, 'fixed', '12.50', 'USD', 'standard', 'all') RETURNING id`, entry)
	}
	exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7)`, workspace)
	exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'catalog')`, workspace)

	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	assertValue(`SELECT COUNT(*) FROM workspace_currencies WHERE workspace_id = ? AND code = 'USD' AND decimals = 2 AND is_default = TRUE`, 1, workspace)
	if catalogErr == nil {
		assertValue(`SELECT COUNT(*) FROM catalog_prices WHERE id = ? AND entry_id = ? AND mode = 'fixed' AND amount = '12.50' AND currency = 'USD' AND variant = 'standard' AND eligibility = 'all'`, 1, price, entry)
	}
	assertValue(`SELECT COUNT(*) FROM managed_workspace_limits WHERE workspace_id = ? AND membership_limit = 7`, 1, workspace)
	assertValue(`SELECT COUNT(*) FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = 'catalog'`, 1, workspace)
	currencyRevision := `SELECT currency_revision FROM workspaces WHERE id = ?`
	limitRevision := `SELECT COALESCE((SELECT revision FROM managed_limits_revision WHERE workspace_id = ?), 0)`
	featureRevision := `SELECT COALESCE((SELECT revision FROM managed_feature_revisions WHERE workspace_id = ? AND feature = ?), 0)`
	priceRevision := `SELECT revision FROM catalog_price_revision_seeds WHERE price_id = ?`
	assertValue(currencyRevision, 0, workspace)
	assertValue(limitRevision, 0, workspace)
	assertValue(featureRevision, 0, workspace, "catalog")
	if catalogErr == nil {
		assertValue(priceRevision, 1, price)
	}

	exec(`UPDATE workspace_currencies SET decimals = 3 WHERE workspace_id = ? AND code = 'USD'`, workspace)
	assertValue(currencyRevision, 1, workspace)
	exec(`UPDATE workspace_currencies SET decimals = 2 WHERE workspace_id = ? AND code = 'USD'`, workspace)
	assertValue(currencyRevision, 2, workspace)
	exec(`DELETE FROM workspace_currencies WHERE workspace_id = ? AND code = 'USD'`, workspace)
	assertValue(currencyRevision, 3, workspace)
	exec(`INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES (?, 'USD', 2, TRUE)`, workspace)
	assertValue(currencyRevision, 4, workspace)

	exec(`UPDATE managed_workspace_limits SET membership_limit = 8 WHERE workspace_id = ?`, workspace)
	assertValue(limitRevision, 1, workspace)
	exec(`UPDATE managed_workspace_limits SET membership_limit = 7 WHERE workspace_id = ?`, workspace)
	assertValue(limitRevision, 2, workspace)
	exec(`DELETE FROM managed_workspace_limits WHERE workspace_id = ?`, workspace)
	assertValue(limitRevision, 3, workspace)
	exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7)`, workspace)
	assertValue(limitRevision, 4, workspace)

	exec(`UPDATE managed_feature_restrictions SET feature = 'files' WHERE workspace_id = ? AND feature = 'catalog'`, workspace)
	assertValue(featureRevision, 1, workspace, "catalog")
	assertValue(featureRevision, 1, workspace, "files")
	exec(`UPDATE managed_feature_restrictions SET feature = 'catalog' WHERE workspace_id = ? AND feature = 'files'`, workspace)
	assertValue(featureRevision, 2, workspace, "catalog")
	assertValue(featureRevision, 2, workspace, "files")
	exec(`DELETE FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = 'catalog'`, workspace)
	assertValue(featureRevision, 3, workspace, "catalog")
	exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'catalog')`, workspace)
	assertValue(featureRevision, 4, workspace, "catalog")

	if catalogErr == nil {
		exec(`UPDATE catalog_prices SET amount = '13.00' WHERE id = ?`, price)
		assertValue(priceRevision, 2, price)
		exec(`UPDATE catalog_prices SET amount = '12.50' WHERE id = ?`, price)
		assertValue(priceRevision, 3, price)
		exec(`DELETE FROM catalog_prices WHERE id = ?`, price)
		assertValue(priceRevision, 3, price)
		insertPrice := `INSERT INTO catalog_prices (id, entry_id, mode, amount, currency, variant, eligibility) VALUES (?, ?, 'fixed', '12.50', 'USD', 'standard', 'all')`
		if driver == config.Postgres {
			insertPrice = `INSERT INTO catalog_prices (id, entry_id, mode, amount, currency, variant, eligibility) OVERRIDING SYSTEM VALUE VALUES (?, ?, 'fixed', '12.50', 'USD', 'standard', 'all')`
		}
		exec(insertPrice, price, entry)
		assertValue(priceRevision, 4, price)
	}
}
