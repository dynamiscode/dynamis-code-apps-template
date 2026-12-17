package scheduling

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestExportSectionPreservesResourcesAndHours(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "export-schedule@example.com", Password: "long-enough-password", WorkspaceName: "Schedule"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	resource, err := service.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetWorkingHours(ctx, actor, owner.WorkspaceID, resource.ID, []WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 2)
	if err != nil || count != 2 {
		t.Fatalf("export: count=%d err=%v", count, err)
	}
	hours := section["schedulingWorkingHours"].([]exportHours)
	if len(hours) != 1 || hours[0].ResourceID != resource.ID || hours[0].Start != "09:00" {
		t.Fatalf("hours: %+v", hours)
	}
	_, _, err = service.ExportSection(ctx, tx, actor, identity.WorkspaceID(999999), 2)
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace export: %v", err)
	}
}
