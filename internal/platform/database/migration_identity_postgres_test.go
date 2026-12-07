package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func identityPostgresDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	db, err := Open(ctx, config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "migration_identity_" + hex.EncodeToString(random[:])
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE SCHEMA "%s"`, schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`DROP SCHEMA "%s" CASCADE`, schema)); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`SET search_path TO "%s"`, schema)); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPostgresIdentifiedMigrationsApplyInOrderAndResume(t *testing.T) {
	ctx := context.Background()
	db := identityPostgresDB(t)
	a := "migrations/" + identityA + "_a.sql"
	b := "migrations/" + identityB + "_b.sql"
	first := identityFile(identityB, "legacy", "CREATE TABLE migration_result (value TEXT NOT NULL);")
	files := fstest.MapFS{b: first}
	if err := migrateFS(ctx, db, config.Postgres, files); err != nil {
		t.Fatal(err)
	}
	files[a] = identityFile(identityA, identityB, "INSERT INTO migration_result VALUES ('applied');")
	for range 2 {
		if err := migrateFS(ctx, db, config.Postgres, files); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result WHERE value = 'applied'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("applied rows = %d, error = %v", count, err)
	}
	rows, err := db.QueryContext(ctx, "SELECT migration_id, position FROM schema_migrations_identified ORDER BY position")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for i, want := range []string{identityB, identityA} {
		if !rows.Next() {
			t.Fatalf("missing migration at position %d: %v", i+1, rows.Err())
		}
		var id string
		var position int
		if err := rows.Scan(&id, &position); err != nil {
			t.Fatal(err)
		}
		if id != want || position != i+1 {
			t.Fatalf("migration %d = %s at %d, want %s at %d", i+1, id, position, want, i+1)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("unexpected additional history or error: %v", rows.Err())
	}
}

func TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged(t *testing.T) {
	ctx := context.Background()
	db := identityPostgresDB(t)
	a := "migrations/" + identityA + "_a.sql"
	b := "migrations/" + identityB + "_b.sql"
	original := identityFile(identityA, "legacy", "CREATE TABLE migration_result (value TEXT); INSERT INTO migration_result VALUES ('original');")
	if err := migrateFS(ctx, db, config.Postgres, fstest.MapFS{a: original}); err != nil {
		t.Fatal(err)
	}
	var checksum string
	if err := db.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations_identified WHERE migration_id = $1", identityA).Scan(&checksum); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, errorText string
		files           fstest.MapFS
	}{
		{"sibling", "divergent", fstest.MapFS{
			a: original,
			b: identityFile(identityB, "legacy", "INSERT INTO migration_result VALUES ('unexpected');"),
		}},
		{"changed checksum", "checksum", fstest.MapFS{
			a: identityFile(identityA, "legacy", "CREATE TABLE migration_result (value INTEGER);"),
			b: identityFile(identityB, identityA, "INSERT INTO migration_result VALUES ('unexpected');"),
		}},
		{"different applied branch", "divergent", fstest.MapFS{
			b: identityFile(identityB, "legacy", "INSERT INTO migration_result VALUES ('unexpected');"),
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.files["migrations/000001_pending.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE should_not_exist (id TEXT);")}
			err := migrateFS(ctx, db, config.Postgres, tc.files)
			if err == nil || !strings.Contains(err.Error(), tc.errorText) {
				t.Fatalf("error = %v, want %q", err, tc.errorText)
			}
			var count int
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result WHERE value = 'original'").Scan(&count); err != nil || count != 1 {
				t.Fatalf("original rows = %d, error = %v", count, err)
			}
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result").Scan(&count); err != nil || count != 1 {
				t.Fatalf("total rows = %d, error = %v", count, err)
			}
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'should_not_exist'`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("pending legacy tables = %d, error = %v", count, err)
			}
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_identified WHERE migration_id = $1 AND position = 1 AND checksum = $2", identityA, checksum).Scan(&count); err != nil || count != 1 {
				t.Fatalf("original history rows = %d, error = %v", count, err)
			}
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_identified").Scan(&count); err != nil || count != 1 {
				t.Fatalf("total history rows = %d, error = %v", count, err)
			}
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&count); err != nil || count != 0 {
				t.Fatalf("legacy history rows = %d, error = %v", count, err)
			}
		})
	}
}

func TestPostgresIdentifiedMigrationFailureRollsBack(t *testing.T) {
	ctx := context.Background()
	db := identityPostgresDB(t)
	files := fstest.MapFS{
		"migrations/" + identityA + "_a.sql": identityFile(identityA, "legacy", "CREATE TABLE migration_result (value TEXT);"),
		"migrations/" + identityB + "_b.sql": identityFile(identityB, identityA, "INSERT INTO nonexistent_migration_table VALUES (1);"),
	}
	if err := migrateFS(ctx, db, config.Postgres, files); err == nil {
		t.Fatal("expected migration failure")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name IN ('migration_result', 'schema_migrations_identified', 'schema_migrations')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tables left after rollback = %d, error = %v", count, err)
	}
}
