package database

import (
	"context"
	"crypto/sha256"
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

func streamFile(stream, timestamp, id, description string) string {
	return fmt.Sprintf("migrations/%s_%s_%s_%s.sql", stream, timestamp, id, description)
}

func migrationSQL(sql string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(sql)}
}

func migrationSource(files fstest.MapFS) fstest.MapFS {
	files["migration_reviews.json"] = &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}
	return files
}

func identitySQLiteDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestIdentifiedMigrationStreams(t *testing.T) {
	ctx := context.Background()
	templateA := streamFile("template", "20240101000000", identityA, "create")
	templateB := streamFile("template", "20240101000000", identityB, "insert")
	companyC := streamFile("company", "20230101000000", identityC, "insert")
	db := identitySQLiteDB(t)
	files := migrationSource(fstest.MapFS{
		templateA: migrationSQL("CREATE TABLE result (value TEXT); INSERT INTO result VALUES ('template a');"),
		templateB: migrationSQL("INSERT INTO result VALUES ('template b');"),
		companyC:  migrationSQL("INSERT INTO result VALUES ('company');"),
	})
	for range 2 {
		if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := db.Query("SELECT value FROM result ORDER BY rowid")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range []string{"template a", "template b", "company"} {
		var got string
		if !rows.Next() {
			t.Fatalf("missing %q: %v", want, rows.Err())
		}
		if err := rows.Scan(&got); err != nil || got != want {
			t.Fatalf("got %q, want %q: %v", got, want, err)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("extra result or error: %v", rows.Err())
	}
	rows.Close()
	for _, tc := range []struct {
		stream, id string
		position   int
	}{{"template", identityA, 1}, {"template", identityB, 2}, {"company", identityC, 1}} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed WHERE stream = ? AND migration_id = ? AND position = ?", tc.stream, tc.id, tc.position).Scan(&count); err != nil || count != 1 {
			t.Fatalf("history %s/%s at %d: count %d: %v", tc.stream, tc.id, tc.position, count, err)
		}
	}
}

func TestIdentifiedMigrationProfilePrunedPrefix(t *testing.T) {
	ctx := context.Background()
	db := identitySQLiteDB(t)
	base := streamFile("template", "20240101000000", identityA, "base")
	optional := streamFile("template", "20240102000000", identityB, "optional")
	shared := streamFile("template", "20240103000000", identityC, "shared")
	next := streamFile("template", "20240104000000", "44444444-4444-4444-8444-444444444444", "next")
	files := migrationSource(fstest.MapFS{
		base:   migrationSQL("CREATE TABLE result (value TEXT);"),
		shared: migrationSQL("INSERT INTO result VALUES ('shared');"),
	})
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[next] = migrationSQL("INSERT INTO result VALUES ('next');")
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[optional] = migrationSQL("INSERT INTO result VALUES ('optional');")
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err == nil {
		t.Fatal("changing the applied profile must be refused")
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM result WHERE value IN ('shared', 'next')").Scan(&count); err != nil || count != 2 {
		t.Fatalf("preserved rows = %d: %v", count, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != 3 {
		t.Fatalf("preserved history = %d: %v", count, err)
	}
}

func TestIdentifiedMigrationPreflight(t *testing.T) {
	ctx := context.Background()
	for _, stream := range []string{"template", "company"} {
		t.Run(stream, func(t *testing.T) {
			db := identitySQLiteDB(t)
			a := streamFile(stream, "20240102000000", identityA, "original")
			b := streamFile(stream, "20240103000000", identityB, "pending")
			earlier := streamFile(stream, "20240101000000", identityC, "earlier")
			original := migrationSQL("CREATE TABLE result (value TEXT); INSERT INTO result VALUES ('original');")
			if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: migrationSource(fstest.MapFS{a: original})}); err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				name  string
				files fstest.MapFS
			}{
				{"changed checksum", fstest.MapFS{a: migrationSQL("CREATE TABLE result (value INTEGER);"), b: migrationSQL("INSERT INTO result VALUES ('unexpected');")}},
				{"missing applied", fstest.MapFS{b: migrationSQL("INSERT INTO result VALUES ('unexpected');")}},
				{"earlier file", fstest.MapFS{a: original, earlier: migrationSQL("INSERT INTO result VALUES ('unexpected');")}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					tc.files[streamFile("template", "20250101000000", "44444444-4444-4444-8444-444444444444", "pending")] = migrationSQL("CREATE TABLE should_not_exist (id TEXT);")
					if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: migrationSource(tc.files)}); err == nil {
						t.Fatal("expected preflight error")
					}
					var count int
					if err := db.QueryRow("SELECT COUNT(*) FROM result WHERE value = 'original'").Scan(&count); err != nil || count != 1 {
						t.Fatalf("original rows %d: %v", count, err)
					}
					if err := db.QueryRow("SELECT COUNT(*) FROM result").Scan(&count); err != nil || count != 1 {
						t.Fatalf("result rows %d: %v", count, err)
					}
					if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
						t.Fatalf("pending legacy effects %d: %v", count, err)
					}
					if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != 1 {
						t.Fatalf("history rows %d: %v", count, err)
					}
				})
			}
		})
	}
}

func TestIdentifiedMigrationInvalidSource(t *testing.T) {
	valid := streamFile("template", "20240101000000", identityA, "valid")
	for _, tc := range []struct {
		name  string
		files fstest.MapFS
	}{
		{"duplicate UUID across streams", fstest.MapFS{valid: migrationSQL("SELECT 1;"), streamFile("company", "20240102000000", identityA, "other"): migrationSQL("SELECT 1;")}},
		{"unsupported stream", fstest.MapFS{streamFile("other", "20240101000000", identityB, "other"): migrationSQL("SELECT 1;")}},
		{"invalid date", fstest.MapFS{streamFile("template", "20240230000000", identityB, "other"): migrationSQL("SELECT 1;")}},
		{"short timestamp", fstest.MapFS{streamFile("template", "20240101", identityB, "other"): migrationSQL("SELECT 1;")}},
		{"uppercase UUID", fstest.MapFS{streamFile("template", "20240101000000", strings.ToUpper(identityB), "other"): migrationSQL("SELECT 1;")}},
		{"invalid description", fstest.MapFS{streamFile("template", "20240101000000", identityB, "bad-name"): migrationSQL("SELECT 1;")}},
		{"duplicate numeric version", fstest.MapFS{"migrations/000001_a.sql": migrationSQL("SELECT 1;"), "migrations/000001_b.sql": migrationSQL("SELECT 1;")}},
		{"new numeric version", fstest.MapFS{"migrations/000100_new.sql": migrationSQL("SELECT 1;")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := identitySQLiteDB(t)
			tc.files[streamFile("template", "20250101000000", "44444444-4444-4444-8444-444444444444", "pending")] = migrationSQL("CREATE TABLE should_not_exist (id TEXT);")
			if err := migrateFS(context.Background(), db, config.SQLite, MigrationSource{FS: migrationSource(tc.files)}); err == nil {
				t.Fatal("expected invalid source error")
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
				t.Fatalf("pending SQL effects %d: %v", count, err)
			}
		})
	}
}

func TestIdentifiedMigrationLegacyHistory(t *testing.T) {
	ctx := context.Background()
	file := streamFile("template", "20240101000000", identityA, "pending")
	t.Run("unknown numeric history", func(t *testing.T) {
		db := identitySQLiteDB(t)
		if _, err := db.Exec("CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY, applied_at TEXT NOT NULL); INSERT INTO schema_migrations VALUES (100, 'then')"); err != nil {
			t.Fatal(err)
		}
		err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: migrationSource(fstest.MapFS{file: migrationSQL("CREATE TABLE should_not_exist (id TEXT);")})})
		if err == nil {
			t.Fatalf("error = %v", err)
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
			t.Fatalf("SQL effects %d: %v", count, err)
		}
	})
	t.Run("known numeric history is refused without changes", func(t *testing.T) {
		db := identitySQLiteDB(t)
		if _, err := db.Exec("CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY, applied_at TEXT NOT NULL); INSERT INTO schema_migrations VALUES (1, 'then'), (75, 'earlier')"); err != nil {
			t.Fatal(err)
		}
		if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: migrationSource(fstest.MapFS{file: migrationSQL("CREATE TABLE result (id TEXT);")})}); err == nil {
			t.Fatal("expected numeric history refusal")
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE (version = 1 AND applied_at = 'then') OR (version = 75 AND applied_at = 'earlier')").Scan(&count); err != nil || count != 2 {
			t.Fatalf("legacy history rows %d: %v", count, err)
		}
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'schema_migrations_identified'").Scan(&count); err != nil || count != 0 {
			t.Fatalf("draft history created: %d: %v", count, err)
		}
	})
	for _, populated := range []bool{false, true} {
		t.Run(fmt.Sprintf("draft history populated=%t", populated), func(t *testing.T) {
			db := identitySQLiteDB(t)
			if _, err := db.Exec("CREATE TABLE schema_migrations_identified (migration_id TEXT PRIMARY KEY, checksum TEXT NOT NULL, position BIGINT NOT NULL UNIQUE, applied_at TEXT NOT NULL)"); err != nil {
				t.Fatal(err)
			}
			if populated {
				if _, err := db.Exec("INSERT INTO schema_migrations_identified VALUES (?, 'checksum', 1, 'then')", identityB); err != nil {
					t.Fatal(err)
				}
			}
			err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: migrationSource(fstest.MapFS{file: migrationSQL("CREATE TABLE result (id TEXT);")})})
			if (err != nil) != populated {
				t.Fatalf("populated=%t: %v", populated, err)
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'result'").Scan(&count); err != nil || count != boolInt(!populated) {
				t.Fatalf("result table count %d: %v", count, err)
			}
		})
	}
}

func TestLegacyBranchNumericHistoryIsNotConverted(t *testing.T) {
	for version := 100; version <= 104; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			db := identitySQLiteDB(t)
			if _, err := db.Exec(`CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY, applied_at TEXT NOT NULL);
				CREATE TABLE retained_data (value TEXT NOT NULL);
				INSERT INTO retained_data VALUES ('preserve')`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO schema_migrations VALUES (?, 'then')`, version); err != nil {
				t.Fatal(err)
			}
			if err := Migrate(context.Background(), db, config.SQLite); err == nil {
				t.Fatal("expected numeric history refusal")
			}
			var value string
			if err := db.QueryRow(`SELECT value FROM retained_data`).Scan(&value); err != nil || value != "preserve" {
				t.Fatalf("retained data = %q: %v", value, err)
			}
			var count int
			if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ? AND applied_at = 'then'`, version).Scan(&count); err != nil || count != 1 {
				t.Fatalf("legacy history count = %d: %v", count, err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'schema_migrations_streamed'`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("streamed history created: %d: %v", count, err)
			}
		})
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func TestIdentifiedMigrationInvalidStoredHistory(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ name, mutation string }{
		{"wrong position", "UPDATE schema_migrations_streamed SET position = 2"},
		{"unknown identity", "UPDATE schema_migrations_streamed SET migration_id = '" + identityB + "'"},
		{"wrong stream", "UPDATE schema_migrations_streamed SET stream = 'company'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := identitySQLiteDB(t)
			a := streamFile("template", "20240101000000", identityA, "create")
			files := migrationSource(fstest.MapFS{a: migrationSQL("CREATE TABLE result (id TEXT);")})
			if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(tc.mutation); err != nil {
				t.Fatal(err)
			}
			files[streamFile("template", "20250101000000", identityC, "pending")] = migrationSQL("CREATE TABLE should_not_exist (id TEXT);")
			if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err == nil {
				t.Fatal("expected invalid history error")
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
				t.Fatalf("pending SQL effects %d: %v", count, err)
			}
		})
	}
}

func TestIdentifiedMigrationFailureRollsBack(t *testing.T) {
	db := identitySQLiteDB(t)
	files := migrationSource(fstest.MapFS{
		streamFile("template", "20240101000000", identityA, "create"): migrationSQL("CREATE TABLE result (value TEXT);"),
		streamFile("company", "20240101000000", identityB, "fail"):    migrationSQL("INSERT INTO missing VALUES (1);"),
	})
	if err := migrateFS(context.Background(), db, config.SQLite, MigrationSource{FS: files}); err == nil {
		t.Fatal("expected SQL failure")
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name IN ('result', 'schema_migrations_streamed', 'schema_migrations')").Scan(&count); err != nil || count != 0 {
		t.Fatalf("transaction not rolled back: %d: %v", count, err)
	}
}

func reviewJSON(templateID, templateSQL, companyID, companySQL string) string {
	return fmt.Sprintf(`{"reviews":[{"template_id":%q,"template_sha256":"%x","company_head_id":%q,"company_head_sha256":"%x"}]}`,
		templateID, sha256.Sum256([]byte(templateSQL)), companyID, sha256.Sum256([]byte(companySQL)))
}

func TestIdentifiedMigrationReviewedCompanyFirst(t *testing.T) {
	ctx := context.Background()
	db := identitySQLiteDB(t)
	company := streamFile("company", "20240101000000", identityA, "company")
	template := streamFile("template", "20240101000000", identityB, "template")
	companySQL := "CREATE TABLE result (value TEXT); INSERT INTO result VALUES ('company');"
	templateSQL := "INSERT INTO result VALUES ('template');"
	files := migrationSource(fstest.MapFS{company: migrationSQL(companySQL)})
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[template] = migrationSQL(templateSQL)
	err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files})
	if err == nil || !strings.Contains(err.Error(), identityA) || !strings.Contains(err.Error(), identityB) {
		t.Fatalf("missing approval error = %v", err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM result").Scan(&count); err != nil || count != 1 {
		t.Fatalf("result rows after refusal = %d: %v", count, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != 1 {
		t.Fatalf("history rows after refusal = %d: %v", count, err)
	}
	files["migration_reviews.json"] = migrationSQL(reviewJSON(identityB, templateSQL, identityA, companySQL))
	for range 2 {
		if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM result WHERE value = 'template'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("template rows = %d: %v", count, err)
	}
}

func TestIdentifiedMigrationStaleReview(t *testing.T) {
	ctx := context.Background()
	db := identitySQLiteDB(t)
	companyA := streamFile("company", "20240101000000", identityA, "first")
	companyB := streamFile("company", "20240102000000", identityB, "second")
	template := streamFile("template", "20240101000000", identityC, "late")
	firstSQL := "CREATE TABLE result (value TEXT);"
	secondSQL := "INSERT INTO result VALUES ('company');"
	templateSQL := "INSERT INTO result VALUES ('template');"
	files := migrationSource(fstest.MapFS{companyA: migrationSQL(firstSQL)})
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[companyB] = migrationSQL(secondSQL)
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[template] = migrationSQL(templateSQL)
	files["migration_reviews.json"] = migrationSQL(reviewJSON(identityC, templateSQL, identityA, firstSQL))
	err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files})
	if err == nil || !strings.Contains(err.Error(), identityB) || !strings.Contains(err.Error(), identityC) {
		t.Fatalf("stale approval error = %v", err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM result").Scan(&count); err != nil || count != 1 {
		t.Fatalf("result rows = %d: %v", count, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != 2 {
		t.Fatalf("history rows = %d: %v", count, err)
	}
	files["migration_reviews.json"] = migrationSQL(reviewJSON(identityC, templateSQL, identityB, secondSQL))
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
}

func TestIdentifiedMigrationInvalidReviews(t *testing.T) {
	template := streamFile("template", "20240101000000", identityA, "template")
	company := streamFile("company", "20240101000000", identityB, "company")
	templateSQL, companySQL := "CREATE TABLE should_not_exist (id TEXT);", "SELECT 1;"
	valid := reviewJSON(identityA, templateSQL, identityB, companySQL)
	record := strings.TrimSuffix(strings.TrimPrefix(valid, `{"reviews":[`), `]}`)
	for _, tc := range []struct{ name, manifest string }{
		{"missing", ""},
		{"invalid JSON", "{"},
		{"unknown field", `{"reviews":[],"extra":true}`},
		{"duplicate top-level key", `{"reviews":[],"reviews":[]}`},
		{"duplicate record key", strings.Replace(valid, `"template_id":`, `"template_id":"`+identityA+`","template_id":`, 1)},
		{"null reviews", `{"reviews":null}`},
		{"unknown record field", strings.Replace(valid, `"template_id":`, `"extra":"x","template_id":`, 1)},
		{"missing field", `{"reviews":[{}]}`},
		{"duplicate", `{"reviews":[` + record + `,` + record + `]}`},
		{"invalid id", strings.Replace(valid, identityA, strings.ToUpper(identityA), 1)},
		{"invalid hash", strings.Replace(valid, fmt.Sprintf("%x", sha256.Sum256([]byte(templateSQL))), "bad", 1)},
		{"wrong hash", strings.Replace(valid, fmt.Sprintf("%x", sha256.Sum256([]byte(templateSQL))), strings.Repeat("0", 64), 1)},
		{"missing template", strings.Replace(valid, identityA, identityC, 1)},
		{"wrong stream", reviewJSON(identityB, companySQL, identityA, templateSQL)},
		{"trailing JSON", valid + `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := identitySQLiteDB(t)
			files := fstest.MapFS{template: migrationSQL(templateSQL), company: migrationSQL(companySQL)}
			if tc.manifest != "" {
				files["migration_reviews.json"] = migrationSQL(tc.manifest)
			}
			if err := migrateFS(context.Background(), db, config.SQLite, MigrationSource{FS: files}); err == nil {
				t.Fatal("expected manifest error")
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'should_not_exist'").Scan(&count); err != nil || count != 0 {
				t.Fatalf("migration effects = %d: %v", count, err)
			}
		})
	}
}

func TestIdentifiedMigrationReviewedIncompatibleSQLRollsBack(t *testing.T) {
	ctx := context.Background()
	db := identitySQLiteDB(t)
	company := streamFile("company", "20240101000000", identityA, "company")
	template := streamFile("template", "20240101000000", identityB, "incompatible")
	companySQL := "CREATE TABLE result (value TEXT); INSERT INTO result VALUES ('company');"
	templateSQL := "CREATE TABLE pending_effect (id TEXT); INSERT INTO missing_table VALUES (1);"
	files := migrationSource(fstest.MapFS{company: migrationSQL(companySQL)})
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[template] = migrationSQL(templateSQL)
	files["migration_reviews.json"] = migrationSQL(reviewJSON(identityB, templateSQL, identityA, companySQL))
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err == nil {
		t.Fatal("expected incompatible SQL to fail")
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'pending_effect'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("pending table count = %d: %v", count, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != 1 {
		t.Fatalf("history rows = %d: %v", count, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM result WHERE value = 'company'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("company rows = %d: %v", count, err)
	}
}

func TestIdentifiedMigrationCompatibleInstallOrders(t *testing.T) {
	ctx := context.Background()
	legacy := streamFile("template", "20230101000000", identityC, "base")
	template := streamFile("template", "20240101000000", identityA, "add_column")
	company := streamFile("company", "20240101000000", identityB, "insert")
	legacySQL := "CREATE TABLE result (name TEXT); INSERT INTO result VALUES ('base');"
	templateSQL := "ALTER TABLE result ADD COLUMN category TEXT DEFAULT 'shared'; UPDATE result SET category = 'migrated' WHERE name = 'base';"
	companySQL := "INSERT INTO result (name) VALUES ('company');"
	for _, order := range []string{"fresh", "template-first", "company-first"} {
		t.Run(order, func(t *testing.T) {
			db := identitySQLiteDB(t)
			files := migrationSource(fstest.MapFS{legacy: migrationSQL(legacySQL)})
			if order == "template-first" {
				files[template] = migrationSQL(templateSQL)
			} else if order == "company-first" {
				files[company] = migrationSQL(companySQL)
			} else {
				files[template], files[company] = migrationSQL(templateSQL), migrationSQL(companySQL)
			}
			if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
				t.Fatal(err)
			}
			files[template], files[company] = migrationSQL(templateSQL), migrationSQL(companySQL)
			if order == "company-first" {
				files["migration_reviews.json"] = migrationSQL(reviewJSON(identityA, templateSQL, identityB, companySQL))
			}
			if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
				t.Fatal(err)
			}
			var schema string
			if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'result'").Scan(&schema); err != nil || schema != "CREATE TABLE result (name TEXT, category TEXT DEFAULT 'shared')" {
				t.Fatalf("result schema = %q: %v", schema, err)
			}
			rows, err := db.Query("SELECT name, category FROM result ORDER BY name")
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

func TestIdentifiedMigrationReviewUsesStartingCompanyHead(t *testing.T) {
	ctx := context.Background()
	db := identitySQLiteDB(t)
	first := streamFile("company", "20240101000000", identityA, "first")
	template := streamFile("template", "20240101000000", identityB, "template")
	next := streamFile("company", "20240102000000", identityC, "next")
	firstSQL := "CREATE TABLE result (value TEXT);"
	templateSQL := "INSERT INTO result VALUES ('template');"
	nextSQL := "INSERT INTO result VALUES ('company');"
	files := migrationSource(fstest.MapFS{first: migrationSQL(firstSQL)})
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	files[template], files[next] = migrationSQL(templateSQL), migrationSQL(nextSQL)
	files["migration_reviews.json"] = migrationSQL(reviewJSON(identityB, templateSQL, identityA, firstSQL))
	if err := migrateFS(ctx, db, config.SQLite, MigrationSource{FS: files}); err != nil {
		t.Fatal(err)
	}
	var firstValue, secondValue string
	rows, err := db.Query("SELECT value FROM result ORDER BY rowid")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("missing template row")
	}
	if err := rows.Scan(&firstValue); err != nil {
		t.Fatal(err)
	}
	if !rows.Next() {
		t.Fatal("missing company row")
	}
	if err := rows.Scan(&secondValue); err != nil {
		t.Fatal(err)
	}
	if firstValue != "template" || secondValue != "company" || rows.Next() || rows.Err() != nil {
		t.Fatalf("result order = %q, %q: %v", firstValue, secondValue, rows.Err())
	}
}
