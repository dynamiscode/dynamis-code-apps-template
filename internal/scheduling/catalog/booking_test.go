package catalog

import (
	"context"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestBookingUsesCatalogAndCoreScheduling(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "catalog-booking@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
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
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	booking, err := NewService(db, auth).Book(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start)
	if err != nil || !booking.End.Equal(start.Add(time.Hour)) {
		t.Fatalf("book: %+v, %v", booking, err)
	}
	bookings, zone, err := NewService(db, auth).Schedule(ctx, actor, owner.WorkspaceID, resource.ID)
	if err != nil || zone != "UTC" || len(bookings) != 1 || bookings[0].ID != booking.ID || bookings[0].EntryName != "Visit" {
		t.Fatalf("schedule: %+v, %q, %v", bookings, zone, err)
	}
}
