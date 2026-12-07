package catalog

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestRestrictedCatalogPreservesOwnerDeletion(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "catalog-feature@example.com", Password: "long-enough-password", WorkspaceName: "Parent"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.CreateWorkspace(ctx, parent, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, owner.WorkspaceID, "2026-01-01T00:00:00Z", `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth, nil)
	entry, err := s.Create(ctx, actor, child, "Existing", nil, testPrices())
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, parent, child, "catalog", true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, actor, child, "Denied", nil, testPrices()); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("create: %v", err)
	}
	if err := s.Update(ctx, actor, child, entry.ID, "Denied", nil, entry.Revision); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("update: %v", err)
	}
	if err := s.SetArchived(ctx, actor, child, entry.ID, true); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("archive: %v", err)
	}
	if _, err := s.AddPrice(ctx, actor, child, entry.ID.String(), testPrices()[0]); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("add price: %v", err)
	}
	if err := s.Delete(ctx, actor, child, entry.ID); err != nil {
		t.Fatalf("owner deletion: %v", err)
	}
}
