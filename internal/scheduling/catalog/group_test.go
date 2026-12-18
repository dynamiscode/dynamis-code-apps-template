package catalog

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestGroupCapacityAndResourceConflicts(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testGroupCapacityAndResourceConflicts(t, db, config.SQLite)
}

func TestPostgresGroupCapacityAndResourceConflicts(t *testing.T) {
	testGroupCapacityAndResourceConflicts(t, testdb.Postgres(t), config.Postgres)
}

func testGroupCapacityAndResourceConflicts(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "group@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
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
	svc := NewService(db, auth)
	start := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	for _, capacity := range []int{0, 10001} {
		if _, err := svc.CreateGroupSession(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start, capacity); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("capacity %d: %v", capacity, err)
		}
	}
	if _, err := svc.CreateGroupSession(ctx, actor, owner.WorkspaceID, 0, entry.ID, start, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unavailable resource: %v", err)
	}
	session, err := svc.CreateGroupSession(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Book(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start); !errors.Is(err, ErrOverlap) {
		t.Fatalf("single booking conflict: %v", err)
	}
	if _, err := svc.CreateGroupSession(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start, 1); !errors.Is(err, ErrOverlap) {
		t.Fatalf("group conflict: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE catalog_entries SET archived_at = '2026-01-01T00:00:00Z' WHERE id = $1`, entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateGroupSession(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start.Add(4*time.Hour), 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("archived service: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE catalog_entries SET archived_at = NULL WHERE id = $1`, entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Book(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start.Add(4*time.Hour)); err != nil {
		t.Fatalf("archived service left a conflict: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.CreateGroupSession(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, start.Add(5*time.Hour), 10000)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrOverlap) {
			t.Fatalf("concurrent create: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent successful creations = %d", successes)
	}
	if err := svc.MoveBooking(ctx, actor, owner.WorkspaceID, resource.ID, session.ID, start.Add(time.Hour)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("single booking move: %v", err)
	}
	if err := svc.SetGroupCapacity(ctx, actor, owner.WorkspaceID, session.ID, 10000); err != nil {
		t.Fatal(err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES ($1, 'Client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, owner.WorkspaceID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES ($1, $2, $3, 'confirmed')`, owner.WorkspaceID, session.ID, client); err != nil {
		t.Fatal(err)
	}
	var otherSession BookingID
	if err := db.QueryRowContext(ctx, `SELECT booking_id FROM scheduling_group_sessions WHERE workspace_id = $1 AND booking_id <> $2 LIMIT 1`, owner.WorkspaceID, session.ID).Scan(&otherSession); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE scheduling_group_reservations SET courtesy_state = 'held' WHERE workspace_id = $1 AND booking_id = $2 AND client_id = $3`, owner.WorkspaceID, session.ID, client); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state) VALUES ($1, $2, $3, 'confirmed', 'held')`, owner.WorkspaceID, otherSession, client); err == nil {
		t.Fatal("a client held courtesy in two sessions")
	}
	if _, err := db.ExecContext(ctx, `UPDATE scheduling_group_reservations SET courtesy_state = 'released' WHERE workspace_id = $1 AND booking_id = $2 AND client_id = $3`, owner.WorkspaceID, session.ID, client); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state) VALUES ($1, $2, $3, 'confirmed', 'held')`, owner.WorkspaceID, otherSession, client); err != nil {
		t.Fatalf("released courtesy could not be reserved again: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND client_id = $3`, owner.WorkspaceID, otherSession, client); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetGroupCapacity(ctx, actor, owner.WorkspaceID, session.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetGroupCapacity(ctx, actor, owner.WorkspaceID, session.ID, 2); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES ($1, 'Another', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, owner.WorkspaceID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES ($1, $2, $3, 'confirmed')`, owner.WorkspaceID, session.ID, client); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetGroupCapacity(ctx, actor, owner.WorkspaceID, session.ID, 1); !errors.Is(err, ErrCapacityOccupied) {
		t.Fatalf("occupied capacity: %v", err)
	}
	var saved int
	if err := db.QueryRowContext(ctx, `SELECT capacity FROM scheduling_group_sessions WHERE booking_id = $1`, session.ID).Scan(&saved); err != nil || saved != 2 {
		t.Fatalf("saved capacity = %d, %v", saved, err)
	}
	if err := svc.SetGroupCapacity(ctx, actor, owner.WorkspaceID, session.ID, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid capacity: %v", err)
	}
	exportTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, count, err := (GroupExportSource{Service: svc}).ExportSection(ctx, exportTx, actor, owner.WorkspaceID, 100)
	exportTx.Rollback()
	if err != nil || count != 4 {
		t.Fatalf("export count = %d, %v", count, err)
	}
	if len(section["schedulingGroupSessions"].([]exportGroupSession)) != 2 || len(section["schedulingGroupReservations"].([]exportGroupReservation)) != 2 {
		t.Fatalf("export = %+v", section)
	}
	var restricted identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('restricted-group@example.com', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&restricted); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'member', '2026-01-01T00:00:00Z')`, owner.WorkspaceID, restricted); err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"},{"Permission":"catalog_entries:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]`
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1, 'group-restricted', 1, 'Group restricted', '[]', $2)`, owner.WorkspaceID, grants); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'group-restricted' FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, owner.WorkspaceID, restricted); err != nil {
		t.Fatal(err)
	}
	restrictedActor, err := auth.Authorize(ctx, restricted, owner.WorkspaceID, "bookings:read")
	if err != nil {
		t.Fatal(err)
	}
	exportTx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	restrictedSection, _, err := (GroupExportSource{Service: svc}).ExportSection(ctx, exportTx, restrictedActor, owner.WorkspaceID, 100)
	exportTx.Rollback()
	if !errors.Is(err, identity.ErrForbidden) || restrictedSection != nil {
		t.Fatalf("restricted export = %+v, %v", restrictedSection, err)
	}
	var otherWorkspace, otherClient int64
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, locale, created_at) VALUES ('Other', 'en', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES ($1, 'Other client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, otherWorkspace).Scan(&otherClient); err != nil {
		t.Fatal(err)
	}
	var badReservation int64
	if err := db.QueryRowContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES ($1, $2, $3, 'cancelled') RETURNING id`, owner.WorkspaceID, session.ID, otherClient).Scan(&badReservation); err != nil {
		t.Fatal(err)
	}
	exportTx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = (GroupExportSource{Service: svc}).ExportSection(ctx, exportTx, actor, owner.WorkspaceID, 100)
	exportTx.Rollback()
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace reference: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM scheduling_group_reservations WHERE id = $1`, badReservation); err != nil {
		t.Fatal(err)
	}
	for range 1000 {
		if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES ($1, $2, $3, 'cancelled')`, owner.WorkspaceID, session.ID, client); err != nil {
			t.Fatal(err)
		}
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(GroupExportSource{Service: svc})
	partial, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if !errors.Is(err, portability.ErrLimit) || partial != nil {
		t.Fatalf("over-limit export: bytes=%d err=%v", len(partial), err)
	}
}
