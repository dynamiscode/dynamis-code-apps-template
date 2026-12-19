package testdb

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// SQLiteTemplate migrates once and opens a private, file-backed copy for each subtest.
func SQLiteTemplate(t *testing.T) func(*testing.T) *sql.DB {
	t.Helper()
	ctx := t.Context()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "template.db")
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		t.Fatal(err)
	}
	snapshot, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return func(t *testing.T) *sql.DB {
		t.Helper()
		path := filepath.Join(t.TempDir(), "test.db")
		if err := os.WriteFile(path, snapshot, 0o600); err != nil {
			t.Fatal(err)
		}
		db, err := database.Open(t.Context(), config.Database{Driver: config.SQLite, SQLitePath: path})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
}
