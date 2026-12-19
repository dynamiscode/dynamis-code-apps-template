package catalogclients

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func TestQueueBookingsAuthorizationAndLocalDay(t *testing.T) {
	f := newBookingKernelFixture(t)
	ctx := context.Background()
	now := time.Date(2030, 1, 2, 4, 30, 0, 0, time.UTC)
	if _, err := f.service.db.ExecContext(ctx, `UPDATE workspaces SET time_zone = 'America/New_York' WHERE id = ?`, f.workspace); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := f.service.db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "queue-bookings@example.com", now.Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"resources:read"},{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"},{"Permission":"catalog_entries:read"},{"Permission":"engagements:read","Conditions":["assigned_to_current_member"]},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]`
	if _, err := f.service.db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'queue-bookings', 1, 'Queue bookings', '[]', ?)`, f.workspace, grants); err != nil {
		t.Fatal(err)
	}
	if err := f.service.auth.AddMember(ctx, f.actor, user, identity.Member, identity.AuditContext{}, "queue-bookings"); err != nil {
		t.Fatal(err)
	}
	reader, err := f.service.auth.Authorize(ctx, user, f.workspace, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	var linkedID, plainID int64
	insert := func(start time.Time, link any, status string) int64 {
		t.Helper()
		var id int64
		if err := f.service.db.QueryRowContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`, f.workspace, f.resourceID, f.entryID, start.Format(bookingTimeLayout), start.Add(time.Minute).Format(bookingTimeLayout), status, link).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	linkedID = insert(now.Add(10*time.Minute), f.engagement, "booked")
	plainID = insert(now.Add(15*time.Minute), nil, "booked")
	insert(now.Add(-time.Minute), nil, "booked")
	insert(now.Add(30*time.Minute), nil, "booked")
	insert(now.Add(20*time.Minute), nil, "cancelled")
	items, err := f.service.QueueBookings(ctx, reader, f.workspace, now)
	if err != nil || len(items) != 1 || items[0].ID != bookingcatalog.BookingID(plainID).String() {
		t.Fatalf("hidden linked booking or local day: %+v, %v", items, err)
	}
	if _, err := f.service.db.ExecContext(ctx, `UPDATE engagements SET assignee_id = ? WHERE workspace_id = ? AND id = ?`, user, f.workspace, f.engagement); err != nil {
		t.Fatal(err)
	}
	items, err = f.service.QueueBookings(ctx, reader, f.workspace, now)
	if err != nil || len(items) != 1 || items[0].ID != bookingcatalog.BookingID(plainID).String() {
		t.Fatalf("hidden client: %+v, %v", items, err)
	}
	if _, err := f.service.db.ExecContext(ctx, `UPDATE clients SET created_by_user_id = ? WHERE workspace_id = ? AND id = (SELECT client_id FROM engagements WHERE workspace_id = ? AND id = ?)`, user, f.workspace, f.workspace, f.engagement); err != nil {
		t.Fatal(err)
	}
	items, err = f.service.QueueBookings(ctx, reader, f.workspace, now)
	if err != nil || len(items) != 2 || items[0].ID != bookingcatalog.BookingID(linkedID).String() || items[1].ID != bookingcatalog.BookingID(plainID).String() {
		t.Fatalf("authorized bookings: %+v, %v", items, err)
	}
	other, err := f.service.auth.CreateWorkspace(ctx, f.actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.service.auth.Authorize(ctx, f.ownerID, other, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	items, err = f.service.QueueBookings(ctx, otherActor, other, now)
	if (err != nil && !errors.Is(err, identity.ErrForbidden)) || len(items) != 0 {
		t.Fatalf("cross-workspace bookings: %+v, %v", items, err)
	}
	if _, err := f.service.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[]', version = version + 1 WHERE workspace_id = ? AND id = 'queue-bookings'`, f.workspace); err != nil {
		t.Fatal(err)
	}
	if items, err = f.service.QueueBookings(ctx, reader, f.workspace, now); err == nil || len(items) != 0 {
		t.Fatalf("revoked booking read: %+v, %v", items, err)
	}
}
