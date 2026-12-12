package database

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

// Migration 000020 rebuilds files with integer keys. The full upgrade preserves
// object keys, blocks unproven deletion, and allocates distinct public IDs.
func TestSQLiteFileShortIDMigrationPreservesRowsAndProtectsKeys(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	before := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "template_20200101000020" {
			continue
		}
		data, err := fs.ReadFile(migrationFiles, "migrations/"+entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		before["migrations/"+entry.Name()] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(context.Background(), db, config.SQLite, MigrationSource{FS: before}); err != nil {
		t.Fatal(err)
	}
	const stamp = "2026-11-11T00:00:00Z"
	var workspaceID int64
	if err := db.QueryRow("INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id", "Keys", stamp).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO files (id, workspace_id, object_key, original_name, size, status, created_at, updated_at)
		VALUES ('0123456789abcdef0123456789abcdef', ?, 'ws/object', 'a.txt', 5, 'ready', ?, ?)`, workspaceID, stamp, stamp); err != nil {
		t.Fatal(err)
	}

	if err := Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	var key int64
	var objectKey string
	if err := db.QueryRow("SELECT id, object_key FROM files").Scan(&key, &objectKey); err != nil {
		t.Fatal(err)
	}
	if key == 0 || objectKey != "ws/object" {
		t.Fatalf("rebuilt row = (%d, %q), want an integer key and the original object key", key, objectKey)
	}
	if _, err := db.Exec("DELETE FROM files WHERE id = ?", key); err == nil {
		t.Fatal("unproven retained-file deletion succeeded")
	}
	var retained int64
	if err := db.QueryRow("SELECT size FROM files WHERE id = ?", key).Scan(&retained); err != nil || retained != 5 {
		t.Fatalf("unproven deletion released retained charge: %d, %v", retained, err)
	}
	var next int64
	if err := db.QueryRow(`INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at)
		VALUES (?, 'ws/next', 'b.txt', 5, 'ready', ?, ?) RETURNING id`, workspaceID, stamp, stamp).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if next == key {
		t.Fatalf("existing file key %d was reused", key)
	}
}
