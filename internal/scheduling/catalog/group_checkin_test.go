package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGroupCheckinSQLite(t *testing.T)   { testGroupCheckin(t, newCourtesySQLite(t)) }
func TestGroupCheckinPostgres(t *testing.T) { testGroupCheckin(t, newCourtesyPostgres(t)) }

func testGroupCheckin(t *testing.T, f *courtesyFixture) {
	ctx := context.Background()
	reservation := f.reserve(t, f.sessionA, f.client.ID, "checkin-reserve")
	id, err := ParseGroupReservationID(reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	issue := func() CheckinCode {
		t.Helper()
		code, err := f.svc.CustomerCheckinCode(ctx, f.customer, f.workspace, f.sessionA, id)
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	code := issue()
	expiry, err := time.Parse(time.RFC3339Nano, code.ExpiresAt)
	if err != nil || expiry.Sub(f.svc.clock()) != 5*time.Minute {
		t.Fatalf("expiry = %s, %v", code.ExpiresAt, err)
	}
	parts := strings.Split(code.Code, ".")
	if len(parts) != 2 {
		t.Fatal("malformed code")
	}
	changed := "A"
	if parts[1][0] == 'A' {
		changed = "B"
	}
	bad := parts[0] + "." + changed + parts[1][1:]
	for _, tc := range []struct {
		booking BookingID
		value   string
	}{{f.sessionA, bad}, {f.sessionB, code.Code}} {
		if _, err := f.svc.ResolveCheckinCode(ctx, f.owner, f.workspace, tc.booking, tc.value); !errors.Is(err, ErrNotFound) {
			t.Fatalf("invalid code: %v", err)
		}
	}
	selected, err := f.svc.ResolveCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code)
	if err != nil || selected != reservation.ID {
		t.Fatalf("resolve = %q, %v", selected, err)
	}
	if selected, err := f.svc.ResolveCheckinCode(ctx, f.owner, f.workspace+100000, f.sessionA, code.Code); err == nil || selected != "" {
		t.Fatalf("cross-workspace resolution disclosed %q: %v", selected, err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[]' WHERE workspace_id = $1 AND id = 'courtesy-member'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ConfirmCheckinCode(ctx, f.member, f.workspace, f.sessionA, code.Code); err == nil {
		t.Fatal("confirmation succeeded after staff permission removal")
	}
	roster, err := f.svc.GroupRoster(ctx, f.owner, f.workspace, f.sessionA)
	if err != nil || len(roster) != 1 || roster[0].Attendance != "" {
		t.Fatalf("scan recorded attendance: %+v, %v", roster, err)
	}
	f.svc.now = func() time.Time { return expiry }
	if _, err := f.svc.ConfirmCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired: %v", err)
	}
	f.svc.now = func() time.Time { return expiry.Add(-time.Minute) }
	code = issue()
	if _, err := f.db.ExecContext(ctx, `UPDATE customer_grants SET revoked_at = $1 WHERE workspace_id = $2 AND user_id = $3`, f.svc.clock().Format(time.RFC3339), f.workspace, f.customer); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ConfirmCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE customer_grants SET revoked_at = NULL WHERE workspace_id = $1 AND user_id = $2`, f.workspace, f.customer); err != nil {
		t.Fatal(err)
	}
	code = issue()
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.svc.ConfirmCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrNotFound) {
			t.Fatalf("confirm: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful confirmations = %d", successes)
	}
	roster, err = f.svc.GroupRoster(ctx, f.owner, f.workspace, f.sessionA)
	if err != nil || roster[0].Attendance != "attended" || roster[0].CourtesyState != "used" || len(roster[0].AttendanceEvents) != 1 {
		t.Fatalf("attendance = %+v, %v", roster, err)
	}
}

func TestCheckinManualRaceSQLite(t *testing.T)   { testCheckinManualRace(t, newCourtesySQLite(t)) }
func TestCheckinManualRacePostgres(t *testing.T) { testCheckinManualRace(t, newCourtesyPostgres(t)) }

func TestCheckinManualOrderingSQLite(t *testing.T) {
	t.Run("checkin-first", func(t *testing.T) { testCheckinManualOrdering(t, newCourtesySQLite(t), false) })
	t.Run("manual-first", func(t *testing.T) { testCheckinManualOrdering(t, newCourtesySQLite(t), true) })
}

func TestCheckinManualOrderingPostgres(t *testing.T) {
	t.Run("checkin-first", func(t *testing.T) { testCheckinManualOrdering(t, newCourtesyPostgres(t), false) })
	t.Run("manual-first", func(t *testing.T) { testCheckinManualOrdering(t, newCourtesyPostgres(t), true) })
}

func checkinManualFixture(t *testing.T, f *courtesyFixture) (GroupReservationID, CheckinCode) {
	t.Helper()
	reservation := f.reserve(t, f.sessionA, f.client.ID, "checkin-manual-race")
	id, err := ParseGroupReservationID(reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, err := f.svc.CustomerCheckinCode(context.Background(), f.customer, f.workspace, f.sessionA, id)
	if err != nil {
		t.Fatal(err)
	}
	return id, code
}

func testCheckinManualOrdering(t *testing.T, f *courtesyFixture, manualFirst bool) {
	t.Helper()
	ctx := context.Background()
	id, code := checkinManualFixture(t, f)
	manual := func() error {
		_, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, id, "attended", "manual-race")
		return err
	}
	checkin := func() error {
		_, err := f.svc.ConfirmCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code)
		return err
	}
	if manualFirst {
		if err := manual(); err != nil {
			t.Fatalf("manual attendance: %v", err)
		}
		if err := checkin(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("check-in after manual attendance = %v", err)
		}
	} else {
		if err := checkin(); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := manual(); err != nil {
			t.Fatalf("same-outcome manual attendance after check-in: %v", err)
		}
	}
	assertCheckinManualOutcome(t, f, id, code, !manualFirst)
}

func testCheckinManualRace(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	id, code := checkinManualFixture(t, f)
	start := make(chan struct{})
	manualResult := make(chan error, 1)
	checkinResult := make(chan error, 1)
	go func() {
		<-start
		_, err := f.svc.ConfirmCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code)
		checkinResult <- err
	}()
	go func() {
		<-start
		_, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, id, "attended", "manual-race")
		manualResult <- err
	}()
	close(start)
	if err := <-manualResult; err != nil {
		t.Fatalf("manual attendance: %v", err)
	}
	checkinErr := <-checkinResult
	if checkinErr != nil && !errors.Is(checkinErr, ErrNotFound) {
		t.Fatalf("check-in: %v", checkinErr)
	}
	assertCheckinManualOutcome(t, f, id, code, checkinErr == nil)
}

func assertCheckinManualOutcome(t *testing.T, f *courtesyFixture, id GroupReservationID, code CheckinCode, consumed bool) {
	t.Helper()
	ctx := context.Background()
	var attendance, courtesy, eventStatus string
	var eventCount int
	if err := f.db.QueryRowContext(ctx, `SELECT attendance, courtesy_state FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND id = $3`, f.workspace, f.sessionA, id).Scan(&attendance, &courtesy); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(status), '') FROM scheduling_attendance_events WHERE workspace_id = $1 AND reservation_id = $2`, f.workspace, id).Scan(&eventCount, &eventStatus); err != nil {
		t.Fatal(err)
	}
	if attendance != "attended" || courtesy != "used" || eventCount != 1 || eventStatus != "attended" {
		t.Fatalf("persisted attendance = %q, courtesy = %q, events = %d, event status = %q", attendance, courtesy, eventCount, eventStatus)
	}
	var consumedAt sql.NullString
	if err := f.db.QueryRowContext(ctx, `SELECT consumed_at FROM scheduling_checkin_codes WHERE code_id = $1`, strings.Split(code.Code, ".")[0]).Scan(&consumedAt); err != nil {
		t.Fatal(err)
	}
	if consumedAt.Valid != consumed {
		t.Fatalf("code consumed = %t, want %t", consumedAt.Valid, consumed)
	}
	if _, err := f.svc.ConfirmCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("check-in replay = %v", err)
	}
	replay, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, id, "attended", "manual-race")
	if err != nil || replay.Attendance != "attended" || replay.CourtesyState != "used" || len(replay.AttendanceEvents) != 1 {
		t.Fatalf("manual replay = %+v, %v", replay, err)
	}
	roster, err := f.svc.GroupRoster(ctx, f.owner, f.workspace, f.sessionA)
	if err != nil || len(roster) != 1 || roster[0].Attendance != "attended" || roster[0].CourtesyState != "used" || len(roster[0].AttendanceEvents) != 1 {
		t.Fatalf("roster after competing writes = %+v, %v", roster, err)
	}
}
