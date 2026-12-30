package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	catalogscheduling "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type schedulingFixture struct {
	handler      http.Handler
	auth         *identity.Service
	db           *sql.DB
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	viewerSecret string
	entryID      string
}

func newSchedulingFixture(t *testing.T) schedulingFixture {
	t.Helper()
	service, db := testIdentity(t)
	return newSchedulingFixtureFor(t, service, db)
}

func newSchedulingFixtureFor(t *testing.T, service *identity.Service, db *sql.DB) schedulingFixture {
	t.Helper()
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("owner-session: %v", err)
	}
	handler := New(service, "service-secret", "https://app.example",
		WithScheduling(scheduling.NewService(db, service), catalogscheduling.NewService(db, service), nil, catalog.NewService(db, service, nil)))

	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1, 'schedule-reader', 1, 'Schedule reader', '[]', '[{"Permission":"scheduling_resources:read"},{"Permission":"bookings:read"},{"Permission":"working_hours:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatalf("viewer-role-seed: %v", err)
	}
	var viewerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1, '2026-01-01T00:00:00Z') RETURNING id`, "viewer@example.com").Scan(&viewerID); err != nil {
		t.Fatalf("viewer-user-row: %v", err)
	}
	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("inviter: %v", err)
	}
	if err := service.AddMember(ctx, ownerActor, viewerID, identity.Member, identity.AuditContext{}, "schedule-reader"); err != nil {
		t.Fatalf("viewer-member: %v", err)
	}
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("viewer-session: %v", err)
	}
	principal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "catalog_entries:create")
	if err != nil {
		t.Fatalf("catalog-actor: %v", err)
	}
	duration := 60
	entry, err := catalog.NewService(db, service, nil).Create(ctx, principal, owner.WorkspaceID, "Consult", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatalf("catalog-entry-seed: %v", err)
	}
	return schedulingFixture{
		handler: handler, auth: service, db: db, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret, viewerSecret: viewerSession.Secret,
		entryID: entry.ID.String(),
	}
}

func (f schedulingFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, request)
	return rec
}

func (f schedulingFixture) path(suffix string, workspaceID ...identity.WorkspaceID) string {
	ws := f.owner.WorkspaceID
	if len(workspaceID) > 0 {
		ws = workspaceID[0]
	}
	return fmt.Sprintf("/workspaces/%d/scheduling%s", ws, suffix)
}

type schedulingContextBody struct {
	SchedulingEnabled bool   `json:"schedulingEnabled"`
	TimeZone          string `json:"timeZone"`
	CanReadResources  bool   `json:"canReadResources"`
	CanCreateResource bool   `json:"canCreateResource"`
	CanUpdateHours    bool   `json:"canUpdateHours"`
	CanCreateBooking  bool   `json:"canCreateBooking"`
	ReadOnly          bool   `json:"readOnly"`
	Entries           []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"entries"`
	Resources []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		WorkingHours []struct {
			Weekday int    `json:"weekday"`
			Start   string `json:"start"`
			End     string `json:"end"`
		} `json:"workingHours"`
		Bookings []struct {
			ID         string `json:"id"`
			StartLabel string `json:"startLabel"`
			EntryName  string `json:"entryName"`
			Status     string `json:"status"`
			History    []struct {
				ActorEmail string `json:"actorEmail"`
				MovedLabel string `json:"movedLabel"`
			} `json:"history"`
			CanMove   bool `json:"canMove"`
			CanStatus bool `json:"canStatus"`
		} `json:"bookings"`
	} `json:"resources"`
}

func (f schedulingFixture) context(t *testing.T, secret string, workspaceID ...identity.WorkspaceID) schedulingContextBody {
	t.Helper()
	rec := f.request(http.MethodGet, f.path("/context", workspaceID...), "", secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET scheduling = %d (%s)", rec.Code, rec.Body.String())
	}
	var body schedulingContextBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestSchedulingMissingUseCasesCannotFallThrough(t *testing.T) {
	f := newSchedulingFixture(t)
	f.handler = New(f.auth, "service-secret", "https://app.example",
		WithScheduling(scheduling.NewService(f.db, f.auth), catalogscheduling.NewService(f.db, f.auth), nil, catalog.NewService(f.db, f.auth, nil)),
		WithUseCaseExposure(func(string) bool { return false }))
	for _, test := range []struct{ method, path, body string }{
		{http.MethodGet, "/next-booking", ""},
		{http.MethodPost, "", `{"name":"Room"}`},
		{http.MethodPost, "/time-zone", `{"timeZone":"UTC"}`},
		{http.MethodPost, "/abcd/edit", `{"name":"Room"}`},
		{http.MethodPost, "/abcd/working-hours", `{"hours":[]}`},
		{http.MethodPost, "/abcd/bookings", `{}`},
		{http.MethodPost, "/abcd/bookings/efgh/move", `{}`},
		{http.MethodPost, "/abcd/bookings/efgh/status", `{}`},
		{http.MethodPost, "/bookings/efgh/engagement", `{}`},
	} {
		if rec := f.request(test.method, f.path(test.path), test.body, f.secret, f.csrf); rec.Code != http.StatusNotFound {
			t.Errorf("missing use case %s %s = %d, want 404", test.method, test.path, rec.Code)
		}
	}
}

func TestSchedulingNextBooking(t *testing.T) {
	f := newSchedulingFixture(t)
	ctx := context.Background()
	path := f.path("/next-booking")

	if rec := f.request(http.MethodGet, path, "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("next booking without session = %d, want 401", rec.Code)
	}

	actor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	child, err := f.auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	resources := scheduling.NewService(f.db, f.auth)
	resource, err := resources.Create(ctx, actor, f.owner.WorkspaceID, "Chair", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resources.SetTimeZone(ctx, actor, f.owner.WorkspaceID, "UTC"); err != nil {
		t.Fatal(err)
	}
	var entryID int64
	if err := f.db.QueryRowContext(ctx, `SELECT id FROM catalog_entries WHERE workspace_id = ? AND name = ?`, f.owner.WorkspaceID, "Consult").Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'booked')`,
		f.owner.WorkspaceID, resource.ID, entryID, "2099-01-01T10:00:00.000000000Z", "2099-01-01T11:00:00.000000000Z"); err != nil {
		t.Fatal(err)
	}

	type bookingResult struct {
		Title        string `json:"title"`
		StartInput   string `json:"startInput"`
		EndLabel     string `json:"endLabel"`
		ResourceName string `json:"resourceName"`
	}
	checkBooking := func(workspace identity.WorkspaceID, secret string, want *bookingResult) {
		t.Helper()
		rec := f.request(http.MethodGet, f.path("/next-booking", workspace), "", secret, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("next booking = %d (%s), want 200", rec.Code, rec.Body.String())
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		raw, ok := body["booking"]
		if !ok {
			t.Fatalf("missing booking field: %s", rec.Body.String())
		}
		var booking *bookingResult
		if err := json.Unmarshal(raw, &booking); err != nil {
			t.Fatal(err)
		}
		if (booking == nil) != (want == nil) || (want != nil && *booking != *want) {
			t.Fatalf("next booking = %+v, want %+v", booking, want)
		}
	}
	checkBooking(f.owner.WorkspaceID, f.secret, &bookingResult{
		Title: "Consult", StartInput: "2099-01-01T10:00", EndLabel: "11:00", ResourceName: "Chair",
	})
	checkBooking(f.owner.WorkspaceID, f.viewerSecret, &bookingResult{
		StartInput: "2099-01-01T10:00", EndLabel: "11:00", ResourceName: "Chair",
	})
	checkBooking(child, f.secret, nil)
	if rec := f.request(http.MethodGet, f.path("/next-booking", child), "", f.viewerSecret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("next booking in another workspace = %d, want 403", rec.Code)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = '[]' WHERE workspace_id = ? AND id = 'schedule-reader'`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if rec := f.request(http.MethodGet, path, "", f.viewerSecret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("next booking without permission = %d, want 403", rec.Code)
	}
}

func TestSchedulingContextBookingRulesAndReadOnly(t *testing.T) {
	f := newSchedulingFixture(t)

	if rec := f.request(http.MethodGet, f.path("/context"), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}
	// Unavailable without the operation wired in.
	bare := New(f.auth, "service-secret", "https://app.example")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, prefix+f.path(""), nil)
	req.Header.Set("Authorization", "Bearer service-secret")
	req.AddCookie(&http.Cookie{Name: "session", Value: f.secret})
	bare.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unwired GET = %d (%s), want 404", rec.Code, rec.Body.String())
	}

	// Workspace zone is Go-owned; an invalid zone is a field-level 422.
	rec = f.request(http.MethodPost, f.path("/time-zone"), `{"timeZone":"Not/AZone"}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "scheduling-invalid-zone" {
		t.Fatalf("invalid zone = %d (%s), want 422 scheduling-invalid-zone", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/time-zone"), `{"timeZone":"America/Bogota"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("save zone = %d (%s)", rec.Code, rec.Body.String())
	}

	// Resource create requires CSRF.
	rec = f.request(http.MethodPost, f.path(""), `{"name":"Chair"}`, f.secret, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF = %d, want 403", rec.Code)
	}
	rec = f.request(http.MethodPost, f.path(""), `{"name":"Chair"}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create resource = %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Resource struct {
			ID string `json:"id"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	resourceID := created.Resource.ID
	if resourceID == "" {
		t.Fatalf("create resource body = %s, want id", rec.Body.String())
	}

	// Working hours every day 08:00-18:00, plus one blank row the API drops.
	hours := `{"hours":[` +
		`{"weekday":0,"start":"08:00","end":"18:00"},{"weekday":1,"start":"08:00","end":"18:00"},` +
		`{"weekday":2,"start":"08:00","end":"18:00"},{"weekday":3,"start":"08:00","end":"18:00"},` +
		`{"weekday":4,"start":"08:00","end":"18:00"},{"weekday":5,"start":"08:00","end":"18:00"},` +
		`{"weekday":6,"start":"08:00","end":"18:00"},{"weekday":0,"start":"","end":""}]}`
	rec = f.request(http.MethodPost, f.path("/"+resourceID+"/working-hours"), hours, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("save hours = %d (%s)", rec.Code, rec.Body.String())
	}
	stale := `{"hours":[],"expected":{"timeZone":"America/Bogota","replaceHidden":false,"hours":[]}}`
	rec = f.request(http.MethodPost, f.path("/"+resourceID+"/working-hours"), stale, f.secret, f.csrf)
	if rec.Code != http.StatusConflict || decodeProblem(t, rec)["code"] != "scheduling-hours-changed" {
		t.Fatalf("stale replacement = %d, want 409 scheduling-hours-changed", rec.Code)
	}

	ctxBody := f.context(t, f.secret)
	if !ctxBody.SchedulingEnabled || ctxBody.TimeZone != "America/Bogota" || !ctxBody.CanCreateBooking || ctxBody.ReadOnly {
		t.Fatalf("owner context = %+v", ctxBody)
	}
	if len(ctxBody.Resources) != 1 || len(ctxBody.Resources[0].WorkingHours) != 7 {
		t.Fatalf("resources = %+v, want 1 resource with 7 hour rows", ctxBody.Resources)
	}

	book := func(start string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, f.path("/"+resourceID+"/bookings"),
			fmt.Sprintf(`{"entryId":%q,"start":%q}`, f.entryID, start), f.secret, f.csrf)
	}
	if rec := book("not-a-time"); rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "booking-invalid" {
		t.Fatalf("malformed start = %d (%s), want 422 booking-invalid", rec.Code, rec.Body.String())
	}
	if rec := book("2026-12-14T20:00"); rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "booking-outside-hours" {
		t.Fatalf("outside hours = %d (%s), want 422 booking-outside-hours", rec.Code, rec.Body.String())
	}
	rec = book("2026-12-14T10:00")
	if rec.Code != http.StatusCreated {
		t.Fatalf("book = %d (%s)", rec.Code, rec.Body.String())
	}
	var booked struct {
		Booking struct {
			ID string `json:"id"`
		} `json:"booking"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &booked); err != nil {
		t.Fatal(err)
	}
	bookingID := booked.Booking.ID
	if rec := book("2026-12-14T10:30"); rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "booking-overlap" {
		t.Fatalf("overlap = %d (%s), want 422 booking-overlap", rec.Code, rec.Body.String())
	}

	// Move within rules succeeds and records history; a second status
	// change after done is a 409.
	rec = f.request(http.MethodPost, f.path("/"+resourceID+"/bookings/"+bookingID+"/move"), `{"start":"2026-12-14T11:00"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("move = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+resourceID+"/bookings/"+bookingID+"/status"), `{"status":"done"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("status done = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+resourceID+"/bookings/"+bookingID+"/status"), `{"status":"cancelled"}`, f.secret, f.csrf)
	if rec.Code != http.StatusConflict || decodeProblem(t, rec)["code"] != "booking-invalid-transition" {
		t.Fatalf("second status = %d (%s), want 409 booking-invalid-transition", rec.Code, rec.Body.String())
	}

	after := f.context(t, f.secret)
	if len(after.Resources) != 1 || len(after.Resources[0].Bookings) != 1 {
		t.Fatalf("after bookings = %+v", after.Resources)
	}
	got := after.Resources[0].Bookings[0]
	if got.Status != "done" || got.StartLabel != "2026-12-14 11:00" || len(got.History) != 1 || got.History[0].ActorEmail != "owner@example.com" {
		t.Fatalf("booking = %+v history=%+v", got, got.History)
	}

	// Read-only viewer sees the state but may not mutate.
	viewer := f.context(t, f.viewerSecret)
	if !viewer.CanReadResources || viewer.CanCreateResource || viewer.CanCreateBooking || !viewer.ReadOnly {
		t.Fatalf("viewer context = %+v, want read-only", viewer)
	}
	if len(viewer.Resources) != 1 || len(viewer.Resources[0].Bookings) != 1 {
		t.Fatalf("viewer resources = %+v", viewer.Resources)
	}
	if rec := f.request(http.MethodPost, f.path("/"+resourceID+"/bookings"),
		fmt.Sprintf(`{"entryId":%q,"start":"2026-12-15T10:00"}`, f.entryID), f.viewerSecret, f.csrf); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer book with foreign CSRF = %d (%s), want 403", rec.Code, rec.Body.String())
	}

	// Restricting the catalog feature (scheduling's feature gate) flips the
	// honest disabled fact on a managed child workspace.
	ctx := context.Background()
	parent, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	child, err := f.auth.CreateWorkspace(ctx, parent, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, f.owner.WorkspaceID, "2026-01-01T00:00:00Z", `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.SetManagedFeatureRestriction(ctx, parent, child, "catalog", true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if disabled := f.context(t, f.secret, child); disabled.SchedulingEnabled {
		t.Fatal("restricted child schedulingEnabled = true, want false")
	}
}
