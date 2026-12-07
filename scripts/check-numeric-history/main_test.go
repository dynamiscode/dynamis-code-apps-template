package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestNumericHistoryGuard(t *testing.T) {
	for _, tc := range []struct {
		name, path, source string
		wantFailure        bool
	}{
		{"past version count", "internal/feature/query.go", "package feature\nvar q = `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`", true},
		{"case and multiline", "cmd/app/query.go", "package app\nvar q = `select count(*)\nfrom SCHEMA_MIGRATIONS\nwhere version = 92`", true},
		{"mutation", "internal/feature/query.go", "package feature\nvar q = `DELETE FROM schema_migrations`", true},
		{"split literal", "internal/feature/query.go", "package feature\nvar q = `SELECT * FROM schema_` + `migrations`", true},
		{"stream table", "internal/feature/query.go", "package feature\nvar q = `SELECT * FROM schema_migrations_streamed`", false},
		{"test file", "internal/feature/query_test.go", "package feature\nvar q = `SELECT * FROM schema_migrations`", false},
		{"fixture", "internal/feature/testdata/fixture.sql", "SELECT * FROM schema_migrations;", false},
		{"production SQL", "internal/platform/database/migrations/company_20260101000000_test.sql", "UPDATE schema_migrations SET version = 1;", true},
		{"legacy foundation", foundation, foundationSQL + "\n", false},
		{"changed foundation", foundation, foundationSQL + "\nDELETE FROM schema_migrations;", true},
		{"detection", migrationRunner, "package database\nfunc migrateFS() { migrationTableExists(ctx, tx, driver, \"schema_migrations\"); tx.QueryRowContext(ctx, \"SELECT EXISTS (SELECT 1 FROM schema_migrations)\") }", false},
		{"past count in runner", migrationRunner, "package database\nfunc migrateFS() { tx.QueryRowContext(ctx, \"SELECT COUNT(*) FROM schema_migrations WHERE version = ?\") }", true},
		{"mutation in runner", migrationRunner, "package database\nfunc migrateFS() { tx.ExecContext(ctx, \"DELETE FROM \" + \"schema_migrations\") }", true},
		{"detection outside runner", "internal/feature/query.go", "package feature\nfunc migrateFS() { tx.QueryRowContext(ctx, \"SELECT EXISTS (SELECT 1 FROM schema_migrations)\") }", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			put(t, root, tc.path, tc.source)
			err := check(root)
			if tc.wantFailure && (err == nil || !strings.Contains(err.Error(), tc.path)) {
				t.Fatalf("expected violation naming %s, got %v", tc.path, err)
			}
			if !tc.wantFailure && err != nil {
				t.Fatalf("unexpected violation: %v", err)
			}
		})
	}
}
