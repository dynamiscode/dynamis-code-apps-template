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

func TestSchedulingFollowsCatalogRestriction(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scheduling-feature@example.com", Password: "long-enough-password", WorkspaceName: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	var manager identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Manager', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, owner.WorkspaceID, manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'clients')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	r, err := s.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatalf("scheduling with clients restricted: %v", err)
	}
	if _, _, err := s.List(ctx, actor, owner.WorkspaceID); err != nil {
		t.Fatalf("list with clients restricted: %v", err)
	}
	if err := s.SetWorkingHours(ctx, actor, owner.WorkspaceID, r.ID, []WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	booking, err := s.Book(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, start)
	if err != nil {
		t.Fatalf("booking with clients restricted: %v", err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.FeatureAvailableInTx(ctx, tx, owner.WorkspaceID, "catalog"); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := s.Create(ctx, actor, owner.WorkspaceID, "Racing room", nil)
		result <- err
	}()
	if _, err := tx.ExecContext(ctx, `INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'catalog')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("create racing catalog restriction: %v", err)
	}
	if _, _, err := s.List(ctx, actor, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("restricted list: %v", err)
	}
	if err := s.SetWorkingHours(ctx, actor, owner.WorkspaceID, r.ID, nil); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("restricted hours: %v", err)
	}
	if _, err := s.Book(ctx, actor, owner.WorkspaceID, r.ID, entry.ID, start.Add(time.Hour)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("restricted booking: %v", err)
	}
	if err := s.MoveBooking(ctx, actor, owner.WorkspaceID, r.ID, booking.ID, start.Add(time.Hour)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("restricted move: %v", err)
	}
	if err := s.SetBookingStatus(ctx, actor, owner.WorkspaceID, r.ID, booking.ID, BookingCancelled); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("restricted status: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM scheduling_resources WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("resources after restriction: %d, %v", count, err)
	}
}
