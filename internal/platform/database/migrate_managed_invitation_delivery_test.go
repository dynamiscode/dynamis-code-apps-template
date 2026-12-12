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

func TestSQLiteManagedInvitationDeliveryUpgrade(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "delivery-upgrade.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testManagedInvitationDeliveryUpgrade(t, db, config.SQLite)
}

func TestPostgresManagedInvitationDeliveryUpgrade(t *testing.T) {
	url := os.Getenv("POSTGRES_MANAGED_INVITATION_DELIVERY_UPGRADE_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_MANAGED_INVITATION_DELIVERY_UPGRADE_TEST_URL requires a dedicated empty database")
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
	testManagedInvitationDeliveryUpgrade(t, db, config.Postgres)
}

func testManagedInvitationDeliveryUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := migrationSource(fstest.MapFS{})
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "template_20200101000144" {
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
	var user, workspace int64
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('owner@example.com', '2026') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES ('manager', 'en', '2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		email    string
		failedAt any
	}{
		{"failed@example.com", "2026-01-01T00:00:00Z"},
		{"unknown@example.com", nil},
	} {
		if _, err := db.Exec(Rebind(driver, `INSERT INTO managed_workspace_invitations (managing_workspace_id, invited_by_user_id, email, created_at, expires_at, delivery_failed_at) VALUES (?, ?, ?, '2026', '2027', ?)`), workspace, user, row.email, row.failedAt); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		email    string
		failedAt sql.NullString
		status   sql.NullString
	}{
		{"failed@example.com", sql.NullString{String: "2026-01-01T00:00:00Z", Valid: true}, sql.NullString{}},
		{"unknown@example.com", sql.NullString{}, sql.NullString{}},
	} {
		var failedAt, status sql.NullString
		if err := db.QueryRow(Rebind(driver, `SELECT delivery_failed_at, delivery_status FROM managed_workspace_invitations WHERE email = ?`), row.email).Scan(&failedAt, &status); err != nil {
			t.Fatal(err)
		}
		if failedAt != row.failedAt || status != row.status {
			t.Fatalf("%s: failure timestamp=%v status=%v, want %v and %v", row.email, failedAt, status, row.failedAt, row.status)
		}
	}
}
