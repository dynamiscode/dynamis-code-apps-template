package files

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestManagementPresetRetainedBytesEnforcesUploads(t *testing.T) {
	testManagementPresetRetainedBytesEnforcesUploads(t, openTestDB(t), config.SQLite)
}

func TestPostgresManagementPresetRetainedBytesEnforcesUploads(t *testing.T) {
	testManagementPresetRetainedBytesEnforcesUploads(t, testdb.Postgres(t), config.Postgres)
}

func testManagementPresetRetainedBytesEnforcesUploads(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	root, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var target identity.WorkspaceID
	if err := db.QueryRow(database.Rebind(driver, `INSERT INTO workspaces (name, created_at) VALUES ('Child', ?) RETURNING id`), now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(database.Rebind(driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`), target, root.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(database.Rebind(driver, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`), target, root.WorkspaceID, now, `{"limits":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, root.UserID, root.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, root.UserID, target, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(controls identity.ManagementPresetControls) {
		t.Helper()
		preview, err := auth.PreviewManagementPreset(ctx, manager, target, controls)
		if err != nil {
			t.Fatal(err)
		}
		proposal, err := auth.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, identity.AuditContext{})
		if err != nil || proposal != nil {
			t.Fatalf("apply: %+v %v", proposal, err)
		}
	}
	apply(identity.ManagementPresetControls{RetainedBytes: &identity.PresetLimit{Action: identity.PresetSet, Value: 4}})
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, driver, auth, store, 20, 20, 0, "")
	if _, err := service.Upload(ctx, owner, target, "within.txt", strings.NewReader("four"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, owner, target, "blocked.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("upload beyond preset limit: %v", err)
	}
	if _, err := db.Exec(database.Rebind(driver, `INSERT INTO managed_workspace_limits (workspace_id, retained_file_bytes_limit) VALUES (?, 4)`), root.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	apply(identity.ManagementPresetControls{RetainedBytes: &identity.PresetLimit{Action: identity.PresetReset}})
	if _, err := service.Upload(ctx, owner, target, "ancestor-blocked.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("reset bypassed ancestor ceiling: %v", err)
	}
	if _, err := db.Exec(database.Rebind(driver, `DELETE FROM managed_workspace_limits WHERE workspace_id = ?`), root.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, owner, target, "after-reset.txt", strings.NewReader("x"), identity.AuditContext{}); err != nil {
		t.Fatalf("upload after reset: %v", err)
	}
}
