package catalogclients

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func TestBookingRouteBindings(t *testing.T) {
	descriptors, err := (&Service{Service: &bookingcatalog.Service{}}).UseCases()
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
		{"scheduling_next_booking_get_v1", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/next-booking", http.StatusOK},
		{"scheduling_bookings_list_v1", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings", http.StatusOK},
		{"scheduling_booking_create_v1", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings", http.StatusCreated},
		{"scheduling_booking_create_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/{resourceId}/bookings", http.StatusCreated},
		{"scheduling_booking_history_get_v1", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings/{bookingId}/history", http.StatusOK},
		{"scheduling_booking_move_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings/{bookingId}/move", http.StatusNoContent},
		{"scheduling_booking_move_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/{resourceId}/bookings/{bookingId}/move", http.StatusOK},
		{"scheduling_booking_status_set_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings/{bookingId}/status", http.StatusNoContent},
		{"scheduling_booking_status_set_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/{resourceId}/bookings/{bookingId}/status", http.StatusOK},
		{"scheduling_booking_engagement_set_v1", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/scheduling/bookings/{bookingId}/engagement", http.StatusNoContent},
		{"scheduling_booking_engagement_set_v1", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/scheduling/bookings/{bookingId}/engagement", http.StatusOK},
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
	next := byID["scheduling_next_booking_get_v1"]
	for _, binding := range next.Routes() {
		if binding.Surface == usecases.SurfaceAPI {
			t.Fatalf("next booking unexpectedly has API route: %s %s", binding.Method, binding.Path)
		}
	}
}

func TestBookingRouteDecoders(t *testing.T) {
	engagementMissing := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/1/scheduling/bookings/b1/engagement", strings.NewReader(`{}`))
	engagementMissing.SetPathValue("bookingId", "b1")
	body, err := bookingRouteObject(engagementMissing, "bookingId")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := body["engagementId"]; ok {
		t.Fatal("raw engagement route unexpectedly has engagementId")
	}
	engagementUI := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/scheduling/bookings/b1/engagement", strings.NewReader(`{}`))
	engagementUI.SetPathValue("bookingId", "b1")
	uiRaw, err := bookingEngagementUIRoute(engagementUI)
	if err != nil {
		t.Fatal(err)
	}
	var decodedEngagement map[string]json.RawMessage
	if err := json.Unmarshal(uiRaw, &decodedEngagement); err != nil {
		t.Fatal(err)
	}
	if string(decodedEngagement["engagementId"]) != "null" || string(decodedEngagement["bookingId"]) != `"b1"` {
		t.Fatalf("ui engagement decode = %s", uiRaw)
	}

	f := newBookingKernelFixture(t)
	if err := scheduling.NewService(f.service.db, f.service.auth).SetTimeZone(context.Background(), f.actor, f.workspace, "America/Bogota"); err != nil {
		t.Fatalf("set time zone: %v", err)
	}
	workspace := strconv.FormatInt(int64(f.workspace), 10)
	create := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/"+workspace+"/scheduling/"+f.resourceID.String()+"/bookings",
		strings.NewReader(`{"entryId":"`+f.entryID.String()+`","start":"2026-12-14T10:00"}`))
	create.SetPathValue("workspaceId", workspace)
	create.SetPathValue("resourceId", f.resourceID.String())
	raw, err := f.service.bookingStartUIRoute(create, "resourceId")
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		ResourceID string    `json:"resourceId"`
		EntryID    string    `json:"entryId"`
		Start      time.Time `json:"start"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	location, err := time.LoadLocation("America/Bogota")
	if err != nil {
		t.Fatal(err)
	}
	expected := time.Date(2026, 12, 14, 10, 0, 0, 0, location)
	if decoded.ResourceID != f.resourceID.String() || decoded.EntryID != f.entryID.String() || !decoded.Start.Equal(expected) {
		t.Fatalf("ui create decode = %s, %+v, want start %s", raw, decoded, expected)
	}
	invalid := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/"+workspace+"/scheduling/"+f.resourceID.String()+"/bookings",
		strings.NewReader(`{"entryId":"`+f.entryID.String()+`","start":"not-a-time"}`))
	invalid.SetPathValue("workspaceId", workspace)
	invalid.SetPathValue("resourceId", f.resourceID.String())
	if _, err := f.service.bookingStartUIRoute(invalid, "resourceId"); err == nil {
		t.Fatal("malformed UI start unexpectedly decoded")
	}
}

func TestBookingHTTPUsesWorkspaceTimeZone(t *testing.T) {
	for _, tc := range []struct {
		name       string
		zone       string
		failQuery  bool
		wantStatus int
	}{
		{"daylight saving", "America/New_York", false, http.StatusCreated},
		{"invalid zone", "Invalid/Zone", false, http.StatusInternalServerError},
		{"query failure", "UTC", true, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newBookingKernelFixture(t)
			if _, err := f.service.db.Exec(`UPDATE workspaces SET time_zone = ? WHERE id = ?`, tc.zone, f.workspace); err != nil {
				t.Fatal(err)
			}
			if tc.failQuery {
				if _, err := f.service.db.Exec(`ALTER TABLE workspaces RENAME COLUMN time_zone TO inaccessible_time_zone`); err != nil {
					t.Fatal(err)
				}
			}
			descriptors, err := f.service.UseCases()
			if err != nil {
				t.Fatal(err)
			}
			registry := usecases.NewRegistry()
			for _, descriptor := range descriptors {
				if err := registry.Register(descriptor); err != nil {
					t.Fatal(err)
				}
			}
			adapter, err := httpadapter.New(registry, f.kernel, usecases.SurfacePrivateUI, usecases.Exposure{}, func(*http.Request) (httpadapter.Authentication, error) {
				return httpadapter.Authentication{Actor: f.actor, WorkspaceID: f.workspace, PrincipalKind: usecases.PrincipalUser}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			if err := adapter.Register(mux); err != nil {
				t.Fatal(err)
			}
			path := "/_internal/ui/v1/workspaces/" + strconv.FormatInt(int64(f.workspace), 10) + "/scheduling/" + f.resourceID.String() + "/bookings"
			body := `{"entryId":"` + f.entryID.String() + `","start":"2026-07-13T10:00"}`
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
			if response.Code != tc.wantStatus {
				t.Fatalf("booking = %d %s, want %d", response.Code, response.Body.String(), tc.wantStatus)
			}
			if tc.failQuery && strings.Contains(response.Body.String(), "time_zone") {
				t.Fatalf("booking leaked storage details: %s", response.Body.String())
			}
			if tc.wantStatus == http.StatusCreated {
				var result struct {
					Data struct {
						Start time.Time `json:"start"`
					} `json:"data"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || !result.Data.Start.Equal(time.Date(2026, 7, 13, 14, 0, 0, 0, time.UTC)) {
					t.Fatalf("booking start = %s, %v", response.Body.String(), err)
				}
			}
		})
	}
}
