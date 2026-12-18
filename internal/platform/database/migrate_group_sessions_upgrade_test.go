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

func TestSQLiteGroupSessionsUpgrade(t *testing.T) {
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "group-upgrade.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testGroupSessionsUpgrade(t, db, config.SQLite)
}

func TestPostgresGroupSessionsUpgrade(t *testing.T) {
	url := os.Getenv("POSTGRES_GROUP_UPGRADE_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_GROUP_UPGRADE_TEST_URL requires a dedicated empty database")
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
	testGroupSessionsUpgrade(t, db, config.Postgres)
}

func testGroupSessionsUpgrade(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	before := migrationSource(fstest.MapFS{})
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), "_group_sessions.sql") {
			found = true
		}
		name := entry.Name()
		if len(name) >= len("template_")+14 && name[len("template_"):len("template_")+14] >= "20200101000302" {
			continue
		}
		path := "migrations/" + name
		data, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = &fstest.MapFile{Data: data}
	}
	if !found {
		t.Fatal("group session migration missing")
	}
	if err := migrateFS(ctx, db, driver, MigrationSource{FS: before}); err != nil {
		t.Fatal(err)
	}
	var workspace, resource, entry, booking int64
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Group upgrade','2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO scheduling_resources (workspace_id,name) VALUES ($1,'Room') RETURNING id`, workspace).Scan(&resource); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO catalog_entries (workspace_id,name,duration_minutes) VALUES ($1,'Service',30) RETURNING id`, workspace).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO scheduling_bookings (workspace_id,resource_id,entry_id,starts_at,ends_at,status) VALUES ($1,$2,$3,'2027-01-01T10:00:00Z','2027-01-01T10:30:00Z','booked') RETURNING id`, workspace, resource, entry).Scan(&booking); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_booking_moves (workspace_id,booking_id,actor_id,old_start,old_end,new_start,new_end,moved_at) VALUES ($1,$2,1,'old','old','new','new','2026')`, workspace, booking); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	var status string
	var moves, groups int
	if err := db.QueryRowContext(ctx, `SELECT status FROM scheduling_bookings WHERE id=$1`, booking).Scan(&status); err != nil || status != "booked" {
		t.Fatalf("booking: %q %v", status, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_booking_moves WHERE booking_id=$1`, booking).Scan(&moves); err != nil || moves != 1 {
		t.Fatalf("booking history: %d %v", moves, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_sessions`).Scan(&groups); err != nil || groups != 0 {
		t.Fatalf("group sessions: %d %v", groups, err)
	}
}
