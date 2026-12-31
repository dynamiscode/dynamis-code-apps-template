package scheduling

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestSchedulingUseCaseMetadata(t *testing.T) {
	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{
		"scheduling_resources_list", "scheduling_resource_create",
		"scheduling_resource_update", "scheduling_hours_set", "scheduling_timezone_set",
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
		if !descriptor.Supports(usecases.SurfaceAPI) || !descriptor.Supports(usecases.SurfacePrivateUI) || !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s must support API, private UI, and assistant", descriptor.ID)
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
}

func schedulingKernelFixture(t *testing.T) (*usecases.Kernel, identity.Principal, identity.WorkspaceID, identity.UserID) {
	t.Helper()
	ctx := context.Background()
	db := testdb.SQLite(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scheduling-use-case@example.com", Password: "long-enough-password", WorkspaceName: "Scheduling"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:read")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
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
	return kernel, actor, owner.WorkspaceID, owner.UserID
}

func schedulingExecute(t *testing.T, kernel *usecases.Kernel, actor identity.Principal, useCase string, workspace identity.WorkspaceID, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: useCase, Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalAPIToken,
		Actor: actor, WorkspaceID: workspace, Input: raw,
	})
}

func TestSchedulingUseCasesThroughKernel(t *testing.T) {
	kernel, actor, workspace, ownerID := schedulingKernelFixture(t)
	ownerIDText := ownerID.String()
	created, err := schedulingExecute(t, kernel, actor, "scheduling_resource_create", workspace, schedulingResourceCreateInput{
		Name: "Consultation Room", UserID: &ownerIDText,
	})
	if err != nil {
		t.Fatalf("create resource: %v", err)
	}
	resource, ok := created.Data.(schedulingResourceView)
	if !ok || resource.ID == "" || resource.Name != "Consultation Room" || resource.UserID == nil || *resource.UserID != ownerIDText || resource.WorkingHours == nil {
		t.Fatalf("created resource = %#v", created.Data)
	}
	if created.Reference == nil || created.Reference.Type != "scheduling_resource" || created.Reference.ID != resource.ID {
		t.Fatalf("create reference = %+v", created.Reference)
	}

	listed, err := schedulingExecute(t, kernel, actor, "scheduling_resources_list", workspace, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	view, ok := listed.Data.(schedulingResourcesView)
	if !ok || view.TimeZone == "" || len(view.Resources) != 1 || view.Resources[0].ID != resource.ID {
		t.Fatalf("listed resources = %#v", listed.Data)
	}

	proposal, err := kernel.Propose(context.Background(), usecases.Request{
		UseCase: "scheduling_resource_update", Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalAPIToken,
		Actor: actor, WorkspaceID: workspace,
		Input: json.RawMessage(`{"resourceId":"` + resource.ID + `","name":"Team Room"}`),
	})
	if err != nil {
		t.Fatalf("propose update: %v", err)
	}
	if p, ok := proposal.(workspacetools.Proposal); !ok || p.TargetType != "scheduling_resource" || p.PreconditionHash == "" {
		t.Fatalf("update proposal = %#v", proposal)
	}
	if _, err := schedulingExecute(t, kernel, actor, "scheduling_resource_update", workspace, schedulingResourceUpdateInput{
		ResourceID: resource.ID, Name: "Team Room",
	}); err != nil {
		t.Fatalf("update resource: %v", err)
	}

	hours := []WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}
	if _, err := schedulingExecute(t, kernel, actor, "scheduling_hours_set", workspace, schedulingHoursInput{
		ResourceID: resource.ID, Hours: hours, Expected: &HoursSnapshot{TimeZone: view.TimeZone, Hours: []WorkingHours{}},
	}); err != nil {
		t.Fatalf("set hours: %v", err)
	}
	for _, stale := range []HoursSnapshot{
		{TimeZone: view.TimeZone, Hours: []WorkingHours{}},
		{TimeZone: view.TimeZone, Hours: []WorkingHours{{Weekday: 1, Start: "08:00", End: "17:00"}}},
		{TimeZone: "Pacific/Auckland", Hours: hours},
		{TimeZone: view.TimeZone, ReplaceHidden: true, Hours: []WorkingHours{}},
	} {
		if _, err := schedulingExecute(t, kernel, actor, "scheduling_hours_set", workspace, schedulingHoursInput{
			ResourceID: resource.ID, Hours: []WorkingHours{}, Expected: &stale,
		}); !errors.Is(err, ErrHoursChanged) {
			t.Fatalf("stale week %v should not clear the schedule: %v", stale, err)
		}
	}
	if _, err := schedulingExecute(t, kernel, actor, "scheduling_hours_set", workspace, schedulingHoursInput{
		ResourceID: resource.ID, Hours: []WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}, {Weekday: 1, Start: "16:00", End: "18:00"}},
	}); !errors.Is(err, ErrInvalidInput) || !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("overlapping hours error = %v", err)
	}
	if _, err := schedulingExecute(t, kernel, actor, "scheduling_timezone_set", workspace, schedulingTimeZoneInput{TimeZone: "America/New_York"}); err != nil {
		t.Fatalf("set time zone: %v", err)
	}
	if _, err := schedulingExecute(t, kernel, actor, "scheduling_timezone_set", workspace, schedulingTimeZoneInput{TimeZone: "Not/AZone"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid time zone error = %v", err)
	}

	listed, err = schedulingExecute(t, kernel, actor, "scheduling_resources_list", workspace, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	view = listed.Data.(schedulingResourcesView)
	if view.TimeZone != "America/New_York" || len(view.Resources) != 1 || view.Resources[0].Name != "Team Room" || len(view.Resources[0].WorkingHours) != 1 {
		t.Fatalf("updated resources = %#v", view)
	}

	if _, err := schedulingExecute(t, kernel, actor, "scheduling_resources_list", workspace+1, struct{}{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace list error = %v", err)
	}
	if _, err := schedulingExecute(t, kernel, actor, "scheduling_resource_create", workspace+1, schedulingResourceCreateInput{Name: "Foreign"}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace create error = %v", err)
	}
}
