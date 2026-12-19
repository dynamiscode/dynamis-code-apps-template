package testdb

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

var sqliteSnapshot = sync.OnceValues(func() ([]byte, error) {
	// The snapshot outlives its first caller, so do not use that test's context.
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:"})
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "sqlite-template-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "template.db")
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

// SQLite opens a private, file-backed copy of the schema migrated once per test binary.
func SQLite(t *testing.T) *sql.DB {
	t.Helper()
	snapshot, err := sqliteSnapshot()
	if err != nil {
		t.Fatalf("build SQLite snapshot: %v", err)
	}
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
