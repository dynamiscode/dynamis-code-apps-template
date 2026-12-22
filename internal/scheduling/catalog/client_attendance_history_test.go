package catalog

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestClientAttendanceHistory(t *testing.T) {
	testClientAttendanceHistory(t, newCourtesySQLite(t))
}

func TestClientAttendanceHistoryPostgres(t *testing.T) {
	testClientAttendanceHistory(t, newCourtesyPostgres(t))
}

func testClientAttendanceHistory(t *testing.T, f *courtesyFixture) {
	t.Helper()
	ctx := context.Background()
	reservation := f.reserve(t, f.sessionA, f.client.ID, "history-reservation")
	id := mustReservationID(t, reservation.ID)
	first, err := f.svc.RecordGroupAttendance(ctx, f.owner, f.workspace, f.sessionA, id, "absent", "history-attendance")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.CorrectGroupAttendance(ctx, f.admin, f.workspace, f.sessionA, id, "attended", "Arrived late", "history-correction", first.AttendanceEvents[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.CorrectGroupAttendance(ctx, f.admin, f.workspace, f.sessionA, id, "attended", "Arrived late", "history-correction", first.AttendanceEvents[0].ID); err != nil {
		t.Fatal(err)
	}

	grants := `[{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]`
	if _, err := f.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = $1 WHERE workspace_id = $2 AND id = 'courtesy-member'`, grants, f.workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE clients SET created_by_user_id = $1 WHERE id = $2`, f.member.UserID, f.client.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE workspaces SET time_zone = 'America/New_York' WHERE id = $1`, f.workspace); err != nil {
		t.Fatal(err)
	}
	reader, err := f.auth.Authorize(ctx, f.member.UserID, f.workspace, "bookings:read")
	if err != nil {
		t.Fatal(err)
	}
	history, err := f.svc.ClientAttendanceHistory(ctx, reader, f.workspace, f.client.ID)
	if err != nil || len(history) != 1 {
		t.Fatalf("history = %+v, %v", history, err)
	}
	item := history[0]
	if item.ReservationID != reservation.ID || item.BookingID != f.sessionA.String() || item.StartsAt == "" || item.TimeZone != "America/New_York" || item.Attendance != "attended" || len(item.Events) != 2 {
		t.Fatalf("item = %+v", item)
	}
	if item.Events[0].Status != "absent" || item.Events[0].ActorUserID == nil || *item.Events[0].ActorUserID != f.owner.UserID || item.Events[0].CreatedAt == "" || item.Events[1].Status != "attended" || item.Events[1].Reason != "Arrived late" || item.Events[1].ActorUserID == nil || *item.Events[1].ActorUserID != f.admin.UserID || item.Events[1].CreatedAt == "" {
		t.Fatalf("events = %+v", item.Events)
	}
	if _, err := f.svc.ClientAttendanceHistory(ctx, reader, f.workspace, f.other.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden client: %v", err)
	}
	if _, err := f.svc.ClientAttendanceHistory(ctx, reader, f.workspace+1, f.client.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("other workspace: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[{"Permission":"clients:read"},{"Permission":"bookings:read"}]' WHERE workspace_id = $1 AND id = 'courtesy-member'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ClientAttendanceHistory(ctx, reader, f.workspace, f.client.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("missing scheduling read: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[{"Permission":"clients:read"},{"Permission":"scheduling_resources:read"}]' WHERE workspace_id = $1 AND id = 'courtesy-member'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ClientAttendanceHistory(ctx, reader, f.workspace, f.client.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("missing bookings read: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"}]' WHERE workspace_id = $1 AND id = 'courtesy-member'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ClientAttendanceHistory(ctx, reader, f.workspace, f.client.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("missing clients read: %v", err)
	}
}
