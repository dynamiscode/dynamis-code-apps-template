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
	base, first := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}, fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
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
		if version < 85 {
			base[path] = &fstest.MapFile{Data: data}
		}
		first[path] = &fstest.MapFile{Data: data}
	}
	if err := migrateFS(ctx, db, driver, base); err != nil {
		t.Fatal(err)
	}
	var workspace int64
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Upgrade', '2026') RETURNING id`).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7)`), workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO workspace_email_settings (workspace_id, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, created_at, updated_at) VALUES (?, 'sender@example.com', 'Legacy sender', 'smtp.example.com', 587, 'legacy-user', 'sealed-legacy-secret', 1, '2026', '2026')`), workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, 'legacy-key', 'file.txt', 5, 'ready', '2026', '2026')`), workspace); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"pending", "failed"} {
		if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, ?, 'legacy-upload', 9, ?, '2026', '2026')`), workspace, "legacy-"+status, status); err != nil {
			t.Fatal(err)
		}
	}
	var user, child, member, invitation, proposal int64
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('upgrade@example.com', '2026') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Managed child', '2026') RETURNING id`).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, Rebind(driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', '2026') RETURNING id`), workspace, user).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, grants, grants_revision, created_at) VALUES (?, ?, '{"limits":{"exercise":true,"delegate":false}}', 3, '2026')`), child, workspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, Rebind(driver, `INSERT INTO managed_workspace_grant_proposals (workspace_id, managing_workspace_id, proposed_by_user_id, proposer_member_id, proposer_role_revision, grants, grants_revision, authority_snapshot, created_at) VALUES (?, ?, ?, ?, 0, '{"limits":{"exercise":true,"delegate":true}}', 3, 'legacy-authority', '2026-05-01T00:00:00Z') RETURNING id`), child, workspace, user, member).Scan(&proposal); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, Rebind(driver, `INSERT INTO managed_workspace_invitations (managing_workspace_id, invited_by_user_id, email, secret_hash, created_at, expires_at) VALUES (?, ?, 'recipient@example.com', 'hash', '2026', '2030') RETURNING id`), workspace, user).Scan(&invitation); err != nil {
		t.Fatal(err)
	}
	if err := migrateFS(ctx, db, driver, first); err != nil {
		t.Fatal(err)
	}
	if presetsFirst {
		if _, err := db.ExecContext(ctx, Rebind(driver, `INSERT INTO management_presets (workspace_id, name, controls) VALUES (?, 'Preserved', '{"memberships":{"action":"set","value":7}}')`), workspace); err != nil {
			t.Fatal(err)
		}
		// The offer is created after the preset schema exists, while its invitation predates both features.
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
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT COUNT(*) FROM files WHERE workspace_id = ? AND object_key = 'legacy-key' AND original_name = 'file.txt' AND status = 'ready' AND size = 5`), workspace).Scan(&files); err != nil || files != 1 {
		t.Fatalf("preserved file: %d %v", files, err)
	}
	var owners int
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT COUNT(*) FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.id = ? AND m.workspace_id = ? AND m.role = 'owner' AND u.email = 'upgrade@example.com'`), member, workspace).Scan(&owners); err != nil || owners != 1 {
		t.Fatalf("legacy owner: %d %v", owners, err)
	}
	var membership int64
	var retained sql.NullInt64
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT membership_limit, retained_file_bytes_limit FROM managed_workspace_limits WHERE workspace_id = ?`), workspace).Scan(&membership, &retained); err != nil || membership != 7 || retained.Valid {
		t.Fatalf("preserved limits: %d %+v %v", membership, retained, err)
	}
	var uncertain int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE object_key IN ('legacy-key', 'legacy-pending', 'legacy-failed') AND accounting_uncertain = 1`).Scan(&uncertain); err != nil || uncertain != 3 {
		t.Fatalf("legacy file quarantine: %d %v", uncertain, err)
	}
	var revision int
	var grants, proposed, authority string
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT r.grants_revision, r.grants, p.grants, p.authority_snapshot FROM managed_workspace_relationships r JOIN managed_workspace_grant_proposals p ON p.workspace_id = r.workspace_id WHERE r.workspace_id = ? AND p.id = ? AND p.resolved_at IS NULL`), child, proposal).Scan(&revision, &grants, &proposed, &authority); err != nil || revision != 3 || grants != `{"limits":{"exercise":true,"delegate":false}}` || proposed != `{"limits":{"exercise":true,"delegate":true}}` || authority != "legacy-authority" {
		t.Fatalf("legacy management proposal: revision=%d grants=%q proposed=%q authority=%q err=%v", revision, grants, proposed, authority, err)
	}
	var invitations int
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT COUNT(*) FROM managed_workspace_invitations WHERE id = ? AND email = 'recipient@example.com' AND secret_hash = 'hash'`), invitation).Scan(&invitations); err != nil || invitations != 1 {
		t.Fatalf("legacy invitation: %d %v", invitations, err)
	}
	var connections int
	if err := db.QueryRowContext(ctx, Rebind(driver, `SELECT COUNT(*) FROM workspace_email_settings WHERE workspace_id = ? AND provider = 'smtp' AND sender_address = 'sender@example.com' AND encrypted_password = 'sealed-legacy-secret' AND secret_key_version = 1`), workspace).Scan(&connections); err != nil || connections != 1 {
		t.Fatalf("legacy encrypted email connection: %d %v", connections, err)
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
