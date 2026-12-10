package database

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestSQLiteMergeMigrationPreservesFilesBranch(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	legacy := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	for _, name := range []string{
		"migrations/template_20200101000001_88b68a73-fa0c-4a31-bbb5-fff5b05284b5_foundation.sql", "migrations/template_20200101000002_05f71cc6-db77-4e11-ba44-be76b202d9a5_identity.sql",
		"migrations/template_20200101000003_2d1747ea-cc9a-4827-9954-6ba087ca2f11_items_http.sql", "migrations/template_20200101000004_d5694132-8ab0-411e-935a-9865de186cba_item_events.sql",
		"migrations/template_20200101000005_e7417ac7-d5d8-4d12-a9e7-5df5cca8bbdc_oidc_flow.sql", "migrations/template_20200101000006_3fd3d661-30cc-4e6c-b212-63fecef09ef2_localization.sql",
		"migrations/template_20200101000007_14eb9899-550b-494a-b78f-8a75ef3bd059_account_notifications.sql", "migrations/template_20200101000008_a2d18f72-2409-4be8-a6a6-f2ce6a255369_webhooks.sql",
		"migrations/template_20200101000009_4e9361e2-19f8-41f8-83ed-557b9b4ffdbc_nullable_item_creator.sql", "migrations/template_20200101000010_bda2894a-9683-4334-8589-98c081b54c59_background_jobs.sql",
		"migrations/template_20200101000011_64cb9ffe-0dad-40f2-8c0e-dd09c92d2b85_public_sharing.sql",
		"migrations/template_20200101000012_a27f0a9b-12e0-435f-900b-68a5536c75cc_scim.sql",
		"migrations/template_20200101000013_a79f2e2c-6c2e-432f-ac61-9820bb886777_merge_compat.sql",
		"migrations/template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql",
	} {
		data, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		legacy[name] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(context.Background(), db, config.SQLite, MigrationSource{FS: legacy}); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatal(err)
	}

	for _, table := range []string{"files", "scim_tokens", "scim_users", "scim_groups", "background_jobs"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("table %q count = %d, want 1", table, count)
		}
	}
}

func TestSQLiteMergeMigrationPreservesMFABranch(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	legacy := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	for _, name := range []string{
		"migrations/template_20200101000001_88b68a73-fa0c-4a31-bbb5-fff5b05284b5_foundation.sql", "migrations/template_20200101000002_05f71cc6-db77-4e11-ba44-be76b202d9a5_identity.sql",
		"migrations/template_20200101000003_2d1747ea-cc9a-4827-9954-6ba087ca2f11_items_http.sql", "migrations/template_20200101000004_d5694132-8ab0-411e-935a-9865de186cba_item_events.sql",
		"migrations/template_20200101000005_e7417ac7-d5d8-4d12-a9e7-5df5cca8bbdc_oidc_flow.sql", "migrations/template_20200101000006_3fd3d661-30cc-4e6c-b212-63fecef09ef2_localization.sql",
		"migrations/template_20200101000007_14eb9899-550b-494a-b78f-8a75ef3bd059_account_notifications.sql", "migrations/template_20200101000008_a2d18f72-2409-4be8-a6a6-f2ce6a255369_webhooks.sql",
		"migrations/template_20200101000009_4e9361e2-19f8-41f8-83ed-557b9b4ffdbc_nullable_item_creator.sql", "migrations/template_20200101000010_bda2894a-9683-4334-8589-98c081b54c59_background_jobs.sql",
		"migrations/template_20200101000011_64cb9ffe-0dad-40f2-8c0e-dd09c92d2b85_public_sharing.sql",
	} {
		data, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		legacy[name] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(context.Background(), db, config.SQLite, MigrationSource{FS: legacy}); err != nil {
		t.Fatal(err)
	}
	mfa, err := fs.ReadFile(migrationFiles, "migrations/template_20200101000015_f261a48f-78bd-449b-921a-5588ee0a4ecc_mfa.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(renderMigration(string(mfa), config.SQLite)); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatal(err)
	}

	for _, table := range []string{"mfa_challenges", "scim_tokens", "scim_users", "scim_groups", "files"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("table %q count = %d, want 1", table, count)
		}
	}
}
