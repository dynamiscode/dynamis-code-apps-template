package database

import (
	"context"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestPostgresMigrations(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}

	db, err := Open(context.Background(), config.Database{
		Driver:       config.Postgres,
		URL:          url,
		MaxOpenConns: 4,
		MaxIdleConns: 2,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := Migrate(context.Background(), db, config.Postgres); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := Migrate(context.Background(), db, config.Postgres); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}

	migrations, err := loadIdentifiedMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&count); err != nil || count != len(migrations) {
		t.Fatalf("applied migrations = %d, want %d: %v", count, len(migrations), err)
	}
}

func TestPostgresMigrationFailureRollsBack(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	db, err := Open(context.Background(), config.Database{
		Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { db.Close() })

	err = migrateFS(context.Background(), db, config.Postgres, fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)},
		"migrations/template_20260101000000_11111111-1111-4111-8111-111111111111_interrupted.sql": {Data: []byte(
			"CREATE TABLE interrupted (id TEXT); INSERT INTO interrupted (missing_column) VALUES (1);",
		)},
	})
	if err == nil {
		t.Fatal("migrateFS() error = nil, want failure")
	}
	if !strings.Contains(err.Error(), "missing_column") {
		t.Fatalf("migrateFS() error = %v, want missing_column error after table creation", err)
	}
	var count int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'interrupted'",
	).Scan(&count); err != nil {
		t.Fatalf("query interrupted table: %v", err)
	}
	if count != 0 {
		t.Fatalf("interrupted table count = %d, want 0", count)
	}
}
