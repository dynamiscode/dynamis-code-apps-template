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
	token, err := auth.CreateAPIToken(ctx, actor, "schedule-only", []identity.Permission{"scheduling_resources:read", "workspace:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.AuthenticateAPIToken(ctx, token.Secret, "scheduling_resources:read", identity.AuditContext{})
	if err != nil {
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
	limitedSection, limitedCount, err := service.ExportSection(ctx, tx, limited, owner.WorkspaceID, 2)
	if err != nil || limitedCount != 1 {
		t.Fatalf("limited export: count=%d err=%v", limitedCount, err)
	}
	if _, ok := limitedSection["schedulingWorkingHours"]; ok {
		t.Fatal("export included inaccessible working hours")
	}
	if values, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1); err != nil || count != 1 || values != nil {
		t.Fatalf("record limit: values=%v count=%d err=%v", values, count, err)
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
