package scheduling

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestBookingAndMoveAcrossDaylightSavingTransitions(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "dst@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if err := s.SetTimeZone(ctx, actor, owner.WorkspaceID, "America/New_York"); err != nil {
		t.Fatal(err)
	}
	r, err := s.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetWorkingHours(ctx, actor, owner.WorkspaceID, r.ID, []WorkingHours{{Weekday: 0, Start: "01:30", End: "02:30"}}); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	fall := time.Date(2024, 11, 3, 5, 30, 0, 0, time.UTC)
	if _, err := s.Book(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, fall); !errors.Is(err, ErrOutsideHours) {
		t.Fatalf("booking: %v", err)
	}
	booking, err := s.Book(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, fall.Add((7*24+1)*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MoveBooking(ctx, actor, owner.WorkspaceID, r.ID, booking.ID, fall); !errors.Is(err, ErrOutsideHours) {
		t.Fatalf("move: %v", err)
	}
	if err := s.SetWorkingHours(ctx, actor, owner.WorkspaceID, r.ID, []WorkingHours{{Weekday: 0, Start: "01:30", End: "03:00"}}); err != nil {
		t.Fatal(err)
	}
	spring := time.Date(2024, 3, 10, 6, 30, 0, 0, time.UTC)
	if _, err := s.Book(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, spring); !errors.Is(err, ErrOutsideHours) {
		t.Fatalf("spring booking outside hours: %v", err)
	}
	if err := s.SetWorkingHours(ctx, actor, owner.WorkspaceID, r.ID, []WorkingHours{{Weekday: 0, Start: "01:30", End: "03:30"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Book(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, spring); err != nil {
		t.Fatalf("spring booking within hours: %v", err)
	}
}
