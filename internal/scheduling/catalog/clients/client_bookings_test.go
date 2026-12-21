package catalogclients

import (
	"context"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestClientBookingsAuthorizedPaginationAndIsolation(t *testing.T) {
	f := newBookingKernelFixture(t)
	ctx := context.Background()
	var clientID clients.ClientID
	if err := f.service.db.QueryRowContext(ctx, `SELECT client_id FROM engagements WHERE workspace_id = ? AND id = ?`, f.workspace, f.engagement).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, entry := range []struct {
		start  time.Time
		linked bool
	}{
		{now.Add(-time.Hour), true}, {now.Add(time.Hour), true}, {now.Add(2 * time.Hour), false}, {now.Add(3 * time.Hour), true},
	} {
		var engagement any
		if entry.linked {
			engagement = f.engagement
		}
		if _, err := f.service.db.ExecContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES (?, ?, ?, ?, ?, 'booked', ?)`, f.workspace, f.resourceID, f.entryID, entry.start.Format(bookingTimeLayout), entry.start.Add(time.Hour).Format(bookingTimeLayout), engagement); err != nil {
			t.Fatal(err)
		}
	}
	first, err := f.service.ClientBookings(ctx, f.actor, f.workspace, clientID, false, 1, 1, now)
	if err != nil || len(first.Bookings) != 1 || !first.HasNext || !first.Bookings[0].Start.Equal(now.Add(time.Hour)) {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	second, err := f.service.ClientBookings(ctx, f.actor, f.workspace, clientID, false, 2, 1, now)
	if err != nil || len(second.Bookings) != 1 || second.HasNext || !second.Bookings[0].Start.Equal(now.Add(3*time.Hour)) {
		t.Fatalf("second page = %+v, %v", second, err)
	}
	past, err := f.service.ClientBookings(ctx, f.actor, f.workspace, clientID, true, 1, 10, now)
	if err != nil || len(past.Bookings) != 1 || !past.Bookings[0].Start.Equal(now.Add(-time.Hour)) {
		t.Fatalf("past = %+v, %v", past, err)
	}
	var readerID identity.UserID
	if err := f.service.db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "booking-reader@example.com", now.Format(time.RFC3339Nano)).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'booking-reader', 1, 'Booking reader', '[]', '[{"Permission":"resources:read"},{"Permission":"clients:read"},{"Permission":"engagements:read"},{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"}]')`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if err := f.service.auth.AddMember(ctx, f.actor, readerID, identity.Member, identity.AuditContext{}, "booking-reader"); err != nil {
		t.Fatal(err)
	}
	reader, err := f.service.auth.Authorize(ctx, readerID, f.workspace, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	visible, err := f.service.ClientBookings(ctx, reader, f.workspace, clientID, false, 1, 10, now)
	if err != nil || len(visible.Bookings) != 2 {
		t.Fatalf("reader bookings = %+v, %v", visible, err)
	}
	if _, err := f.service.db.ExecContext(ctx, `UPDATE workspace_roles SET version = version + 1, grants = '[{"Permission":"resources:read"},{"Permission":"clients:read"}]' WHERE workspace_id = ? AND id = 'booking-reader'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if got, err := f.service.ClientBookings(ctx, reader, f.workspace, clientID, false, 1, 10, now); err == nil || len(got.Bookings) != 0 {
		t.Fatalf("revoked reader = %+v, %v", got, err)
	}

	other, err := f.service.auth.CreateWorkspace(ctx, f.actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.service.auth.Authorize(ctx, f.ownerID, other, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := f.service.ClientBookings(ctx, otherActor, other, clientID, false, 1, 10, now); err == nil || len(got.Bookings) != 0 {
		t.Fatalf("cross-workspace = %+v, %v", got, err)
	}
}

func TestClientBookingsIncludeGroupSessionReservations(t *testing.T) {
	f := newBookingKernelFixture(t)
	ctx := context.Background()
	var clientID clients.ClientID
	if err := f.service.db.QueryRowContext(ctx, `SELECT client_id FROM engagements WHERE workspace_id = ? AND id = ?`, f.workspace, f.engagement).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2030, 2, 1, 10, 0, 0, 0, time.UTC)
	session, err := f.service.CreateGroupSession(ctx, f.actor, f.workspace, f.resourceID, f.entryID, start, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateGroupSession(ctx, f.actor, f.workspace, f.resourceID, f.entryID, start.Add(2*time.Hour), 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state, attendance) VALUES (?, ?, ?, 'confirmed', 'used', 'attended')`, f.workspace, int64(session.ID), clientID); err != nil {
		t.Fatal(err)
	}
	page, err := f.service.ClientBookings(ctx, f.actor, f.workspace, clientID, false, 1, 10, start.Add(-time.Hour))
	if err != nil || len(page.Bookings) != 1 {
		t.Fatalf("group session bookings = %+v, %v", page, err)
	}
	if page.Bookings[0].ID != session.ID || page.Bookings[0].Status != "group" || page.Bookings[0].ResourceName != "Room" {
		t.Fatalf("group session booking = %+v", page.Bookings[0])
	}
}
