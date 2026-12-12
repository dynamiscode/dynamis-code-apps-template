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
	a := streamFile("template", "20240101000000", identityA, "create")
	b := streamFile("template", "20240102000000", identityB, "insert")
	c := streamFile("company", "20230101000000", identityC, "insert")
	files := migrationSource(fstest.MapFS{
		a: migrationSQL("CREATE TABLE migration_result (value TEXT NOT NULL);"),
		b: migrationSQL("INSERT INTO migration_result VALUES ('template');"),
		c: migrationSQL("INSERT INTO migration_result VALUES ('company');"),
	})
	for range 2 {
		if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result").Scan(&count); err != nil || count != 2 {
		t.Fatalf("result rows = %d: %v", count, err)
	}
	for _, tc := range []struct {
		stream, id string
		position   int
	}{{"template", identityA, 1}, {"template", identityB, 2}, {"company", identityC, 1}} {
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_streamed WHERE stream = $1 AND migration_id = $2 AND position = $3", tc.stream, tc.id, tc.position).Scan(&count); err != nil || count != 1 {
			t.Fatalf("history %s/%s at %d: count %d: %v", tc.stream, tc.id, tc.position, count, err)
		}
	}
}

func TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged(t *testing.T) {
	ctx := context.Background()
	for _, stream := range []string{"template", "company"} {
		t.Run(stream, func(t *testing.T) {
			db := identityPostgresDB(t)
			a := streamFile(stream, "20240102000000", identityA, "original")
			b := streamFile(stream, "20240103000000", identityB, "pending")
			earlier := streamFile(stream, "20240101000000", identityC, "earlier")
			original := migrationSQL("CREATE TABLE migration_result (value TEXT); INSERT INTO migration_result VALUES ('original');")
			if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: migrationSource(fstest.MapFS{a: original})}); err != nil {
				t.Fatal(err)
			}
			var checksum string
			if err := db.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations_streamed WHERE migration_id = $1", identityA).Scan(&checksum); err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				name  string
				files fstest.MapFS
			}{
				{"earlier file", fstest.MapFS{a: original, earlier: migrationSQL("INSERT INTO migration_result VALUES ('unexpected');")}},
				{"changed checksum", fstest.MapFS{a: migrationSQL("CREATE TABLE migration_result (value INTEGER);"), b: migrationSQL("INSERT INTO migration_result VALUES ('unexpected');")}},
				{"missing applied", fstest.MapFS{b: migrationSQL("INSERT INTO migration_result VALUES ('unexpected');")}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					tc.files[streamFile("template", "20250101000000", "44444444-4444-4444-8444-444444444444", "pending")] = migrationSQL("CREATE TABLE should_not_exist (id TEXT);")
					if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: migrationSource(tc.files)}); err == nil {
						t.Fatal("expected preflight error")
					}
					var count int
					if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result WHERE value = 'original'").Scan(&count); err != nil || count != 1 {
						t.Fatalf("original rows = %d: %v", count, err)
					}
					if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result").Scan(&count); err != nil || count != 1 {
						t.Fatalf("total rows = %d: %v", count, err)
					}
					if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'should_not_exist'`).Scan(&count); err != nil || count != 0 {
						t.Fatalf("pending tables = %d: %v", count, err)
					}
					if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_streamed WHERE stream = $1 AND migration_id = $2 AND position = 1 AND checksum = $3", stream, identityA, checksum).Scan(&count); err != nil || count != 1 {
						t.Fatalf("original history = %d: %v", count, err)
					}
					if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != 1 {
						t.Fatalf("history rows = %d: %v", count, err)
					}
				})
			}
		})
	}
}

func TestPostgresIdentifiedMigrationFailureRollsBack(t *testing.T) {
	ctx := context.Background()
	db := identityPostgresDB(t)
	files := migrationSource(fstest.MapFS{
		streamFile("template", "20240101000000", identityA, "create"): migrationSQL("CREATE TABLE migration_result (value TEXT);"),
		streamFile("company", "20240101000000", identityB, "fail"):    migrationSQL("INSERT INTO nonexistent_migration_table VALUES (1);"),
	})
	if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err == nil {
		t.Fatal("expected migration failure")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name IN ('migration_result', 'schema_migrations_streamed', 'schema_migrations')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tables left after rollback = %d: %v", count, err)
	}
}

func TestPostgresIdentifiedMigrationDraftHistory(t *testing.T) {
	ctx := context.Background()
	for _, populated := range []bool{false, true} {
		t.Run(fmt.Sprintf("populated=%t", populated), func(t *testing.T) {
			db := identityPostgresDB(t)
			if _, err := db.ExecContext(ctx, "CREATE TABLE schema_migrations_identified (migration_id TEXT PRIMARY KEY, checksum TEXT NOT NULL, position BIGINT NOT NULL UNIQUE, applied_at TEXT NOT NULL)"); err != nil {
				t.Fatal(err)
			}
			if populated {
				if _, err := db.ExecContext(ctx, "INSERT INTO schema_migrations_identified VALUES ($1, 'checksum', 1, 'then')", identityB); err != nil {
					t.Fatal(err)
				}
			}
			files := migrationSource(fstest.MapFS{streamFile("template", "20240101000000", identityA, "create"): migrationSQL("CREATE TABLE migration_result (value TEXT);")})
			err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files})
			if (err != nil) != populated {
				t.Fatalf("populated=%t: %v", populated, err)
			}
			var count int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'migration_result'`).Scan(&count); err != nil || count != boolInt(!populated) {
				t.Fatalf("result table count %d: %v", count, err)
			}
		})
	}
}

func TestPostgresIdentifiedMigrationReviewedCompanyFirst(t *testing.T) {
	ctx := context.Background()
	db := identityPostgresDB(t)
	company := streamFile("company", "20240101000000", identityA, "company")
	template := streamFile("template", "20240101000000", identityB, "template")
	companySQL := "CREATE TABLE migration_result (value TEXT); INSERT INTO migration_result VALUES ('company');"
	templateSQL := "INSERT INTO migration_result VALUES ('template');"
	files := migrationSource(fstest.MapFS{company: migrationSQL(companySQL)})
	if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[template] = migrationSQL(templateSQL)
	if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err == nil {
		t.Fatal("expected missing review error")
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result").Scan(&count); err != nil || count != 1 {
		t.Fatalf("rows after refusal = %d: %v", count, err)
	}
	files["migration_reviews.json"] = migrationSQL(reviewJSON(identityB, templateSQL, identityA, companySQL))
	for range 2 {
		if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result WHERE value = 'template'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("template rows = %d: %v", count, err)
	}
}

func TestPostgresIdentifiedMigrationCompatibleInstallOrders(t *testing.T) {
	ctx := context.Background()
	legacy := streamFile("template", "20230101000000", identityC, "base")
	template := streamFile("template", "20240101000000", identityA, "add_column")
	company := streamFile("company", "20240101000000", identityB, "insert")
	legacySQL := "CREATE TABLE migration_result (name TEXT); INSERT INTO migration_result VALUES ('base');"
	templateSQL := "ALTER TABLE migration_result ADD COLUMN category TEXT DEFAULT 'shared'; UPDATE migration_result SET category = 'migrated' WHERE name = 'base';"
	companySQL := "INSERT INTO migration_result (name) VALUES ('company');"
	for _, order := range []string{"fresh", "template-first", "company-first"} {
		t.Run(order, func(t *testing.T) {
			db := identityPostgresDB(t)
			files := migrationSource(fstest.MapFS{legacy: migrationSQL(legacySQL)})
			switch order {
			case "fresh":
				files[template], files[company] = migrationSQL(templateSQL), migrationSQL(companySQL)
			case "template-first":
				files[template] = migrationSQL(templateSQL)
			case "company-first":
				files[company] = migrationSQL(companySQL)
			}
			if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err != nil {
				t.Fatal(err)
			}
			files[template], files[company] = migrationSQL(templateSQL), migrationSQL(companySQL)
			if order == "company-first" {
				files["migration_reviews.json"] = migrationSQL(reviewJSON(identityA, templateSQL, identityB, companySQL))
			}
			if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err != nil {
				t.Fatal(err)
			}
			var columns int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'migration_result' AND ((column_name = 'name' AND data_type = 'text') OR (column_name = 'category' AND data_type = 'text' AND column_default = '''shared''::text'))`).Scan(&columns); err != nil || columns != 2 {
				t.Fatalf("expected schema columns = 2, got %d: %v", columns, err)
			}
			rows, err := db.QueryContext(ctx, "SELECT name, category FROM migration_result ORDER BY name")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for _, want := range []struct{ name, category string }{{"base", "migrated"}, {"company", "shared"}} {
				var name, category string
				if !rows.Next() {
					t.Fatalf("missing row %s: %v", want.name, rows.Err())
				}
				if err := rows.Scan(&name, &category); err != nil || name != want.name || category != want.category {
					t.Fatalf("row = %q, %q: %v", name, category, err)
				}
			}
			if rows.Next() || rows.Err() != nil {
				t.Fatalf("unexpected extra row: %v", rows.Err())
			}
		})
	}
}

func TestPostgresIdentifiedMigrationReviewedFailureRollsBack(t *testing.T) {
	ctx := context.Background()
	db := identityPostgresDB(t)
	company := streamFile("company", "20240101000000", identityA, "company")
	template := streamFile("template", "20240101000000", identityB, "incompatible")
	companySQL := "CREATE TABLE migration_result (value TEXT); INSERT INTO migration_result VALUES ('company');"
	templateSQL := "CREATE TABLE pending_effect (id TEXT); INSERT INTO missing_table VALUES (1);"
	files := migrationSource(fstest.MapFS{company: migrationSQL(companySQL)})
	if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[template] = migrationSQL(templateSQL)
	files["migration_reviews.json"] = migrationSQL(reviewJSON(identityB, templateSQL, identityA, companySQL))
	if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err == nil {
		t.Fatal("expected incompatible SQL to fail")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'pending_effect'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("pending tables = %d: %v", count, err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != 1 {
		t.Fatalf("history rows = %d: %v", count, err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM migration_result WHERE value = 'company'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("company rows = %d: %v", count, err)
	}
}

func TestPostgresIdentifiedMigrationAdvisoryLock(t *testing.T) {
	ctx := context.Background()
	db := identityPostgresDB(t)
	holder, err := Open(ctx, config.Database{Driver: config.Postgres, URL: os.Getenv("POSTGRES_TEST_URL"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	tx, err := holder.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(1935767101)"); err != nil {
		t.Fatal(err)
	}
	files := migrationSource(fstest.MapFS{streamFile("template", "20240101000000", identityA, "create"): migrationSQL("CREATE TABLE migration_result (id TEXT);")})
	if _, err := db.ExecContext(ctx, "SET lock_timeout = '500ms'"); err != nil {
		t.Fatal(err)
	}
	if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err == nil || !strings.Contains(err.Error(), "lock timeout") {
		t.Fatalf("migration did not wait for advisory lock: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := migrateFS(ctx, db, config.Postgres, MigrationSource{FS: files}); err != nil {
		t.Fatalf("migration after lock release: %v", err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_streamed WHERE migration_id = $1", identityA).Scan(&count); err != nil || count != 1 {
		t.Fatalf("applied history = %d: %v", count, err)
	}
}
