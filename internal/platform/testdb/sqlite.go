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

type preparedSQLiteSnapshot struct {
	once sync.Once
	data []byte
	err  error
}

var preparedSQLiteSnapshots sync.Map

// SQLitePrepared opens a private copy of a migrated SQLite snapshot prepared
// once per key in this test binary. Use it for fixtures that share expensive
// seed data. Do not retain the prepared database itself across tests.
func SQLitePrepared(t *testing.T, key string, prepare func(context.Context, *sql.DB) error) *sql.DB {
	t.Helper()
	snapshot, err := preparedSQLiteSnapshotBytes(key, prepare)
	if err != nil {
		t.Fatalf("build prepared SQLite snapshot: %v", err)
	}
	return openSQLiteCopy(t, snapshot)
}

func preparedSQLiteSnapshotBytes(key string, prepare func(context.Context, *sql.DB) error) ([]byte, error) {
	base, err := sqliteSnapshot()
	if err != nil {
		return nil, err
	}
	stored, _ := preparedSQLiteSnapshots.LoadOrStore(key, &preparedSQLiteSnapshot{})
	entry := stored.(*preparedSQLiteSnapshot)
	entry.once.Do(func() {
		ctx := context.Background()
		dir, err := os.MkdirTemp("", "sqlite-prepared-")
		if err != nil {
			entry.err = err
			return
		}
		defer os.RemoveAll(dir)
		basePath := filepath.Join(dir, "base.db")
		if err := os.WriteFile(basePath, base, 0o600); err != nil {
			entry.err = err
			return
		}
		db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: basePath})
		if err != nil {
			entry.err = err
			return
		}
		if err := prepare(ctx, db); err != nil {
			db.Close()
			entry.err = err
			return
		}
		preparedPath := filepath.Join(dir, "prepared.db")
		_, err = db.ExecContext(ctx, "VACUUM INTO ?", preparedPath)
		closeErr := db.Close()
		if err != nil {
			entry.err = err
			return
		}
		if closeErr != nil {
			entry.err = closeErr
			return
		}
		entry.data, entry.err = os.ReadFile(preparedPath)
	})
	return entry.data, entry.err
}

// SQLite opens a private, file-backed copy of the schema migrated once per test binary.
func SQLite(t *testing.T) *sql.DB {
	t.Helper()
	snapshot, err := sqliteSnapshot()
	if err != nil {
		t.Fatalf("build SQLite snapshot: %v", err)
	}
	return openSQLiteCopy(t, snapshot)
}

func openSQLiteCopy(t *testing.T, snapshot []byte) *sql.DB {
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
