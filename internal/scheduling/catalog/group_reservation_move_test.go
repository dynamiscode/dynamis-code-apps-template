package catalog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestGroupReservationMoveSQLite(t *testing.T) { testGroupReservationMove(t, newCourtesySQLite(t)) }
func TestGroupReservationMovePostgres(t *testing.T) {
	testGroupReservationMove(t, newCourtesyPostgres(t))
}

func testGroupReservationMove(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionA, f.client.ID, false, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing request key: %v", err)
	}
	reservation := f.reserve(t, f.sessionA, f.client.ID, "create-move")
	id := mustReservationID(t, reservation.ID)
	if err := f.svc.SetGroupCapacity(ctx, f.owner, f.workspace, f.sessionB, 1); err != nil {
		t.Fatal(err)
	}
	other, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionB, f.other.ID, false, "other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.MoveGroupReservation(ctx, f.owner, f.workspace, f.sessionA, f.sessionB, id, "move"); !errors.Is(err, ErrSessionFull) {
		t.Fatalf("full target: %v", err)
	}
	if _, err := f.svc.CustomerMove(ctx, f.customer, f.workspace, f.sessionB, f.sessionA, mustReservationID(t, other.ID), "other-move"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other client: %v", err)
	}
	if _, err := f.svc.CancelGroupReservation(ctx, f.owner, f.workspace, f.sessionB, mustReservationID(t, other.ID), "cancel-other"); err != nil {
		t.Fatal(err)
	}
	moved, err := f.svc.CustomerMove(ctx, f.customer, f.workspace, f.sessionA, f.sessionB, id, "move")
	if err != nil || moved.ID != reservation.ID || moved.CourtesyState != "held" {
		t.Fatalf("move: %+v %v", moved, err)
	}
	if replay, err := f.svc.CustomerMove(ctx, f.customer, f.workspace, f.sessionA, f.sessionB, id, "move"); err != nil || replay.ID != reservation.ID {
		t.Fatalf("move retry: %+v %v", replay, err)
	}
	if replay, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionA, f.client.ID, true, "create-move"); err != nil || replay.ID != reservation.ID {
		t.Fatalf("create retry after move: %+v %v", replay, err)
	}
	if _, err := f.svc.CustomerMove(ctx, f.customer, f.workspace, f.sessionB, f.sessionA, id, "move"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("key conflict: %v", err)
	}
	status, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID)
	if err != nil || status.BookingID != f.sessionB.String() || status.ReservationID != reservation.ID {
		t.Fatalf("courtesy after move: %+v %v", status, err)
	}
	if _, err := f.svc.CustomerMove(ctx, f.secondUser, f.workspace, f.sessionB, f.sessionA, id, "unauthorized"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unlinked customer: %v", err)
	}
	f.svc.now = func() time.Time { return time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC) }
	if _, err := f.svc.CustomerMove(ctx, f.customer, f.workspace, f.sessionB, f.sessionA, id, "late"); !errors.Is(err, ErrCancelTooLate) {
		t.Fatalf("started original: %v", err)
	}
	if err := f.clients.RevokeCustomerGrant(ctx, f.owner, f.workspace, f.client.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CustomerMove(ctx, f.customer, f.workspace, f.sessionA, f.sessionB, id, "move"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked customer retry: %v", err)
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, _, err := (GroupExportSource{Service: f.svc}).ExportSection(ctx, tx, f.owner, f.workspace, 100)
	_ = tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	moves := section["schedulingReservationMoves"].([]exportGroupReservationMove)
	if len(moves) != 1 || moves[0].ReservationID != reservation.ID || moves[0].FromBookingID != f.sessionA || moves[0].ToBookingID != f.sessionB {
		t.Fatalf("move export: %+v", moves)
	}
}

func TestGroupReservationExportLimitSQLite(t *testing.T) {
	testGroupReservationExportLimit(t, newCourtesySQLite(t), config.SQLite)
}

func TestGroupReservationExportLimitPostgres(t *testing.T) {
	testGroupReservationExportLimit(t, newCourtesyPostgres(t), config.Postgres)
}

func testGroupReservationExportLimit(t *testing.T, f *courtesyFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	reservation := f.reserve(t, f.sessionA, f.client.ID, "export-limit")
	exporter := portability.NewService(f.db, driver, f.auth, 1000, 4<<20, nil)
	exporter.AddSource(GroupExportSource{Service: f.svc})
	if _, err := exporter.Export(ctx, f.owner, f.workspace, identity.AuditContext{}); err != nil {
		t.Fatalf("initial group export: %v", err)
	}
	id := mustReservationID(t, reservation.ID)
	_, err := f.db.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 1001)
		INSERT INTO scheduling_reservation_moves (workspace_id, reservation_id, from_booking_id, to_booking_id, created_at)
		SELECT $1, $2, $3, $4, '2026-10-01T12:00:00Z' FROM n`, f.workspace, id, f.sessionA, f.sessionB)
	if err != nil {
		t.Fatal(err)
	}
	if partial, err := exporter.Export(ctx, f.owner, f.workspace, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || partial != nil {
		t.Fatalf("oversized group history returned %d bytes, error %v", len(partial), err)
	}
}

func TestGroupReservationCapacityRaceSQLite(t *testing.T) {
	testGroupReservationCapacityRace(t, newCourtesySQLite(t))
}
func TestGroupReservationCapacityRacePostgres(t *testing.T) {
	testGroupReservationCapacityRace(t, newCourtesyPostgres(t))
}

func testGroupReservationCapacityRace(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	if err := f.svc.SetGroupCapacity(ctx, f.owner, f.workspace, f.sessionA, 1); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, client := range []struct {
		id  int64
		key string
	}{{int64(f.client.ID), "race-one"}, {int64(f.other.ID), "race-two"}} {
		wg.Add(1)
		go func(clientID int64, key string) {
			defer wg.Done()
			<-start
			_, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionA, clients.ClientID(clientID), false, key)
			results <- err
		}(client.id, client.key)
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrSessionFull) {
			t.Fatalf("reserve race: %v", err)
		}
	}
	if success != 1 {
		t.Fatalf("confirmed %d, want one", success)
	}
	if err := f.svc.SetGroupCapacity(ctx, f.owner, f.workspace, f.sessionA, 2); err != nil {
		t.Fatal(err)
	}
	var booked clients.ClientID
	if err := f.db.QueryRowContext(ctx, `SELECT client_id FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND status = 'confirmed'`, f.workspace, f.sessionA).Scan(&booked); err != nil {
		t.Fatal(err)
	}
	remaining := f.client.ID
	if booked == remaining {
		remaining = f.other.ID
	}
	start = make(chan struct{})
	results = make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionA, remaining, false, "capacity-race")
		results <- err
	}()
	go func() {
		defer wg.Done()
		<-start
		results <- f.svc.SetGroupCapacity(ctx, f.owner, f.workspace, f.sessionA, 1)
	}()
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil && !errors.Is(err, ErrSessionFull) && !errors.Is(err, ErrCapacityOccupied) {
			t.Fatalf("capacity race: %v", err)
		}
	}
	var count, capacity int
	if err := f.db.QueryRowContext(ctx, `SELECT g.capacity, (SELECT COUNT(*) FROM scheduling_group_reservations r WHERE r.workspace_id = g.workspace_id AND r.booking_id = g.booking_id AND r.status = 'confirmed') FROM scheduling_group_sessions g WHERE g.workspace_id = $1 AND g.booking_id = $2`, f.workspace, f.sessionA).Scan(&capacity, &count); err != nil {
		t.Fatal(err)
	}
	if count > capacity {
		t.Fatalf("occupancy %d exceeds capacity %d", count, capacity)
	}
}
