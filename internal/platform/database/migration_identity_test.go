package database

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

const (
	identityA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	identityB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	identityC = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func identityFile(id, parent, sql string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(fmt.Sprintf("-- migration: %s\n-- parent: %s\n%s", id, parent, sql))}
}

func TestIdentifiedMigrationPreflight(t *testing.T) {
	ctx := context.Background()
	newDB := func(t *testing.T) *sql.DB {
		t.Helper()
		db, err := Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"), MaxOpenConns: 1, MaxIdleConns: 1})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	a := "migrations/" + identityA + "_a.sql"
	b := "migrations/" + identityB + "_b.sql"
	c := "migrations/" + identityC + "_c.sql"
	t.Run("ancestry not filename orders execution", func(t *testing.T) {
		db := newDB(t)
		files := fstest.MapFS{
			b: identityFile(identityB, "legacy", "CREATE TABLE result (value TEXT);"),
			a: identityFile(identityA, identityB, "INSERT INTO result VALUES ('done');"),
		}
		for range []int{0, 1} {
			if err := migrateFS(ctx, db, config.SQLite, files); err != nil {
				t.Fatal(err)
			}
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM result WHERE value = 'done'").Scan(&count); err != nil || count != 1 {
			t.Fatalf("result count %d: %v", count, err)
		}
	})
	t.Run("legacy and identified migrations run together", func(t *testing.T) {
		db := newDB(t)
		files := fstest.MapFS{
			"migrations/000001_first.sql": {Data: []byte("CREATE TABLE result (value TEXT);")},
			a:                             identityFile(identityA, "legacy", "INSERT INTO result VALUES ('identified');"),
		}
		if err := migrateFS(ctx, db, config.SQLite, files); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM result WHERE value = 'identified'").Scan(&count); err != nil || count != 1 {
			t.Fatalf("result count %d: %v", count, err)
		}
	})
	t.Run("applied content and late sibling fail before SQL", func(t *testing.T) {
		db := newDB(t)
		original := identityFile(identityA, "legacy", "CREATE TABLE result (value TEXT);")
		if err := migrateFS(ctx, db, config.SQLite, fstest.MapFS{a: original}); err != nil {
			t.Fatal(err)
		}
		cases := []fstest.MapFS{
			{a: identityFile(identityA, "legacy", "CREATE TABLE result (value INTEGER);"), b: identityFile(identityB, identityA, "INSERT INTO result VALUES ('unexpected');")},
			{a: original, b: identityFile(identityB, "legacy", "INSERT INTO result VALUES ('unexpected');")},
			{b: identityFile(identityB, "legacy", "INSERT INTO result VALUES ('unexpected');")},
		}
		for _, files := range cases {
			files["migrations/000001_pending.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE should_not_exist (id TEXT);")}
			if err := migrateFS(ctx, db, config.SQLite, files); err == nil {
				t.Fatal("expected preflight error")
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM result").Scan(&count); err != nil || count != 0 {
				t.Fatalf("unexpected SQL effects: %d, %v", count, err)
			}
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
				t.Fatalf("unexpected legacy SQL effects: %d, %v", count, err)
			}
		}
	})
	t.Run("invalid source never executes legacy SQL", func(t *testing.T) {
		cases := []fstest.MapFS{
			{a: identityFile(identityA, identityB, "SELECT 1;")},
			{a: identityFile(identityA, "legacy", "SELECT 1;"), b: identityFile(identityB, "legacy", "SELECT 1;")},
			{a: identityFile(identityA, identityB, "SELECT 1;"), b: identityFile(identityB, identityA, "SELECT 1;")},
			{a: identityFile(identityA, "legacy", "SELECT 1;"), "migrations/" + identityA + "_other.sql": identityFile(identityA, "legacy", "SELECT 1;")},
			{a: {Data: []byte("SELECT 1;")}},
		}
		for _, files := range cases {
			db := newDB(t)
			files["migrations/000001_first.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE should_not_exist (id TEXT);")}
			if err := migrateFS(ctx, db, config.SQLite, files); err == nil {
				t.Fatal("expected invalid source error")
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
				t.Fatalf("unexpected legacy SQL effects: %d, %v", count, err)
			}
		}
	})
	t.Run("unknown numeric history blocks SQL", func(t *testing.T) {
		db := newDB(t)
		if _, err := db.Exec("CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY, applied_at TEXT NOT NULL); INSERT INTO schema_migrations VALUES (100, 'then')"); err != nil {
			t.Fatal(err)
		}
		err := migrateFS(ctx, db, config.SQLite, fstest.MapFS{a: identityFile(identityA, "legacy", "CREATE TABLE should_not_exist (id TEXT);")})
		if err == nil || !strings.Contains(err.Error(), "100") {
			t.Fatalf("error = %v", err)
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
			t.Fatalf("unexpected SQL effects: %d, %v", count, err)
		}
	})
	t.Run("failure rolls back SQL and identity history", func(t *testing.T) {
		db := newDB(t)
		files := fstest.MapFS{a: identityFile(identityA, "legacy", "CREATE TABLE result (value TEXT);"), c: identityFile(identityC, identityA, "INSERT INTO missing VALUES (1);")}
		if err := migrateFS(ctx, db, config.SQLite, files); err == nil {
			t.Fatal("expected SQL failure")
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name IN ('result', 'schema_migrations_identified')").Scan(&count); err != nil || count != 0 {
			t.Fatalf("transaction not rolled back: %d, %v", count, err)
		}
	})
}
