package scheduling

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestSchedulingResourceRouteBindings(t *testing.T) {
	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	type expected struct {
		descriptor string
		surface    usecases.Surface
		method     string
		path       string
		status     int
	}
	want := []expected{
		{"scheduling_resources_list_v1", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/scheduling/resources", http.StatusOK},
		{"scheduling_resources_list_v1", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling", http.StatusOK},
		{"scheduling_resource_create_v1", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/scheduling/resources", http.StatusCreated},
		{"scheduling_resource_create_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling", http.StatusCreated},
		{"scheduling_resource_update_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}", http.StatusNoContent},
		{"scheduling_resource_update_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/{resourceId}/edit", http.StatusOK},
		{"scheduling_hours_set_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/working-hours", http.StatusNoContent},
		{"scheduling_hours_set_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/{resourceId}/working-hours", http.StatusOK},
		{"scheduling_timezone_set_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/scheduling/time-zone", http.StatusNoContent},
		{"scheduling_timezone_set_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/time-zone", http.StatusOK},
	}
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		byID[descriptor.ID] = descriptor
	}
	for _, row := range want {
		descriptor, ok := byID[row.descriptor]
		if !ok {
			t.Fatalf("missing descriptor %q", row.descriptor)
		}
		found := false
		for _, binding := range descriptor.Routes() {
			if binding.Surface == row.surface && binding.Method == row.method && binding.Path == row.path {
				found = true
				if binding.SuccessStatus != row.status {
					t.Fatalf("%s %s %s status = %d, want %d", row.descriptor, row.surface, row.path, binding.SuccessStatus, row.status)
				}
				if binding.DecodeRequest == nil {
					t.Fatalf("%s %s %s has no decoder", row.descriptor, row.surface, row.path)
				}
			}
		}
		if !found {
			t.Fatalf("%s missing route %s %s %s", row.descriptor, row.surface, row.method, row.path)
		}
	}
}

func TestSchedulingResourceRouteDecoders(t *testing.T) {
	update := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/1/scheduling/resources/r1", strings.NewReader(`{"name":"Room"}`))
	update.SetPathValue("resourceId", "r1")
	body, err := schedulingRouteObject(update, "resourceId")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var merged struct {
		ResourceID string `json:"resourceId"`
		Name       string `json:"name"`
	}
	if err := json.Unmarshal(encoded, &merged); err != nil || merged.ResourceID != "r1" || merged.Name != "Room" {
		t.Fatalf("update route decode = %s, %+v, %v", encoded, merged, err)
	}

	hoursUI := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/scheduling/r1/working-hours",
		strings.NewReader(`{"hours":[{"weekday":1,"start":"09:00","end":"17:00"},{"weekday":0,"start":"","end":""}]}`))
	hoursUI.SetPathValue("resourceId", "r1")
	raw, err := schedulingHoursUIRoute(hoursUI)
	if err != nil {
		t.Fatal(err)
	}
	var hoursInput schedulingHoursInput
	if err := json.Unmarshal(raw, &hoursInput); err != nil || hoursInput.ResourceID != "r1" || len(hoursInput.Hours) != 1 || hoursInput.Hours[0].Start != "09:00" {
		t.Fatalf("hours ui decode = %s, %+v, %v", raw, hoursInput, err)
	}
	emptyHours := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/scheduling/r1/working-hours", strings.NewReader(`{}`))
	emptyHours.SetPathValue("resourceId", "r1")
	raw, err = schedulingHoursUIRoute(emptyHours)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &hoursInput); err != nil || hoursInput.Hours == nil || len(hoursInput.Hours) != 0 {
		t.Fatalf("empty hours ui decode = %s, %+v, %v", raw, hoursInput, err)
	}
}
