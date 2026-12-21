package catalog

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func createMoveResource(t *testing.T, f *courtesyFixture, name string) ResourceID {
	t.Helper()
	ctx := context.Background()
	resources := scheduling.NewService(f.db, f.auth)
	resource, err := resources.Create(ctx, f.owner, f.workspace, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resources.SetWorkingHours(ctx, f.owner, f.workspace, resource.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	return resource.ID
}

func sessionVersion(t *testing.T, f *courtesyFixture, resource ResourceID, booking BookingID) int64 {
	t.Helper()
	sessions, _, err := f.svc.GroupSchedule(context.Background(), f.owner, f.workspace, resource)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range sessions {
		if session.ID == booking {
			return session.Version
		}
	}
	t.Fatalf("session %d not found on resource %d", booking, resource)
	return 0
}

func TestGroupSessionMoveSQLite(t *testing.T) { testGroupSessionMove(t, newCourtesySQLite(t)) }
func TestGroupSessionMovePostgres(t *testing.T) {
	testGroupSessionMove(t, newCourtesyPostgres(t))
}

func testGroupSessionMove(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	entry := mustEntry(t, f)
	resA := mustResource(t, f)
	resB := createMoveResource(t, f, "Room B")
	start := time.Date(2030, 1, 7, 9, 0, 0, 0, time.UTC)
	session, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resA, entry, start, 3)
	if err != nil {
		t.Fatal(err)
	}
	first, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, session.ID, f.client.ID, false, "session-move-reserve-one")
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, session.ID, f.other.ID, false, "session-move-reserve-two")
	if err != nil {
		t.Fatal(err)
	}
	version := sessionVersion(t, f, resA, session.ID)
	if version != 3 {
		t.Fatalf("initial version = %d", version)
	}
	target := start.Add(2 * time.Hour)
	preview, err := f.svc.PreviewGroupSessionMove(ctx, f.owner, f.workspace, session.ID, resB, target, version)
	if err != nil || preview.OldResourceID != resA || preview.NewResourceID != resB || preview.Reservations != 2 || preview.Version != version {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	if _, err := f.svc.PreviewGroupSessionMove(ctx, f.owner, f.workspace, session.ID, resB, target, version+1); !errors.Is(err, ErrSessionStale) {
		t.Fatalf("stale preview = %v", err)
	}
	if _, err := f.svc.MoveGroupSession(ctx, f.member, f.workspace, session.ID, resB, target, version, "move-forbidden"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("restricted member move = %v", err)
	}
	moved, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, session.ID, resB, target, version, "move-session-1")
	if err != nil || moved.BookingID != session.ID || moved.NewResourceID != resB || !moved.NewStart.Equal(target) || moved.Version != version+1 || moved.Reservations != 2 {
		t.Fatalf("move = %+v, %v", moved, err)
	}
	var confirmed int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND status = 'confirmed'`, f.workspace, session.ID).Scan(&confirmed); err != nil || confirmed != 2 {
		t.Fatalf("confirmed reservations = %d, %v", confirmed, err)
	}
	var firstBooking, secondBooking BookingID
	if err := f.db.QueryRowContext(ctx, `SELECT booking_id FROM scheduling_group_reservations WHERE workspace_id = $1 AND id = $2`, f.workspace, mustReservationID(t, first.ID)).Scan(&firstBooking); err != nil || firstBooking != session.ID {
		t.Fatalf("first reservation booking = %d, %v", firstBooking, err)
	}
	if err := f.db.QueryRowContext(ctx, `SELECT booking_id FROM scheduling_group_reservations WHERE workspace_id = $1 AND id = $2`, f.workspace, mustReservationID(t, second.ID)).Scan(&secondBooking); err != nil || secondBooking != session.ID {
		t.Fatalf("second reservation booking = %d, %v", secondBooking, err)
	}
	replay, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, session.ID, resB, target, version, "move-session-1")
	if err != nil || replay.NewResourceID != resB || !replay.NewStart.Equal(target) || replay.Version != version+1 {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
	if _, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, session.ID, resA, target, version, "move-session-1"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("key conflict = %v", err)
	}
	if _, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, session.ID, resB, target.Add(time.Hour), version, "move-session-stale"); !errors.Is(err, ErrSessionStale) {
		t.Fatalf("stale move = %v", err)
	}
	history, err := f.svc.BookingHistory(ctx, f.owner, f.workspace, resB, session.ID)
	if err != nil || len(history) != 1 || history[0].OldResourceID != resA || history[0].NewResourceID != resB || !history[0].NewStart.Equal(target) || history[0].ActorID != f.owner.UserID {
		t.Fatalf("history = %+v, %v", history, err)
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
	if moves, _ := section["schedulingGroupSessionMoves"].([]exportGroupSessionMove); len(moves) != 1 || moves[0].OldResourceID != resA || moves[0].NewResourceID != resB {
		t.Fatalf("session move export = %+v", section["schedulingGroupSessionMoves"])
	}
	if _, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, session.ID, resB, start.Add(20*time.Hour), version+1, "move-outside-hours"); !errors.Is(err, ErrOutsideHours) {
		t.Fatalf("outside hours = %v", err)
	}
	blockingStart := time.Date(2030, 1, 14, 10, 0, 0, 0, time.UTC)
	blocking, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resB, entry, blockingStart, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, session.ID, resB, blockingStart, version+1, "move-overlap"); !errors.Is(err, ErrOverlap) {
		t.Fatalf("overlap = %v", err)
	}
	// A session with recorded attendance cannot move; original remains unchanged.
	attendedStart := time.Date(2030, 1, 21, 9, 0, 0, 0, time.UTC)
	attended, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resA, entry, attendedStart, 2)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, attended.ID, f.client.ID, false, "attended-reserve")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, attended.ID, mustReservationID(t, reservation.ID), "attended", "attended-record"); err != nil {
		t.Fatal(err)
	}
	attendedVersion := sessionVersion(t, f, resA, attended.ID)
	if _, err := f.svc.PreviewGroupSessionMove(ctx, f.owner, f.workspace, attended.ID, resB, blockingStart.Add(3*time.Hour), attendedVersion); !errors.Is(err, ErrSessionAttendance) {
		t.Fatalf("attendance preview = %v", err)
	}
	if _, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, attended.ID, resB, blockingStart.Add(3*time.Hour), attendedVersion, "attended-move"); !errors.Is(err, ErrSessionAttendance) {
		t.Fatalf("attendance move = %v", err)
	}
	var unchangedStart string
	if err := f.db.QueryRowContext(ctx, `SELECT starts_at FROM scheduling_bookings WHERE workspace_id = $1 AND id = $2`, f.workspace, attended.ID).Scan(&unchangedStart); err != nil || !mustParseTime(t, unchangedStart).Equal(attendedStart) {
		t.Fatalf("attended session changed: %q %v", unchangedStart, err)
	}
	_ = blocking
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(bookingTimeLayout, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestGroupSessionMoveConcurrencySQLite(t *testing.T) {
	testGroupSessionMoveConcurrency(t, newCourtesySQLite(t))
}
func TestGroupSessionMoveConcurrencyPostgres(t *testing.T) {
	testGroupSessionMoveConcurrency(t, newCourtesyPostgres(t))
}

func testGroupSessionMoveConcurrency(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	entry := mustEntry(t, f)
	resA := mustResource(t, f)
	resB := createMoveResource(t, f, "Room B")
	start := time.Date(2030, 2, 4, 9, 0, 0, 0, time.UTC)
	session, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resA, entry, start, 2)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	startGate := make(chan struct{})
	for _, move := range []struct {
		resource ResourceID
		start    time.Time
		key      string
	}{
		{resB, start.Add(2 * time.Hour), "concurrent-move-a"},
		{resA, start.Add(3 * time.Hour), "concurrent-move-b"},
	} {
		wg.Add(1)
		go func(resource ResourceID, target time.Time, key string) {
			defer wg.Done()
			<-startGate
			_, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, session.ID, resource, target, 1, key)
			results <- err
		}(move.resource, move.start, move.key)
	}
	close(startGate)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrSessionStale) {
			t.Fatalf("concurrent move = %v", err)
		}
	}
	if success != 1 {
		t.Fatalf("concurrent move successes = %d, want 1", success)
	}
	var history []BookingMove
	for _, resource := range []ResourceID{resA, resB} {
		history, err = f.svc.BookingHistory(ctx, f.owner, f.workspace, resource, session.ID)
		if err == nil {
			break
		}
	}
	if err != nil || len(history) != 1 {
		t.Fatalf("concurrent move history = %+v, %v", history, err)
	}

	// Concurrent creation on the target resource and move cannot both occupy the slot.
	conflictStart := time.Date(2030, 2, 11, 9, 0, 0, 0, time.UTC)
	mover, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resA, entry, conflictStart, 1)
	if err != nil {
		t.Fatal(err)
	}
	targetStart := conflictStart.Add(2 * time.Hour)
	results = make(chan error, 2)
	wg.Add(2)
	startGate = make(chan struct{})
	go func() {
		defer wg.Done()
		<-startGate
		_, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, mover.ID, resB, targetStart, 1, "conflict-move")
		results <- err
	}()
	go func() {
		defer wg.Done()
		<-startGate
		_, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resB, entry, targetStart, 1)
		results <- err
	}()
	close(startGate)
	wg.Wait()
	close(results)
	success = 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrOverlap):
		default:
			t.Fatalf("resource conflict race = %v", err)
		}
	}
	if success != 1 {
		t.Fatalf("resource conflict race successes = %d, want 1", success)
	}

	// Concurrent attendance recording and move are serialized: a recorded outcome blocks the move.
	attendanceStart := time.Date(2030, 2, 25, 9, 0, 0, 0, time.UTC)
	attendanceRace, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resA, entry, attendanceStart, 1)
	if err != nil {
		t.Fatal(err)
	}
	attendanceReservation, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, attendanceRace.ID, f.client.ID, false, "attendance-race-reserve")
	if err != nil {
		t.Fatal(err)
	}
	attendanceVersion := sessionVersion(t, f, resA, attendanceRace.ID)
	results = make(chan error, 2)
	wg.Add(2)
	startGate = make(chan struct{})
	go func() {
		defer wg.Done()
		<-startGate
		_, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, attendanceRace.ID, resB, attendanceStart.Add(time.Hour), attendanceVersion, "attendance-race-move")
		results <- err
	}()
	go func() {
		defer wg.Done()
		<-startGate
		_, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, attendanceRace.ID, mustReservationID(t, attendanceReservation.ID), "attended", "attendance-race-record")
		results <- err
	}()
	close(startGate)
	wg.Wait()
	close(results)
	var moveErr error
	for err := range results {
		if err != nil && !errors.Is(err, ErrSessionAttendance) && !errors.Is(err, ErrSessionStale) {
			t.Fatalf("attendance race = %v", err)
		}
		if err != nil {
			moveErr = err
		}
	}
	var attendanceValue string
	if err := f.db.QueryRowContext(ctx, `SELECT attendance FROM scheduling_group_reservations WHERE workspace_id = $1 AND id = $2`, f.workspace, mustReservationID(t, attendanceReservation.ID)).Scan(&attendanceValue); err != nil || attendanceValue != "attended" {
		t.Fatalf("attendance race outcome = %q, %v", attendanceValue, err)
	}
	var attendanceSessionStart string
	if err := f.db.QueryRowContext(ctx, `SELECT starts_at FROM scheduling_bookings WHERE workspace_id = $1 AND id = $2`, f.workspace, attendanceRace.ID).Scan(&attendanceSessionStart); err != nil {
		t.Fatal(err)
	}
	if moveErr != nil && !mustParseTime(t, attendanceSessionStart).Equal(attendanceStart) {
		t.Fatalf("blocked move changed session start to %s", attendanceSessionStart)
	}
	if moveErr == nil && !mustParseTime(t, attendanceSessionStart).Equal(attendanceStart.Add(time.Hour)) {
		t.Fatalf("successful move left session start at %s", attendanceSessionStart)
	}

	// Concurrent reservations and cancellations keep reminders and sessions consistent.
	reminderStart := time.Date(2030, 2, 18, 9, 0, 0, 0, time.UTC)
	tracked, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, resA, entry, reminderStart, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, tracked.ID, f.client.ID, false, "tracked-reserve"); err != nil {
		t.Fatal(err)
	}
	// An injected reminder failure rolls the whole move back; retrying the same key succeeds.
	version := sessionVersion(t, f, resA, tracked.ID)
	originalStart := reminderStart
	moveError := errors.New("reminder write failed")
	f.svc.SetReservationReminderRefresher(func(context.Context, *sql.Tx, identity.WorkspaceID, int64, bool) error { return moveError })
	if _, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, tracked.ID, resB, reminderStart.Add(time.Hour), version, "rollback-move"); !errors.Is(err, moveError) {
		t.Fatalf("partial failure move = %v", err)
	}
	var storedStart string
	if err := f.db.QueryRowContext(ctx, `SELECT starts_at FROM scheduling_bookings WHERE workspace_id = $1 AND id = $2`, f.workspace, tracked.ID).Scan(&storedStart); err != nil || !mustParseTime(t, storedStart).Equal(originalStart) {
		t.Fatalf("failed move changed session: %q %v", storedStart, err)
	}
	var moveCount int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_session_moves WHERE workspace_id = $1 AND booking_id = $2`, f.workspace, tracked.ID).Scan(&moveCount); err != nil || moveCount != 0 {
		t.Fatalf("failed move wrote history: %d %v", moveCount, err)
	}
	f.svc.SetReservationReminderRefresher(nil)
	if _, err := f.svc.MoveGroupSession(ctx, f.owner, f.workspace, tracked.ID, resB, reminderStart.Add(time.Hour), version, "rollback-move"); err != nil {
		t.Fatalf("retry after rollback = %v", err)
	}
}
