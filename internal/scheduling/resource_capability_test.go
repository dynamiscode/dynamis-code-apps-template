package scheduling

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestResourceCRUDDoesNotRequireCatalog(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scheduling-core@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	var manager identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Manager', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, owner.WorkspaceID, manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'catalog')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	resource, err := service.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatalf("create resource with Catalog omitted: %v", err)
	}
	if err := service.SetWorkingHours(ctx, actor, owner.WorkspaceID, resource.ID, []WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatalf("set working hours with Catalog omitted: %v", err)
	}
	resources, _, err := service.List(ctx, actor, owner.WorkspaceID)
	if err != nil || len(resources) != 1 || resources[0].ID != resource.ID || len(resources[0].WorkingHours) != 1 {
		t.Fatalf("list resource with Catalog omitted: %+v, %v", resources, err)
	}
}
