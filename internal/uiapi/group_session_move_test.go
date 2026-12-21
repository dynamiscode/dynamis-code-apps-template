package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func newGroupMoveUI(t *testing.T) (schedulingFixture, *bookings.Service, string, string) {
	t.Helper()
	f := newSchedulingFixture(t)
	svc := bookings.NewService(f.db, f.auth)
	sched := scheduling.NewService(f.db, f.auth)
	f.handler = New(f.auth, "service-secret", "https://app.example",
		WithScheduling(sched, svc, nil, catalog.NewService(f.db, f.auth, nil)),
		WithGroupScheduling(svc),
	)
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
	hours := `{"hours":[{"weekday":0,"start":"00:00","end":"23:59"},{"weekday":1,"start":"00:00","end":"23:59"},{"weekday":2,"start":"00:00","end":"23:59"},{"weekday":3,"start":"00:00","end":"23:59"},{"weekday":4,"start":"00:00","end":"23:59"},{"weekday":5,"start":"00:00","end":"23:59"},{"weekday":6,"start":"00:00","end":"23:59"}]}`
	if rec := f.request(http.MethodPost, f.path("/"+resource.Resource.ID+"/working-hours"), hours, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("hours: %d %s", rec.Code, rec.Body.String())
	}
	create := f.request(http.MethodPost, f.path("/"+resource.Resource.ID+"/group-sessions"), fmt.Sprintf(`{"entryId":%q,"start":"2026-11-01T01:30","offset":"-04:00","capacity":2}`, f.entryID), f.secret, f.csrf)
	if create.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", create.Code, create.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	return f, svc, resource.Resource.ID, created.ID
}

func TestGroupSessionMoveDSTAndReviewUI(t *testing.T) {
	f, svc, resourceID, bookingID := newGroupMoveUI(t)
	contextRec := f.request(http.MethodGet, f.path("/context"), "", f.secret, "")
	var contextBody struct {
		CanMoveSession bool `json:"canMoveSession"`
		Resources      []struct {
			Bookings []struct {
				Version int64 `json:"version"`
			} `json:"bookings"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(contextRec.Body.Bytes(), &contextBody); err != nil || !contextBody.CanMoveSession || len(contextBody.Resources) != 1 || len(contextBody.Resources[0].Bookings) != 1 || contextBody.Resources[0].Bookings[0].Version != 1 {
		t.Fatalf("move context = %+v, %v (%s)", contextBody, err, contextRec.Body.String())
	}
	path := "/group-sessions/" + bookingID + "/move"
	reviewPath := path + "-review"
	moveBody := func(start, offset string, version int64, key string) string {
		return fmt.Sprintf(`{"resourceId":%q,"start":%q,"offset":%q,"expectedVersion":%d,"idempotencyKey":%q}`, resourceID, start, offset, version, key)
	}
	reviewBody := func(start, offset string, version int64) string {
		return fmt.Sprintf(`{"resourceId":%q,"start":%q,"offset":%q,"expectedVersion":%d}`, resourceID, start, offset, version)
	}
	for _, test := range []struct {
		name, start, offset string
	}{
		{"gap", "2026-03-08T02:30", ""},
		{"ambiguous", "2026-11-01T01:30", ""},
		{"wrong offset", "2026-11-01T01:30", "-06:00"},
	} {
		rec := f.request(http.MethodPost, f.path(reviewPath), reviewBody(test.start, test.offset, 1), f.secret, f.csrf)
		if rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "group-invalid-time" {
			t.Fatalf("review %s: %d %s", test.name, rec.Code, rec.Body.String())
		}
		rec = f.request(http.MethodPost, f.path(path), moveBody(test.start, test.offset, 1, "move-"+test.name), f.secret, f.csrf)
		if rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "group-invalid-time" {
			t.Fatalf("move %s: %d %s", test.name, rec.Code, rec.Body.String())
		}
	}
	if rec := f.request(http.MethodPost, f.path(reviewPath), reviewBody("2026-11-01T01:30", "", 1), "", f.csrf); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing session review = %d", rec.Code)
	}
	if rec := f.request(http.MethodPost, f.path(reviewPath), reviewBody("2026-11-01T01:30", "", 1), f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("missing csrf review = %d", rec.Code)
	}
	viewerSession, err := f.auth.CreateSession(context.Background(), mustViewerID(t, f), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if rec := f.request(http.MethodPost, f.path(reviewPath), reviewBody("2026-11-01T01:30", "-05:00", 1), viewerSession.Secret, viewerSession.CSRFSecret); rec.Code != http.StatusForbidden {
		t.Fatalf("read-only review = %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path(path), moveBody("2026-11-01T01:30", "-05:00", 1, "viewer-move"), viewerSession.Secret, viewerSession.CSRFSecret); rec.Code != http.StatusForbidden {
		t.Fatalf("read-only move = %d %s", rec.Code, rec.Body.String())
	}
	preview := f.request(http.MethodPost, f.path(reviewPath), reviewBody("2026-11-01T01:30", "-05:00", 1), f.secret, f.csrf)
	if preview.Code != http.StatusOK {
		t.Fatalf("review: %d %s", preview.Code, preview.Body.String())
	}
	var previewBody struct {
		BookingID     string `json:"bookingId"`
		NewResourceID string `json:"newResourceId"`
		Reservations  int    `json:"reservations"`
		Version       int64  `json:"version"`
	}
	if err := json.Unmarshal(preview.Body.Bytes(), &previewBody); err != nil || previewBody.BookingID != bookingID || previewBody.Reservations != 0 || previewBody.Version != 1 || previewBody.NewResourceID != resourceID {
		t.Fatalf("preview body = %+v, %v", previewBody, err)
	}
	if rec := f.request(http.MethodPost, f.path(path), moveBody("2026-11-01T01:30", "-05:00", 1, "dst-move-1"), f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("move: %d %s", rec.Code, rec.Body.String())
	}
	replay := f.request(http.MethodPost, f.path(path), moveBody("2026-11-01T01:30", "-05:00", 1, "dst-move-1"), f.secret, f.csrf)
	if replay.Code != http.StatusOK {
		t.Fatalf("replay: %d %s", replay.Code, replay.Body.String())
	}
	stale := f.request(http.MethodPost, f.path(path), moveBody("2026-11-01T03:00", "", 1, "dst-move-stale"), f.secret, f.csrf)
	if stale.Code != http.StatusConflict || decodeProblem(t, stale)["code"] != "session-version-conflict" {
		t.Fatalf("stale move: %d %s", stale.Code, stale.Body.String())
	}
	// Attendance blocks moves through the authenticated route.
	attended, err := svc.CreateGroupSession(context.Background(), f.ownerPrincipal(t), f.owner.WorkspaceID, scheduling.ParseResourceID(resourceID), catalog.ParseEntryID(f.entryID), time.Date(2026, 11, 8, 9, 0, 0, 0, time.UTC), 1)
	if err != nil {
		t.Fatal(err)
	}
	var clientID int64
	if err := f.db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES ($1, 'Attended Client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, f.owner.WorkspaceID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	var reservationID int64
	if err := f.db.QueryRow(`INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, attendance) VALUES ($1, $2, $3, 'confirmed', 'attended') RETURNING id`, f.owner.WorkspaceID, attended.ID, clientID).Scan(&reservationID); err != nil {
		t.Fatal(err)
	}
	_ = reservationID
	attendedVersion := int64(1)
	rec := f.request(http.MethodPost, f.path("/group-sessions/"+attended.ID.String()+"/move"), moveBody("2026-11-08T10:00", "", attendedVersion, "attended-move"), f.secret, f.csrf)
	if rec.Code != http.StatusConflict || decodeProblem(t, rec)["code"] != "session-attendance-recorded" {
		t.Fatalf("attendance move: %d %s", rec.Code, rec.Body.String())
	}
}

func mustViewerID(t *testing.T, f schedulingFixture) identity.UserID {
	t.Helper()
	var id identity.UserID
	if err := f.db.QueryRow(`SELECT id FROM users WHERE email = 'viewer@example.com'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f schedulingFixture) ownerPrincipal(t *testing.T) identity.Principal {
	t.Helper()
	principal, err := f.auth.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, "bookings:update")
	if err != nil {
		t.Fatal(err)
	}
	return principal
}
