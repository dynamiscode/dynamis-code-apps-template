package backup_test

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/backup"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestMigrationCrossPackageSmoke(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(dir, "source.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	}
	db, err := database.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatalf("migrate fresh database: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES (?, ?)`, "smoke workspace", "2026-01-01"); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	backupPath := filepath.Join(dir, "backup.db")
	if _, err := backup.Create(ctx, db, cfg, backupPath, now); err != nil {
		t.Fatalf("create backup: %v", err)
	}
	restoredPath := filepath.Join(dir, "restored.db")
	if err := backup.Restore(ctx, cfg, backupPath, restoredPath, now, time.Hour); err != nil {
		t.Fatalf("restore migrated database: %v", err)
	}
	restored, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: restoredPath, MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var name string
	if err := restored.QueryRowContext(ctx, `SELECT name FROM workspaces WHERE name = ?`, "smoke workspace").Scan(&name); err != nil || name != "smoke workspace" {
		t.Fatalf("restored workspace = %q, error = %v", name, err)
	}
	service, err := identity.NewService(restored, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	features, err := service.InstalledManagedFeatures(ctx)
	if err != nil {
		t.Fatalf("detect installed features: %v", err)
	}
	var want []string
	filesInstalled := false
	for _, feature := range []struct{ name, suffix string }{
		{"clients", "clients"},
		{"catalog", "catalog"},
		{"transactions", "transactions"},
		{"finance", "finance_accounts"},
		{"inventory", "inventory"},
		{"files", "files"},
	} {
		matches, err := filepath.Glob(filepath.Join("..", "database", "migrations", "template_*_"+feature.suffix+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			want = append(want, feature.name)
			filesInstalled = filesInstalled || feature.name == "files"
		}
	}
	for _, required := range []string{"clients", "catalog", "transactions", "finance", "inventory"} {
		if !slices.Contains(features, required) {
			t.Fatalf("installed features = %v, missing required capability %q", features, required)
		}
	}
	for _, table := range []string{"review_cases", "scheduling_group_sessions", "finance_accounts", "inventory_stock"} {
		var count int
		if err := restored.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
			t.Fatalf("restored capability table %s: %v", table, err)
		}
	}
	if !reflect.DeepEqual(features, want) {
		t.Fatalf("installed features = %v, want %v", features, want)
	}

	if filesInstalled {
		if _, err := restored.ExecContext(ctx, `DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = ?`, database.MigrationFilesID); err != nil {
			t.Fatal(err)
		}
		features, err = service.InstalledManagedFeatures(ctx)
		if err != nil {
			t.Fatalf("detect features without files: %v", err)
		}
		want = want[:len(want)-1]
		if len(want) == 0 {
			want = nil
		}
		if !reflect.DeepEqual(features, want) {
			t.Fatalf("installed features without files = %v, want %v", features, want)
		}
	}
}
