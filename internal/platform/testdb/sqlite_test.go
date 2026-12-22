package testdb_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func TestSQLitePreparedRunsOnceAndPreservesIsolation(t *testing.T) {
	prepare := func(ctx context.Context, db *sql.DB) error {
		t.Helper()
		_, err := db.ExecContext(ctx, `INSERT INTO workspaces (id, name, created_at) VALUES (1, 'Seed', '2026-01-01T00:00:00Z')`)
		return err
	}
	first := testdb.SQLitePrepared(t, "prepared-fixture-test", prepare)
	second := testdb.SQLitePrepared(t, "prepared-fixture-test", prepare)
	if _, err := first.ExecContext(t.Context(), `UPDATE workspaces SET name = 'First' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var firstName, secondName string
	if err := first.QueryRowContext(t.Context(), `SELECT name FROM workspaces WHERE id = 1`).Scan(&firstName); err != nil || firstName != "First" {
		t.Fatalf("first clone name = %q, %v; want First", firstName, err)
	}
	if err := second.QueryRowContext(t.Context(), `SELECT name FROM workspaces WHERE id = 1`).Scan(&secondName); err != nil || secondName != "Seed" {
		t.Fatalf("second clone name = %q, %v; want Seed", secondName, err)
	}
}

func TestSQLiteCloneIsolationAndCleanup(t *testing.T) {
	var clones [2]struct {
		db   *sql.DB
		path string
	}
	if !t.Run("parallel", func(t *testing.T) {
		for i, name := range []string{"first", "second"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				ctx := t.Context()
				db := testdb.SQLite(t)
				clones[i].db = db
				if err := db.QueryRowContext(ctx, `SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&clones[i].path); err != nil || clones[i].path == "" {
					t.Fatalf("expected file-backed SQLite: path = %q, error = %v", clones[i].path, err)
				}
				if _, err := db.ExecContext(ctx, `INSERT INTO workspaces (id, name, created_at) VALUES (1, ?, '2026-01-01T00:00:00Z')`, name); err != nil {
					t.Fatalf("insert workspace into private clone: %v", err)
				}
				var got string
				if err := db.QueryRowContext(ctx, `SELECT name FROM workspaces WHERE id = 1`).Scan(&got); err != nil || got != name {
					t.Fatalf("workspace name = %q, error = %v; want %q", got, err, name)
				}
				_, err := db.ExecContext(ctx, `INSERT INTO instance_admins (user_id, created_at) VALUES (-1, '2026-01-01T00:00:00Z')`)
				var sqliteErr *sqlite.Error
				if !errors.As(err, &sqliteErr) || sqliteErr.Code() != sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
					t.Fatalf("assign missing user as instance admin: got %v, want foreign-key violation", err)
				}
				if stats := db.Stats(); stats.MaxOpenConnections != 1 || stats.Idle != 1 {
					t.Fatalf("SQLite pool limit = %d, idle = %d; want 1 each", stats.MaxOpenConnections, stats.Idle)
				}
			})
		}
	}) {
		return
	}
	for _, clone := range clones {
		if err := clone.db.PingContext(t.Context()); err == nil {
			t.Error("SQLite clone remains open after subtest cleanup")
		}
		if _, err := os.Stat(filepath.Dir(clone.path)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("SQLite clone directory still accessible after subtest cleanup: %v", err)
		}
	}
}
