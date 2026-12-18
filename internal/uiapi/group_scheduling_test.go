package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func TestGroupSchedulingAuthorizationAndLocalTime(t *testing.T) {
	f := newSchedulingFixture(t)
	svc := bookings.NewService(f.db, f.auth)
	f.handler = New(f.auth, "service-secret", "https://app.example", WithScheduling(scheduling.NewService(f.db, f.auth), svc, nil, catalog.NewService(f.db, f.auth, nil)), WithGroupScheduling(svc))
	if rec := f.request(http.MethodPost, f.path("/time-zone"), `{"timeZone":"America/New_York"}`, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("zone: %d %s", rec.Code, rec.Body.String())
	}
	rec := f.request(http.MethodPost, f.path(""), `{"name":"Room"}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("resource: %d %s", rec.Code, rec.Body.String())
	}
	var resource struct {
		Resource struct {
			ID string `json:"id"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resource); err != nil {
		t.Fatal(err)
	}
	resourceID := resource.Resource.ID
	rec = f.request(http.MethodPost, f.path("/"+resourceID+"/working-hours"), `{"hours":[{"weekday":0,"start":"00:00","end":"23:59"}]}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("hours: %d %s", rec.Code, rec.Body.String())
	}
	path := f.path("/" + resourceID + "/group-sessions")
	request := func(start, offset string, capacity int, secret, csrf string) int {
		return f.request(http.MethodPost, path, fmt.Sprintf(`{"entryId":%q,"start":%q,"offset":%q,"capacity":%d}`, f.entryID, start, offset, capacity), secret, csrf).Code
	}
	if got := request("2026-03-08T02:30", "", 1, f.secret, f.csrf); got != 422 {
		t.Fatalf("gap = %d", got)
	}
	if got := request("2026-11-01T01:30", "", 1, f.secret, f.csrf); got != 422 {
		t.Fatalf("ambiguity = %d", got)
	}
	if got := request("2026-11-01T01:30", "-06:00", 1, f.secret, f.csrf); got != 422 {
		t.Fatalf("wrong offset = %d", got)
	}
	if got := request("2026-11-01T01:30", "-04:00", 10001, f.secret, f.csrf); got != 422 {
		t.Fatalf("capacity = %d", got)
	}
	if got := request("2026-11-01T01:30", "-04:00", 1, f.secret, ""); got != 403 {
		t.Fatalf("missing csrf = %d", got)
	}
	var viewer identity.UserID
	if err := f.db.QueryRowContext(context.Background(), `SELECT id FROM users WHERE email = 'viewer@example.com'`).Scan(&viewer); err != nil {
		t.Fatal(err)
	}
	viewerSession, err := f.auth.CreateSession(context.Background(), viewer, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if got := request("2026-11-01T01:30", "-04:00", 1, viewerSession.Secret, viewerSession.CSRFSecret); got != 403 {
		t.Fatalf("read-only create = %d", got)
	}
	if got := request("2026-11-01T01:30", "-04:00", 1, f.secret, f.csrf); got != 201 {
		t.Fatalf("first occurrence = %d", got)
	}
	if got := request("2026-11-01T01:30", "-04:00", 1, f.secret, f.csrf); got != 422 {
		t.Fatalf("overlap = %d", got)
	}
	var count int
	if err := f.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM scheduling_group_sessions WHERE workspace_id = $1`, f.owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("sessions = %d, %v", count, err)
	}
	viewerContext := f.context(t, viewerSession.Secret)
	if !viewerContext.ReadOnly || len(viewerContext.Resources) != 1 || len(viewerContext.Resources[0].Bookings) != 1 || viewerContext.Resources[0].Bookings[0].Status != "group" {
		t.Fatalf("viewer context: %+v", viewerContext)
	}
	bookingID := viewerContext.Resources[0].Bookings[0].ID
	capacityPath := f.path("/group-sessions/" + bookingID + "/capacity")
	if rec := f.request(http.MethodPost, capacityPath, `{"capacity":2}`, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("raise capacity: %d %s", rec.Code, rec.Body.String())
	}
	for _, name := range []string{"First", "Second"} {
		var clientID int64
		if err := f.db.QueryRowContext(context.Background(), `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES ($1, $2, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, f.owner.WorkspaceID, name).Scan(&clientID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(context.Background(), `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES ($1, $2, $3, 'confirmed')`, f.owner.WorkspaceID, bookings.ParseBookingID(bookingID), clientID); err != nil {
			t.Fatal(err)
		}
	}
	if rec := f.request(http.MethodPost, capacityPath, `{"capacity":1}`, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "group-occupied" {
		t.Fatalf("occupied capacity: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, f.path("/context"), "", viewerSession.Secret, "")
	var state struct {
		Resources []struct {
			Bookings []struct {
				Capacity  int  `json:"capacity"`
				Confirmed int  `json:"confirmed"`
				CanMove   bool `json:"canMove"`
			} `json:"bookings"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(state.Resources) != 1 || len(state.Resources[0].Bookings) != 1 || state.Resources[0].Bookings[0].Capacity != 2 || state.Resources[0].Bookings[0].Confirmed != 2 || state.Resources[0].Bookings[0].CanMove {
		t.Fatalf("full session: %d %+v", rec.Code, state)
	}
	rosterPath := f.path("/group-sessions/" + bookingID + "/roster")
	if rec := f.request(http.MethodGet, rosterPath, "", viewerSession.Secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("restricted roster: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodGet, rosterPath, "", f.secret, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "First") || !strings.Contains(rec.Body.String(), "Second") {
		t.Fatalf("authorized roster: %d %s", rec.Code, rec.Body.String())
	}
}
