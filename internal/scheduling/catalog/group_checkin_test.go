package catalog

import (
	"context"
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

func testCheckinManualRace(t *testing.T, f *courtesyFixture) {
	ctx := context.Background()
	reservation := f.reserve(t, f.sessionA, f.client.ID, "checkin-manual-race")
	id, err := ParseGroupReservationID(reservation.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, err := f.svc.CustomerCheckinCode(ctx, f.customer, f.workspace, f.sessionA, id)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	go func() {
		_, err := f.svc.ConfirmCheckinCode(ctx, f.owner, f.workspace, f.sessionA, code.Code)
		results <- err
	}()
	go func() {
		_, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, id, "attended", "manual-race")
		results <- err
	}()
	successes := 0
	for range 2 {
		if err := <-results; err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful attendance writes = %d", successes)
	}
	roster, err := f.svc.GroupRoster(ctx, f.owner, f.workspace, f.sessionA)
	if err != nil || roster[0].Attendance != "attended" || roster[0].CourtesyState != "used" || len(roster[0].AttendanceEvents) != 1 {
		t.Fatalf("attendance after competing writes = %+v, %v", roster, err)
	}
}
