package catalog

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestExportSectionIncludesArchivedPricesAndEnforcesLimit(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth, nil)
	entry, err := service.Create(ctx, actor, owner.WorkspaceID, "Visit", nil, testPrices())
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetArchived(ctx, actor, owner.WorkspaceID, entry.ID, true); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 3)
	if err != nil || count != 2 {
		t.Fatalf("export count=%d err=%v", count, err)
	}
	entries := section["catalogEntries"].([]Entry)
	if len(entries) != 1 || !entries[0].Archived || entries[0].ID != entry.ID || len(entries[0].Prices) != 1 || entries[0].Prices[0].ID != entry.Prices[0].ID {
		t.Fatalf("exported entries: %+v", entries)
	}
	_, count, err = service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 2)
	if err != nil || count != 2 {
		t.Fatalf("bounded export count=%d err=%v", count, err)
	}
	if _, _, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID+1, 3); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace: %v", err)
	}
}
