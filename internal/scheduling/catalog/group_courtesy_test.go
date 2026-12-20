package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

type courtesyFixture struct {
	db         *sql.DB
	auth       *identity.Service
	svc        *Service
	clients    *clients.Service
	owner      identity.Principal
	admin      identity.Principal
	member     identity.Principal
	workspace  identity.WorkspaceID
	sessionA   BookingID
	sessionB   BookingID
	client     clients.Client
	other      clients.Client
	customer   identity.UserID
	secondUser identity.UserID
}

func newCourtesySQLite(t *testing.T) *courtesyFixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return newCourtesyFixture(t, db, config.SQLite)
}

func newCourtesyPostgres(t *testing.T) *courtesyFixture {
	t.Helper()
	return newCourtesyFixture(t, testdb.Postgres(t), config.Postgres)
}

func newCourtesyFixture(t *testing.T, db *sql.DB, driver config.DatabaseDriver) *courtesyFixture {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "courtesy-owner@example.com", Password: "long-enough-password", WorkspaceName: "Courtesy"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	workspace := boot.WorkspaceID
	owner, err := auth.Authorize(ctx, boot.UserID, workspace, "bookings:create")
	if err != nil {
		t.Fatal(err)
	}
	resources := scheduling.NewService(db, auth)
	resource, err := resources.Create(ctx, owner, workspace, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resources.SetWorkingHours(ctx, owner, workspace, resource.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, owner, workspace, "Session", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, auth)
	fixed := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixed }
	startA := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	startB := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	sessionA, err := svc.CreateGroupSession(ctx, owner, workspace, resource.ID, entry.ID, startA, 2)
	if err != nil {
		t.Fatal(err)
	}
	sessionB, err := svc.CreateGroupSession(ctx, owner, workspace, resource.ID, entry.ID, startB, 2)
	if err != nil {
		t.Fatal(err)
	}
	clientSvc := clients.NewService(db, driver, auth, 50)
	client, err := clientSvc.Create(ctx, owner, workspace, clients.Input{DisplayName: "Client One", Email: "client-one@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := clientSvc.Create(ctx, owner, workspace, clients.Input{DisplayName: "Client Two", Email: "client-two@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := fixed.Format(time.RFC3339Nano)
	var adminUser, memberUser identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('admin-courtesy@example.com', $1) RETURNING id`, now).Scan(&adminUser); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, owner, adminUser, identity.Admin, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, adminUser, workspace, "bookings:update")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('member-courtesy@example.com', $1) RETURNING id`, now).Scan(&memberUser); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'member', $3)`, workspace, memberUser, now); err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"bookings:read"},{"Permission":"bookings:create"},{"Permission":"bookings:update"},{"Permission":"scheduling_resources:read"},{"Permission":"clients:read"}]`
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1, 'courtesy-member', 1, 'Courtesy member', '[]', $2)`, workspace, grants); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'courtesy-member' FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, workspace, memberUser); err != nil {
		t.Fatal(err)
	}
	member, err := auth.Authorize(ctx, memberUser, workspace, "bookings:update")
	if err != nil {
		t.Fatal(err)
	}
	f := &courtesyFixture{db: db, auth: auth, svc: svc, clients: clientSvc, owner: owner, admin: admin, member: member, workspace: workspace, sessionA: sessionA.ID, sessionB: sessionB.ID, client: client, other: other}
	f.customer = f.linkCustomer(t, client)
	return f
}

func (f *courtesyFixture) linkCustomer(t *testing.T, client clients.Client) identity.UserID {
	t.Helper()
	ctx := context.Background()
	grant, err := f.clients.IssueCustomerGrant(ctx, f.owner, f.workspace, client.ID, "identity checked")
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users (email, created_at, email_verified_at) VALUES ($1, $2, $2) RETURNING id`, client.Email, now.Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := f.clients.AcceptCustomerGrant(ctx, user, grant.Code); err != nil {
		t.Fatal(err)
	}
	return user
}

func (f *courtesyFixture) reserve(t *testing.T, session BookingID, client clients.ClientID, key string) GroupReservation {
	t.Helper()
	res, err := f.svc.ReserveGroupSession(context.Background(), f.owner, f.workspace, session, client, true, key)
	if err != nil {
		t.Fatalf("reserve courtesy: %v", err)
	}
	return res
}

func TestGroupCourtesySQLite(t *testing.T)   { testGroupCourtesy(t, newCourtesySQLite(t)) }
func TestGroupCourtesyPostgres(t *testing.T) { testGroupCourtesy(t, newCourtesyPostgres(t)) }

func testGroupCourtesy(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	if status, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID); err != nil || status.Status != "available" || status.BookingID != "" {
		t.Fatalf("initial status = %+v, %v", status, err)
	}
	first := f.reserve(t, f.sessionA, f.client.ID, "reserve-1")
	if first.CourtesyState != "held" || first.Status != "confirmed" {
		t.Fatalf("first reserve = %+v", first)
	}
	status, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID)
	if err != nil || status.Status != "reserved" || status.BookingID != f.sessionA.String() || status.ReservationID != first.ID {
		t.Fatalf("reserved status = %+v, %v", status, err)
	}
	if replay, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionA, f.client.ID, true, "reserve-1"); err != nil || replay.ID != first.ID {
		t.Fatalf("idempotent reserve = %+v, %v", replay, err)
	}
	if _, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionB, f.client.ID, true, "reserve-1"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("idempotency mismatch = %v", err)
	}
	if _, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, f.sessionB, f.client.ID, true, "reserve-2"); !errors.Is(err, ErrCourtesyHeld) {
		t.Fatalf("second courtesy hold = %v", err)
	}
	canceled, err := f.svc.CancelGroupReservation(ctx, f.owner, f.workspace, f.sessionA, mustReservationID(t, first.ID), "cancel-1")
	if err != nil || canceled.Status != "cancelled" || canceled.CourtesyState != "released" {
		t.Fatalf("cancel = %+v, %v", canceled, err)
	}
	if status, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID); err != nil || status.Status != "available" {
		t.Fatalf("status after cancel = %+v, %v", status, err)
	}
	second := f.reserve(t, f.sessionA, f.client.ID, "reserve-3")
	absent, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, mustReservationID(t, second.ID), "absent", "attend-1")
	if err != nil || absent.Attendance != "absent" || absent.CourtesyState != "released" || len(absent.AttendanceEvents) != 1 {
		t.Fatalf("absent = %+v, %v", absent, err)
	}
	if absent.AttendanceEvents[0].ActorUserID == nil || *absent.AttendanceEvents[0].ActorUserID != f.owner.UserID || absent.AttendanceEvents[0].CreatedAt == "" {
		t.Fatalf("attendance actor/time = %+v", absent.AttendanceEvents[0])
	}
	if replay, err := f.svc.RecordGroupAttendance(ctx, f.member, f.workspace, f.sessionA, mustReservationID(t, second.ID), "absent", "another-key"); err != nil || len(replay.AttendanceEvents) != 1 {
		t.Fatalf("same outcome replay = %+v, %v", replay, err)
	}
	if _, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "different-outcome"); !errors.Is(err, ErrAttendanceRecorded) {
		t.Fatalf("conflicting outcome = %v", err)
	}
	held := f.reserve(t, f.sessionB, f.client.ID, "reserve-4")
	if _, err := f.svc.CorrectGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "Client arrived late", "correct-conflict", absent.AttendanceEvents[0].ID); !errors.Is(err, ErrCourtesyConflict) {
		t.Fatalf("conflicting correction = %v", err)
	}
	current, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID)
	if err != nil || current.Status != "reserved" || current.ReservationID != held.ID {
		t.Fatalf("conflict did not preserve hold = %+v, %v", current, err)
	}
	if _, err := f.svc.CancelGroupReservation(ctx, f.owner, f.workspace, f.sessionB, mustReservationID(t, held.ID), "cancel-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CorrectGroupAttendance(ctx, f.member, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "Member correction", "member-correct", absent.AttendanceEvents[0].ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member correction = %v", err)
	}
	if _, err := f.svc.CorrectGroupAttendance(ctx, f.admin, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", " ", "missing-reason", absent.AttendanceEvents[0].ID); !errors.Is(err, ErrCorrectionReason) {
		t.Fatalf("missing reason = %v", err)
	}
	used, err := f.svc.CorrectGroupAttendance(ctx, f.admin, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "Client arrived late", "correct-1", absent.AttendanceEvents[0].ID)
	if err != nil || used.Attendance != "attended" || used.CourtesyState != "used" || len(used.AttendanceEvents) != 2 {
		t.Fatalf("corrected attended = %+v, %v", used, err)
	}
	if used.AttendanceEvents[0].Status != "absent" || used.AttendanceEvents[1].Status != "attended" || used.AttendanceEvents[1].Reason != "Client arrived late" {
		t.Fatalf("events did not retain original and correction: %+v", used.AttendanceEvents)
	}
	if _, err := f.svc.CorrectGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, mustReservationID(t, second.ID), "absent", "stale review", "stale", absent.AttendanceEvents[0].ID); !errors.Is(err, ErrAttendanceChanged) {
		t.Fatalf("stale correction = %v", err)
	}
	if replay, err := f.svc.CorrectGroupAttendance(ctx, f.admin, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "Client arrived late", "correct-1", absent.AttendanceEvents[0].ID); err != nil || len(replay.AttendanceEvents) != 2 {
		t.Fatalf("correction replay = %+v, %v", replay, err)
	}
	if _, err := f.svc.CorrectGroupAttendance(ctx, f.admin, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "Different reason", "correct-1", absent.AttendanceEvents[0].ID); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed correction replay = %v", err)
	}
	if _, err := f.svc.CorrectGroupAttendance(ctx, f.admin, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "Client arrived late", "correct-1", used.AttendanceEvents[1].ID); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed review replay = %v", err)
	}
	forged := f.member
	forged.Role = identity.Owner
	if _, err := f.svc.CorrectGroupAttendance(ctx, forged, f.workspace, f.sessionA, mustReservationID(t, second.ID), "absent", "forged role", "forged", used.AttendanceEvents[1].ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("forged correction = %v", err)
	}
	released, err := f.svc.CorrectGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, mustReservationID(t, second.ID), "absent", "Recorded by mistake", "correct-2", used.AttendanceEvents[1].ID)
	if err != nil || released.CourtesyState != "released" || len(released.AttendanceEvents) != 3 {
		t.Fatalf("releasing earlier use = %+v, %v", released, err)
	}
	third := f.reserve(t, f.sessionB, f.client.ID, "reserve-5")
	attended, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionB, mustReservationID(t, third.ID), "attended", "attend-2")
	if err != nil || attended.CourtesyState != "used" {
		t.Fatalf("later valid use = %+v, %v", attended, err)
	}
	if _, err := f.svc.CorrectGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, mustReservationID(t, second.ID), "attended", "Back again", "correct-3", released.AttendanceEvents[2].ID); !errors.Is(err, ErrCourtesyConflict) {
		t.Fatalf("second use correction = %v", err)
	}
	if status, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID); err != nil || status.Status != "used" || status.ReservationID != third.ID {
		t.Fatalf("later use erased: %+v, %v", status, err)
	}
	exportTx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, _, err := (GroupExportSource{Service: f.svc}).ExportSection(ctx, exportTx, f.owner, f.workspace, 100)
	exportTx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	events, _ := section["schedulingAttendanceEvents"].([]exportGroupAttendanceEvent)
	if len(events) != 4 || events[0].Status != "absent" || events[1].Reason != "Client arrived late" || events[2].Reason != "Recorded by mistake" {
		t.Fatalf("export attendance events = %+v", events)
	}
}

func mustReservationID(t *testing.T, raw string) GroupReservationID {
	t.Helper()
	id, err := ParseGroupReservationID(raw)
	if err != nil {
		t.Fatalf("reservation id %q: %v", raw, err)
	}
	return id
}

func TestOpposingGroupAttendanceSQLite(t *testing.T) {
	testOpposingGroupAttendance(t, newCourtesySQLite(t))
}

func TestOpposingGroupAttendancePostgres(t *testing.T) {
	testOpposingGroupAttendance(t, newCourtesyPostgres(t))
}

func testOpposingGroupAttendance(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	reservation := f.reserve(t, f.sessionA, f.client.ID, "opposing-reservation")
	id := mustReservationID(t, reservation.ID)

	type result struct {
		status string
		view   GroupReservation
		err    error
	}
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	results := make(chan result, 2)
	for _, outcome := range []string{"attended", "absent"} {
		go func(status string) {
			ready.Done()
			<-start
			view, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, id, status, "opposing-"+status)
			results <- result{status: status, view: view, err: err}
		}(outcome)
	}
	ready.Wait()
	close(start)
	first, second := <-results, <-results
	winner, loser := first, second
	if first.err != nil {
		winner, loser = second, first
	}
	if winner.err != nil || !errors.Is(loser.err, ErrAttendanceRecorded) || winner.status == loser.status {
		t.Fatalf("opposing outcomes: first=%+v second=%+v", first, second)
	}
	if winner.view.Attendance != winner.status || len(winner.view.AttendanceEvents) != 1 || winner.view.AttendanceEvents[0].Status != winner.status {
		t.Fatalf("winning outcome = %+v", winner.view)
	}
	roster, err := f.svc.GroupRoster(ctx, f.owner, f.workspace, f.sessionA)
	if err != nil || len(roster) != 1 || roster[0].Attendance != winner.status || len(roster[0].AttendanceEvents) != 1 || roster[0].AttendanceEvents[0].Status != winner.status {
		t.Fatalf("persisted roster = %+v, %v", roster, err)
	}
	wantCourtesy, wantState := "available", "released"
	if winner.status == "attended" {
		wantCourtesy, wantState = "used", "used"
	}
	if roster[0].CourtesyState != wantState {
		t.Fatalf("courtesy state = %q, want %q", roster[0].CourtesyState, wantState)
	}
	courtesy, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID)
	if err != nil || courtesy.Status != wantCourtesy {
		t.Fatalf("courtesy = %+v, %v; want %s", courtesy, err, wantCourtesy)
	}
	replay, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, id, winner.status, "opposing-replay")
	if err != nil || replay.Attendance != winner.status || len(replay.AttendanceEvents) != 1 {
		t.Fatalf("outcome replay = %+v, %v", replay, err)
	}
}

func TestGroupCourtesyConcurrencyAndIsolationSQLite(t *testing.T) {
	testGroupCourtesyConcurrencyAndIsolation(t, newCourtesySQLite(t))
}

func TestGroupCourtesyConcurrencyAndIsolationPostgres(t *testing.T) {
	testGroupCourtesyConcurrencyAndIsolation(t, newCourtesyPostgres(t))
}

func testGroupCourtesyConcurrencyAndIsolation(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	// Rollback: a full session must not create a courtesy hold.
	full, err := f.svc.CreateGroupSession(ctx, f.owner, f.workspace, mustResource(t, f), mustEntry(t, f), time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, full.ID, f.other.ID, false, "full-setup"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, full.ID, f.client.ID, true, "full-1"); !errors.Is(err, ErrSessionFull) {
		t.Fatalf("full session reserve = %v", err)
	}
	if status, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID); err != nil || status.Status != "available" {
		t.Fatalf("failed reserve consumed eligibility: %+v, %v", status, err)
	}
	// Concurrent courtesy reservations for one client across two sessions produce one hold.
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, session := range []BookingID{f.sessionA, f.sessionB} {
		wg.Add(1)
		go func(session BookingID) {
			defer wg.Done()
			<-start
			_, err := f.svc.ReserveGroupSession(ctx, f.owner, f.workspace, session, f.client.ID, true, "race-"+session.String())
			results <- err
		}(session)
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrCourtesyHeld) && !errors.Is(err, ErrAlreadyReserved) {
			t.Fatalf("concurrent reserve error = %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent courtesy holds = %d, want 1", successes)
	}
	var active int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_reservations WHERE workspace_id = $1 AND client_id = $2 AND courtesy_state IN ('held','used')`, f.workspace, f.client.ID).Scan(&active); err != nil || active != 1 {
		t.Fatalf("active holds = %d, %v", active, err)
	}
	var reservationID int64
	var sessionID BookingID
	if err := f.db.QueryRowContext(ctx, `SELECT id, booking_id FROM scheduling_group_reservations WHERE workspace_id = $1 AND client_id = $2 AND courtesy_state = 'held'`, f.workspace, f.client.ID).Scan(&reservationID, &sessionID); err != nil {
		t.Fatal(err)
	}
	// Concurrent attendance consumes the courtesy exactly once.
	results = make(chan error, 2)
	start = make(chan struct{})
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, sessionID, GroupReservationID(reservationID), "attended", "same-attendance")
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatalf("concurrent attendance = %v", err)
		}
	}
	var events int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_attendance_events WHERE workspace_id = $1 AND reservation_id = $2`, f.workspace, reservationID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("attendance events = %d, %v", events, err)
	}
	if status, err := f.svc.ClientCourtesyStatus(ctx, f.owner, f.workspace, f.client.ID); err != nil || status.Status != "used" || status.ReservationID != GroupReservationID(reservationID).String() {
		t.Fatalf("used status = %+v, %v", status, err)
	}
	var eventID int64
	if err := f.db.QueryRowContext(ctx, `SELECT id FROM scheduling_attendance_events WHERE workspace_id = $1 AND reservation_id = $2`, f.workspace, reservationID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	results = make(chan error, 2)
	start = make(chan struct{})
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.svc.CorrectGroupAttendance(ctx, f.owner, f.workspace, sessionID, GroupReservationID(reservationID), "absent", "Reviewed correction", "", strconv.FormatInt(eventID, 10))
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrAttendanceChanged):
			conflicts++
		default:
			t.Fatalf("concurrent correction = %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent correction successes=%d conflicts=%d", successes, conflicts)
	}
	// Customer journey is isolated to the linked client and workspace.
	if _, err := f.svc.CustomerReserve(ctx, f.customer, f.workspace, full.ID, false, "customer-1"); err != nil && !errors.Is(err, ErrSessionFull) && !errors.Is(err, ErrAlreadyReserved) {
		t.Fatalf("customer reserve rollback setup = %v", err)
	}
	bookings, err := f.svc.CustomerBookings(ctx, f.customer, f.workspace)
	if err != nil || len(bookings.Reservations) == 0 {
		t.Fatalf("customer bookings = %+v, %v", bookings, err)
	}
	for _, reservation := range bookings.Reservations {
		var ownerClient clients.ClientID
		if err := f.db.QueryRowContext(ctx, `SELECT client_id FROM scheduling_group_reservations WHERE workspace_id = $1 AND id = $2`, f.workspace, reservation.ID).Scan(&ownerClient); err != nil || ownerClient != f.client.ID {
			t.Fatalf("customer saw another client's reservation: %+v (%v)", reservation, err)
		}
	}
	if _, err := f.svc.CustomerCourtesy(ctx, f.secondUser, f.workspace); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unlinked customer access = %v", err)
	}
	var otherWorkspace int64
	if err := f.db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Other', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CustomerCourtesy(ctx, f.customer, identity.WorkspaceID(otherWorkspace)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace customer access = %v", err)
	}
}

func mustResource(t *testing.T, f *courtesyFixture) scheduling.ResourceID {
	t.Helper()
	var id scheduling.ResourceID
	if err := f.db.QueryRowContext(context.Background(), `SELECT id FROM scheduling_resources WHERE workspace_id = $1 LIMIT 1`, f.workspace).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func mustEntry(t *testing.T, f *courtesyFixture) catalog.EntryID {
	t.Helper()
	var id catalog.EntryID
	if err := f.db.QueryRowContext(context.Background(), `SELECT id FROM catalog_entries WHERE workspace_id = $1 LIMIT 1`, f.workspace).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
