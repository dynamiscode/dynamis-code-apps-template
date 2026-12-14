package catalog

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	catalogmodel "example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestNextBookingFiltersAndUsesActualInstant(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	checkNextBookingFiltersAndUsesActualInstant(t, db, config.SQLite)
}

func TestPostgresNextBookingFiltersAndUsesActualInstant(t *testing.T) {
	checkNextBookingFiltersAndUsesActualInstant(t, testdb.Postgres(t), config.Postgres)
}

func checkNextBookingFiltersAndUsesActualInstant(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "next-booking@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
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
	if err := resources.SetTimeZone(ctx, actor, owner.WorkspaceID, "America/New_York"); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalogmodel.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []catalogmodel.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ start, status string }{
		{"2026-11-01T05:45:00.000000000Z", "booked"},
		{"2026-11-01T06:20:00.000000000Z", "cancelled"},
		{"2026-11-01T06:30:00.000000000Z", "booked"},
		{"2026-11-01T07:30:00.000000000Z", "booked"},
	} {
		_, err = db.ExecContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES ($1,$2,$3,$4,$4,$5)`, owner.WorkspaceID, resource.ID, entry.ID, row.start, row.status)
		if err != nil {
			t.Fatal(err)
		}
	}
	service := NewService(db, auth)
	now := time.Date(2026, 11, 1, 6, 10, 0, 0, time.UTC)
	booking, err := service.NextBooking(ctx, actor, owner.WorkspaceID, now)
	if err != nil || booking == nil {
		t.Fatalf("next booking: %+v, %v", booking, err)
	}
	if booking.Start.Format(time.RFC3339) != "2026-11-01T01:30:00-05:00" || booking.EntryName != "Visit" || booking.ResourceName != "Room" {
		t.Fatalf("unexpected next booking: %+v", booking)
	}
	for _, tc := range []struct {
		name string
		now  time.Time
		want string
	}{
		{"start instant", time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC), "2026-11-01T01:30:00-05:00"},
		{"later in start minute", time.Date(2026, 11, 1, 6, 30, 50, 0, time.UTC), "2026-11-01T01:30:00-05:00"},
		{"after start minute", time.Date(2026, 11, 1, 6, 31, 0, 0, time.UTC), "2026-11-01T02:30:00-05:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := service.NextBooking(ctx, actor, owner.WorkspaceID, tc.now)
			if err != nil || got == nil {
				t.Fatalf("next booking: %+v, %v", got, err)
			}
			if got.Start.Format(time.RFC3339) != tc.want {
				t.Fatalf("got %s, want %s", got.Start.Format(time.RFC3339), tc.want)
			}
		})
	}
	if _, err := service.NextBooking(ctx, actor, owner.WorkspaceID+1000, now); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace lookup: %v", err)
	}
	booking, err = service.NextBooking(ctx, actor, owner.WorkspaceID, now.Add(2*time.Hour))
	if err != nil || booking != nil {
		t.Fatalf("expected no booking: %+v, %v", booking, err)
	}
}
