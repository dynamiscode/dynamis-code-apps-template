package portability

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestOwnerExportsRestrictedFeatureData(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "feature-export@example.com", Password: "secure-password-for-test", WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var child identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, child, owner.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, owner.WorkspaceID, now, `{"features":{"exercise":true}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Retained stage', 'open', 1)`, child); err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, child, identity.WorkspaceExport)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, manager, child, "clients", true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, 100, 1024*1024, nil)
	encoded, err := service.Export(ctx, actor, child, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var result Export
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.EngagementStages) != 1 || result.EngagementStages[0].Name != "Retained stage" {
		t.Fatalf("restricted feature omitted from owner export: %+v", result.EngagementStages)
	}
}
