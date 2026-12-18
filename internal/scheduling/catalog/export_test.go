package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	domaincatalog "example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestExportSectionPreservesBookingReferences(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "export-booking@example.com", Password: "long-enough-password", WorkspaceName: "Bookings"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	resources := scheduling.NewService(db, auth)
	resource, err := resources.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resources.SetWorkingHours(ctx, actor, owner.WorkspaceID, resource.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := domaincatalog.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []domaincatalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	booking, err := service.Book(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "bookings-only", []identity.Permission{"bookings:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.AuthenticateAPIToken(ctx, token.Secret, "bookings:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 2)
	if err != nil || count != 1 {
		t.Fatalf("export: count=%d err=%v", count, err)
	}
	if _, _, err := service.ExportSection(ctx, tx, limited, owner.WorkspaceID, 2); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("booking with inaccessible references: %v", err)
	}
	if values, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1); err != nil || count != 1 || values != nil {
		t.Fatalf("record limit: values=%v count=%d err=%v", values, count, err)
	}
	bookings := section["schedulingBookings"].([]exportBooking)
	if len(bookings) != 1 || bookings[0].ID != booking.ID || bookings[0].ResourceID != resource.ID || bookings[0].EntryID != entry.ID {
		t.Fatalf("bookings: %+v", bookings)
	}
}
