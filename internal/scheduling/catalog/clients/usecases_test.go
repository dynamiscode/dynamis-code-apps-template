package catalogclients

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestBookingUseCaseMetadata(t *testing.T) {
	descriptors, err := (&Service{Service: &bookingcatalog.Service{}}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{
		"scheduling_next_booking_get_v1", "scheduling_bookings_list_v1",
		"scheduling_booking_create_v1", "scheduling_booking_history_get_v1",
		"scheduling_booking_move_v1", "scheduling_booking_status_set_v1",
		"scheduling_booking_engagement_set_v1",
	}
	if len(descriptors) != len(ids) {
		t.Fatalf("got %d descriptors, want %d", len(descriptors), len(ids))
	}
	registry := usecases.NewRegistry()
	for i, descriptor := range descriptors {
		if descriptor.ID != ids[i] {
			t.Fatalf("descriptor %d = %q, want %q", i, descriptor.ID, ids[i])
		}
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
		if descriptor.Batch != nil {
			t.Fatalf("%s unexpectedly declares batch metadata", descriptor.ID)
		}
		if descriptor.Risk == usecases.RiskWrite && descriptor.Propose() == nil {
			t.Fatalf("%s has no proposal handler", descriptor.ID)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	next, _ := registry.Get(ids[0])
	if next.Supports(usecases.SurfaceAPI) || !next.Supports(usecases.SurfacePrivateUI) || !next.Supports(usecases.SurfaceAssistant) || next.DefaultSurfaces[0] != usecases.SurfacePrivateUI {
		t.Fatalf("next booking surfaces = %v defaults=%v", next.SupportedSurfaces, next.DefaultSurfaces)
	}
	for _, descriptor := range descriptors[1:] {
		if !descriptor.Supports(usecases.SurfaceAPI) || !descriptor.Supports(usecases.SurfacePrivateUI) || !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s must support API, private UI, and assistant", descriptor.ID)
		}
	}
}

type bookingKernelFixture struct {
	kernel     *usecases.Kernel
	service    *Service
	actor      identity.Principal
	workspace  identity.WorkspaceID
	ownerID    identity.UserID
	resourceID scheduling.ResourceID
	entryID    catalog.EntryID
	engagement engagement.ID
}

func newBookingKernelFixture(t *testing.T) bookingKernelFixture {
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
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "booking-use-case@example.com", Password: "long-enough-password", WorkspaceName: "Bookings"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "bookings:create")
	if err != nil {
		t.Fatal(err)
	}
	resources := scheduling.NewService(db, auth)
	resource, err := resources.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	hours := make([]scheduling.WorkingHours, 0, 7)
	for weekday := 0; weekday <= 6; weekday++ {
		hours = append(hours, scheduling.WorkingHours{Weekday: weekday, Start: "09:00", End: "17:00"})
	}
	if err := resources.SetWorkingHours(ctx, actor, owner.WorkspaceID, resource.ID, hours); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.SQLite, auth, 0).Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: "Acme"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	engagements := engagement.NewService(db, config.SQLite, auth)
	stage, err := engagements.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	linked, err := engagements.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: "Project", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth, bookingcatalog.NewService(db, auth))
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	return bookingKernelFixture{
		kernel: kernel, service: service, actor: actor, workspace: owner.WorkspaceID, ownerID: owner.UserID,
		resourceID: resource.ID, entryID: entry.ID, engagement: linked.ID,
	}
}

func bookingExecute(t *testing.T, kernel *usecases.Kernel, actor identity.Principal, surface usecases.Surface, kind usecases.PrincipalKind, useCase string, workspace identity.WorkspaceID, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: useCase, Surface: surface, PrincipalKind: kind,
		Actor: actor, WorkspaceID: workspace, Input: raw,
	})
}

func TestBookingUseCasesThroughKernel(t *testing.T) {
	f := newBookingKernelFixture(t)
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), now.Day()+1, 9, 0, 0, 0, time.UTC)
	engagementID := f.engagement.String()

	created, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_booking_create_v1", f.workspace, bookingCreateInput{
			ResourceID: f.resourceID.String(), EntryID: f.entryID.String(),
			Start: start, EngagementID: &engagementID,
		})
	if err != nil {
		t.Fatalf("create booking: %v", err)
	}
	createdView, ok := created.Data.(bookingView)
	if !ok || createdView.ID == "" || createdView.EngagementID == nil || *createdView.EngagementID != engagementID || createdView.Status != "booked" {
		t.Fatalf("created booking = %#v", created.Data)
	}
	bookingID := createdView.ID
	if created.Reference == nil || created.Reference.Type != "scheduling_booking" || created.Reference.ID != bookingID {
		t.Fatalf("create reference = %+v", created.Reference)
	}

	listed, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_bookings_list_v1", f.workspace, bookingListInput{ResourceID: f.resourceID.String()})
	if err != nil {
		t.Fatal(err)
	}
	list, ok := listed.Data.(bookingListView)
	if !ok || list.TimeZone == "" || len(list.Bookings) != 1 || list.Bookings[0].ID != bookingID || list.Bookings[0].EngagementID == nil || *list.Bookings[0].EngagementID != engagementID {
		t.Fatalf("listed bookings = %#v", listed.Data)
	}

	next, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfacePrivateUI, usecases.PrincipalUser,
		"scheduling_next_booking_get_v1", f.workspace, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	nextView, ok := next.Data.(*nextBookingView)
	if !ok || nextView == nil || nextView.ID != bookingID || nextView.ResourceName != "Room" || nextView.EngagementLabel == "" {
		t.Fatalf("next booking = %#v", next.Data)
	}

	movedStart := start.Add(time.Hour)
	proposal, err := f.kernel.Propose(context.Background(), usecases.Request{
		UseCase: "scheduling_booking_move_v1", Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalAPIToken,
		Actor: f.actor, WorkspaceID: f.workspace,
		Input: json.RawMessage(`{"resourceId":"` + f.resourceID.String() + `","bookingId":"` + bookingID + `","start":"` + movedStart.Format(time.RFC3339) + `"}`),
	})
	if err != nil {
		t.Fatalf("propose move: %v", err)
	}
	if p, ok := proposal.(workspacetools.Proposal); !ok || p.TargetType != "scheduling_booking" || p.PreconditionHash == "" {
		t.Fatalf("move proposal = %#v", proposal)
	}
	if _, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_booking_move_v1", f.workspace, bookingMoveInput{
			ResourceID: f.resourceID.String(), BookingID: bookingID, Start: movedStart,
		}); err != nil {
		t.Fatalf("move booking: %v", err)
	}
	history, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_booking_history_get_v1", f.workspace, bookingHistoryInput{
			ResourceID: f.resourceID.String(), BookingID: bookingID,
		})
	if err != nil {
		t.Fatal(err)
	}
	moves, ok := history.Data.([]bookingMoveView)
	if !ok || len(moves) != 1 || moves[0].ActorID != f.ownerID.String() || !moves[0].OldStart.Equal(start) || !moves[0].NewStart.Equal(movedStart) {
		t.Fatalf("booking history = %#v", history.Data)
	}

	if _, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_booking_engagement_set_v1", f.workspace, bookingEngagementInput{BookingID: bookingID}); err != nil {
		t.Fatalf("clear engagement: %v", err)
	}
	listed, err = bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_bookings_list_v1", f.workspace, bookingListInput{ResourceID: f.resourceID.String()})
	if err != nil {
		t.Fatal(err)
	}
	if list := listed.Data.(bookingListView); list.Bookings[0].EngagementID != nil {
		t.Fatalf("engagement not cleared: %#v", list.Bookings[0])
	}
	if _, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_booking_engagement_set_v1", f.workspace, bookingEngagementInput{BookingID: bookingID, EngagementID: &engagementID}); err != nil {
		t.Fatalf("link engagement: %v", err)
	}

	if _, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_booking_status_set_v1", f.workspace, bookingStatusInput{
			ResourceID: f.resourceID.String(), BookingID: bookingID, Status: "done",
		}); err != nil {
		t.Fatalf("set booking status: %v", err)
	}
	if _, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_booking_status_set_v1", f.workspace, bookingStatusInput{
			ResourceID: f.resourceID.String(), BookingID: bookingID, Status: "cancelled",
		}); !errors.Is(err, bookingcatalog.ErrInvalidTransition) || !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("terminal status change error = %v", err)
	}

	if _, err := bookingExecute(t, f.kernel, f.actor, usecases.SurfaceAPI, usecases.PrincipalAPIToken,
		"scheduling_bookings_list_v1", f.workspace+1, bookingListInput{ResourceID: f.resourceID.String()}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace booking list error = %v", err)
	}
}
