package catalogclients

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func TestClientBookingsAndQueueBookingsReadOnlyPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	audit := identity.AuditContext{}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "readonly@example.com", Password: "long-enough-password", WorkspaceName: "Manager"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.CreateWorkspace(ctx, manager, identity.WorkspaceCreateInput{Name: "Child"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES ($1, $2, $3, $4)`, child, boot.WorkspaceID, time.Now().UTC().Format(time.RFC3339Nano), `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, boot.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	resources := scheduling.NewService(db, auth)
	resource, err := resources.Create(ctx, actor, child, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	hours := make([]scheduling.WorkingHours, 0, 7)
	for weekday := 0; weekday <= 6; weekday++ {
		hours = append(hours, scheduling.WorkingHours{Weekday: weekday, Start: "09:00", End: "17:00"})
	}
	if err := resources.SetWorkingHours(ctx, actor, child, resource.ID, hours); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, child, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.Postgres, auth, 50).Create(ctx, actor, child, clients.Input{DisplayName: "Acme"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	engagements := engagement.NewService(db, config.Postgres, auth)
	stage, err := engagements.CreateStage(ctx, actor, child, engagement.StageInput{Name: "Open", Kind: "open"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	linked, err := engagements.Create(ctx, actor, child, engagement.Input{Name: "Project", ClientID: client.ID, StageID: stage.ID}, audit)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth, bookingcatalog.NewService(db, auth))

	now := time.Date(2030, 2, 1, 10, 0, 0, 0, time.UTC)
	insert := func(start time.Time, engagementID any, status string) int64 {
		t.Helper()
		var id int64
		if err := db.QueryRowContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			child, resource.ID, entry.ID, start.Format(bookingTimeLayout), start.Add(time.Hour).Format(bookingTimeLayout), status, engagementID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insert(now.Add(-time.Hour), linked.ID, "booked")
	insert(now.Add(time.Hour), linked.ID, "booked")
	session, err := service.CreateGroupSession(ctx, actor, child, resource.ID, entry.ID, now.Add(2*time.Hour), 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state, attendance) VALUES ($1, $2, $3, 'confirmed', 'used', 'attended')`, child, int64(session.ID), client.ID); err != nil {
		t.Fatal(err)
	}
	first, err := service.ClientBookings(ctx, actor, child, client.ID, false, 1, 1, now)
	if err != nil || len(first.Bookings) != 1 || !first.HasNext || !first.Bookings[0].Start.Equal(now.Add(time.Hour)) {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	second, err := service.ClientBookings(ctx, actor, child, client.ID, false, 2, 1, now)
	if err != nil || len(second.Bookings) != 1 || second.HasNext || second.Bookings[0].ID != session.ID || second.Bookings[0].Status != "group" {
		t.Fatalf("second page = %+v, %v", second, err)
	}
	past, err := service.ClientBookings(ctx, actor, child, client.ID, true, 1, 10, now)
	if err != nil || len(past.Bookings) != 1 || !past.Bookings[0].Start.Equal(now.Add(-time.Hour)) {
		t.Fatalf("past = %+v, %v", past, err)
	}

	queueNow := time.Date(2030, 1, 2, 4, 30, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `UPDATE workspaces SET time_zone = 'America/New_York' WHERE id = $1`, child); err != nil {
		t.Fatal(err)
	}
	var readerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1, $2) RETURNING id`, "queue-reader@example.com", queueNow.Format(time.RFC3339Nano)).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"resources:read"},{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"},{"Permission":"catalog_entries:read"},{"Permission":"engagements:read","Conditions":["assigned_to_current_member"]},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]`
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1, 'queue-bookings', 1, 'Queue bookings', '[]', $2)`, child, grants); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, actor, readerID, identity.Member, audit, "queue-bookings"); err != nil {
		t.Fatal(err)
	}
	reader, err := auth.Authorize(ctx, readerID, child, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	insert(queueNow.Add(10*time.Minute), linked.ID, "booked")
	var plainID int64
	if err := db.QueryRowContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES ($1, $2, $3, $4, $5, 'booked') RETURNING id`,
		child, resource.ID, entry.ID, queueNow.Add(15*time.Minute).Format(bookingTimeLayout), queueNow.Add(16*time.Minute).Format(bookingTimeLayout)).Scan(&plainID); err != nil {
		t.Fatal(err)
	}
	items, err := service.QueueBookings(ctx, reader, child, queueNow)
	if err != nil || len(items) != 1 || items[0].ID != bookingcatalog.BookingID(plainID).String() {
		t.Fatalf("queue bookings = %+v, %v", items, err)
	}

	if err := auth.SetManagedFeatureRestriction(ctx, manager, child, "clients", true, audit); err != nil {
		t.Fatal(err)
	}
	if got, err := service.ClientBookings(ctx, actor, child, client.ID, false, 1, 10, now); !errors.Is(err, identity.ErrForbidden) || len(got.Bookings) != 0 {
		t.Fatalf("restricted client bookings = %+v, %v", got, err)
	}
	if got, err := service.QueueBookings(ctx, reader, child, queueNow); !errors.Is(err, identity.ErrForbidden) || len(got) != 0 {
		t.Fatalf("restricted queue bookings = %+v, %v", got, err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, manager, child, "clients", false, audit); err != nil {
		t.Fatal(err)
	}
	if got, err := service.ClientBookings(ctx, actor, child, client.ID, false, 1, 10, now); err != nil || len(got.Bookings) != 2 {
		t.Fatalf("restored client bookings = %+v, %v", got, err)
	}
}
