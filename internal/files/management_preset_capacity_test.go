package files

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestManagementPresetRetainedBytesEnforcesUploads(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	root, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var target identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Child', ?) RETURNING id`, now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, target, root.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, root.WorkspaceID, now, `{"limits":{"exercise":true,"delegate":true}}`); err != nil {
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
	service := NewService(db, config.SQLite, auth, store, 20, 20, 0, "")
	if _, err := service.Upload(ctx, owner, target, "within.txt", strings.NewReader("four"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, owner, target, "blocked.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("upload beyond preset limit: %v", err)
	}
	apply(identity.ManagementPresetControls{RetainedBytes: &identity.PresetLimit{Action: identity.PresetReset}})
	if _, err := service.Upload(ctx, owner, target, "after-reset.txt", strings.NewReader("x"), identity.AuditContext{}); err != nil {
		t.Fatalf("upload after reset: %v", err)
	}
}
