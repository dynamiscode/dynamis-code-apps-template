package catalog

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestGranularCatalogPermissions(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "catalog-owner@example.com", Password: "long-enough-password", WorkspaceName: "Catalog"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth, nil)
	entry, err := service.Create(ctx, ownerActor, owner.WorkspaceID, "Visit", nil, testPrices())
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('catalog-member@example.com', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	role := identity.WorkspaceRoleID("catalog-test")
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, ?, 1, 'Catalog test', '[]', ?)`, owner.WorkspaceID, role, `[{"Permission":"catalog_entries:read"},{"Permission":"prices:create"}]`); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, ownerActor, user, identity.Member, identity.AuditContext{}, role); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, user, owner.WorkspaceID, "catalog_entries:read")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := service.List(ctx, actor, owner.WorkspaceID, false)
	if err != nil || len(entries) != 1 || len(entries[0].Prices) != 0 {
		t.Fatalf("hidden prices: %+v, %v", entries, err)
	}
	_, err = service.AddPrice(ctx, actor, owner.WorkspaceID, entry.ID.String(), PriceOption{Mode: "manual", Currency: "USD", Variant: "Extra"})
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("missing currency read: %v", err)
	}
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = ?`, `[{"Permission":"catalog_entries:read"},{"Permission":"prices:create"},{"Permission":"currencies:read"}]`, owner.WorkspaceID, role); err != nil {
		t.Fatal(err)
	}
	price, err := service.AddPrice(ctx, actor, owner.WorkspaceID, entry.ID.String(), PriceOption{Mode: "manual", Currency: "USD", Variant: "Extra"})
	if err != nil || price.ID != 0 {
		t.Fatalf("write-only price: %+v, %v", price, err)
	}
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = '[]' WHERE workspace_id = ? AND id = ?`, owner.WorkspaceID, role); err != nil {
		t.Fatal(err)
	}
	if _, err := service.List(ctx, actor, owner.WorkspaceID, false); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked read: %v", err)
	}
}
