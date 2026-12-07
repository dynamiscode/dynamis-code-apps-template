package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestPresetFileMigrationOrdering(t *testing.T) {
	for _, presetsFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("presets-first-%t", presetsFirst), func(t *testing.T) {
			db, err := Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "upgrade.db"), MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			testPresetFileMigrationOrdering(t, db, config.SQLite, presetsFirst)
		})
	}
}

func TestPostgresPresetFileMigrationOrdering(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	for _, presetsFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("presets-first-%t", presetsFirst), func(t *testing.T) {
			db, err := Open(context.Background(), config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			schema := fmt.Sprintf("preset_upgrade_%d", time.Now().UnixNano())
			if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := db.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
					t.Errorf("remove test schema: %v", err)
				}
			}()
			if _, err := db.Exec(`SET search_path TO ` + schema); err != nil {
				t.Fatal(err)
			}
			testPresetFileMigrationOrdering(t, db, config.Postgres, presetsFirst)
		})
	}
}

func testPresetFileMigrationOrdering(t *testing.T, db *sql.DB, driver config.DatabaseDriver, presetsFirst bool) {
	t.Helper()
	ctx := context.Background()
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	first := fstest.MapFS{}
	for _, entry := range entries {
		version, err := strconv.Atoi(entry.Name()[:6])
		if err != nil {
			t.Fatal(err)
		}
		if presetsFirst && (version >= 85 && version <= 89 || version >= 94 && version <= 95) || !presetsFirst && version >= 90 && version <= 93 {
			continue
		}
		path := "migrations/" + entry.Name()
		data, err := fs.ReadFile(migrationFiles, path)
		if err != nil {
			t.Fatal(err)
		}
		first[path] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, first); err != nil {
		t.Fatal(err)
	}
	var workspace int64
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Upgrade', '2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7)`), workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, 'legacy-key', 'file.txt', 5, 'ready', '2026', '2026')`), workspace); err != nil {
		t.Fatal(err)
	}
	if presetsFirst {
		if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO management_presets (workspace_id, name, controls) VALUES (?, 'Preserved', '{"memberships":{"action":"set","value":7}}')`), workspace); err != nil {
			t.Fatal(err)
		}
		var user, invitation int64
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('upgrade@example.com', '2026') RETURNING id`).Scan(&user); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, Rebind(driver, `INSERT INTO managed_workspace_invitations (managing_workspace_id, invited_by_user_id, email, secret_hash, created_at, expires_at) VALUES (?, ?, 'recipient@example.com', 'hash', '2026', '2030') RETURNING id`), workspace, user).Scan(&invitation); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO management_preset_invitation_offers (invitation_id, controls, connection_snapshot) VALUES (?, '{"memberships":{"action":"set","value":7}}', 'sealed-snapshot')`), invitation); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	var versions, files int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version BETWEEN 85 AND 95`).Scan(&versions); err != nil || versions != 11 {
		t.Fatalf("applied migration versions: %d %v", versions, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE object_key = 'legacy-key' AND size = 5`).Scan(&files); err != nil || files != 1 {
		t.Fatalf("preserved file: %d %v", files, err)
	}
	var membership int64
	var retained sql.NullInt64
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT membership_limit, retained_file_bytes_limit FROM managed_workspace_limits WHERE workspace_id = ?`), workspace).Scan(&membership, &retained); err != nil || membership != 7 || retained.Valid {
		t.Fatalf("preserved limits: %d %+v %v", membership, retained, err)
	}
	if presetsFirst {
		var presets int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM management_presets WHERE name = 'Preserved' AND controls = '{"memberships":{"action":"set","value":7}}'`).Scan(&presets); err != nil || presets != 1 {
			t.Fatalf("preserved preset: %d %v", presets, err)
		}
		var offers int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM management_preset_invitation_offers WHERE controls = '{"memberships":{"action":"set","value":7}}' AND connection_snapshot = 'sealed-snapshot'`).Scan(&offers); err != nil || offers != 1 {
			t.Fatalf("preserved invitation snapshot: %d %v", offers, err)
		}
	} else if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO management_presets (workspace_id, name, controls) VALUES (?, 'Available', '{}')`), workspace); err != nil {
		t.Fatal(err)
	}
}
