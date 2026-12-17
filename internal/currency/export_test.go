package currency

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestExportSectionIncludesImplicitCurrency(t *testing.T) {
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
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	service := NewService(db, auth)
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 2)
	if err != nil || count != 1 {
		t.Fatalf("export count=%d err=%v", count, err)
	}
	currencies := section["currencies"].([]exportCurrency)
	if len(currencies) != 1 || currencies[0] != (exportCurrency{Code: "USD", Decimals: 2, Default: true}) {
		t.Fatalf("currencies: %+v", currencies)
	}
	if _, _, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID+1, 2); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace: %v", err)
	}
}
