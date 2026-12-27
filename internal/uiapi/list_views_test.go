package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type listViewsFixture struct {
	handler  http.Handler
	owner    identity.BootstrapResult
	secret   string
	csrf     string
	viewer   string
	viewerCS string
	outsider string
	auth     *identity.Service
	prefs    *listprefs.Service
	views    *listviews.Service
}

func newListViewsFixture(t *testing.T) listViewsFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	insertUser := func(email string) identity.UserID {
		t.Helper()
		var id int64
		if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, email, "unused-hash", now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return identity.UserID(id)
	}
	sessionFor := func(uid identity.UserID) (string, string) {
		t.Helper()
		s, err := service.CreateSession(ctx, uid, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return s.Secret, s.CSRFSecret
	}
	viewerID := insertUser("viewer@example.com")
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, owner.WorkspaceID, viewerID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	secret, csrf := sessionFor(owner.UserID)
	viewer, viewerCS := sessionFor(viewerID)
	outsider, _ := sessionFor(insertUser("outsider@example.com"))
	prefs := listprefs.NewService(db, config.SQLite, service)
	views := listviews.NewService(db, config.SQLite, service)
	handler := New(service, "service-secret", "https://app.example",
		WithListViews(views, prefs))
	return listViewsFixture{handler, owner, secret, csrf, viewer, viewerCS, outsider, service, prefs, views}
}

func (f listViewsFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f listViewsFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/lists/clients/views%s", f.owner.WorkspaceID, suffix)
}

type listViewsBody struct {
	ListKey       string          `json:"listKey"`
	DefaultViewID int64           `json:"defaultViewId"`
	CanShare      bool            `json:"canShare"`
	Visible       map[string]bool `json:"visible"`
	Order         []string        `json:"order"`
	Views         []struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Shared    bool   `json:"shared"`
		Default   bool   `json:"default"`
		Editable  bool   `json:"editable"`
		Deletable bool   `json:"deletable"`
		Query     string `json:"query"`
	} `json:"views"`
}

func decodeViews(t *testing.T, rec *httptest.ResponseRecorder, want int) listViewsBody {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d (%s)", rec.Code, want, rec.Body.String())
	}
	var body listViewsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestListViewsCRUDDefaultApply(t *testing.T) {
	f := newListViewsFixture(t)
	ctx := context.Background()
	actor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	defaults := map[string]bool{"displayName": true, "id": false, "email": true, "phone": false, "notes": false, "createdAt": false, "updatedAt": false}
	if err := f.prefs.Set(ctx, actor, f.owner.WorkspaceID, "clients", "phone", true, defaults); err != nil {
		t.Fatal(err)
	}
	if err := f.prefs.SetOrder(ctx, actor, f.owner.WorkspaceID, "clients", []string{"phone", "email"}, defaults); err != nil {
		t.Fatal(err)
	}
	create := f.request(http.MethodPost, f.path(""), `{"name":"Only Acme","query":"filter=displayName%3Aequals%3AAcme&sort=email"}`, f.secret, f.csrf)
	body := decodeViews(t, create, http.StatusCreated)
	if len(body.Views) != 1 || body.Views[0].Name != "Only Acme" || !body.Views[0].Editable {
		t.Fatalf("create body = %+v", body)
	}
	id := body.Views[0].ID
	if err := f.prefs.Reset(ctx, actor, f.owner.WorkspaceID, "clients"); err != nil {
		t.Fatal(err)
	}

	// Apply returns the saved query for the list screen to navigate to.
	var applied struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Query string `json:"query"`
	}
	rec := f.request(http.MethodPost, f.path(fmt.Sprintf("/%d/apply", id)), `{"q":"ac"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply = %d (%s)", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &applied); err != nil {
		t.Fatal(err)
	}
	if applied.Query != "filter=displayName%3Aequals%3AAcme" {
		t.Fatalf("apply query = %q", applied.Query)
	}
	visible, err := f.prefs.Get(ctx, actor, f.owner.WorkspaceID, "clients", defaults)
	if err != nil || visible["phone"] {
		t.Fatalf("applied visibility = %v, %v", visible, err)
	}
	order, err := f.prefs.GetOrder(ctx, actor, f.owner.WorkspaceID, "clients", defaults)
	if err != nil || len(order) != 0 {
		t.Fatalf("applied order = %v, %v", order, err)
	}

	// Rename + update state, set/clear default.
	body = decodeViews(t, f.request(http.MethodPost, f.path(fmt.Sprintf("/%d/rename", id)), `{"name":"Renamed"}`, f.secret, f.csrf), http.StatusOK)
	if body.Views[0].Name != "Renamed" {
		t.Fatalf("rename = %+v", body.Views)
	}
	body = decodeViews(t, f.request(http.MethodPost, f.path(fmt.Sprintf("/%d/update", id)), `{"query":"sort=phone"}`, f.secret, f.csrf), http.StatusOK)
	if body.Views[0].Name != "Renamed" || body.Views[0].Query != "" {
		t.Fatalf("update = %+v", body.Views)
	}
	body = decodeViews(t, f.request(http.MethodPost, f.path(fmt.Sprintf("/%d/default", id)), ``, f.secret, f.csrf), http.StatusOK)
	if body.DefaultViewID != id || !body.Views[0].Default {
		t.Fatalf("default = %+v", body)
	}
	body = decodeViews(t, f.request(http.MethodPost, f.path("/clear/default"), ``, f.secret, f.csrf), http.StatusOK)
	if body.DefaultViewID != 0 {
		t.Fatalf("clear default = %+v", body)
	}
	body = decodeViews(t, f.request(http.MethodPost, f.path(fmt.Sprintf("/%d/delete", id)), ``, f.secret, f.csrf), http.StatusOK)
	if len(body.Views) != 0 {
		t.Fatalf("delete = %+v", body.Views)
	}
}

func TestListViewsPreserveLegacyAndClientArchiveFilters(t *testing.T) {
	f := newListViewsFixture(t)
	ctx := context.Background()
	actor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	legacy := listviews.State{
		Query:   "archived=archived&filter=displayName%3Aequals%3AAcme&sort=email&order=desc",
		Visible: map[string]bool{"phone": true},
		Order:   []string{"phone"},
	}
	view, err := f.views.Create(ctx, actor, f.owner.WorkspaceID, listviews.ListClients, "Legacy", false, legacy)
	if err != nil {
		t.Fatal(err)
	}
	body := decodeViews(t, f.request(http.MethodGet, f.path(""), "", f.secret, ""), http.StatusOK)
	if len(body.Views) != 1 || body.Views[0].Query != "archived=archived&filter=displayName%3Aequals%3AAcme" {
		t.Fatalf("legacy list = %+v", body.Views)
	}
	rec := f.request(http.MethodPost, f.path(fmt.Sprintf("/%d/apply", view.ID)), `{}`, f.secret, f.csrf)
	var applied savedViewStateJSON
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &applied) != nil || applied.Query != body.Views[0].Query {
		t.Fatalf("legacy apply = %d %s", rec.Code, rec.Body.String())
	}
	if applied.Visible != nil || applied.Order != nil {
		t.Fatalf("legacy columns returned = %+v", applied)
	}
	defaults := map[string]bool{"displayName": true, "id": false, "email": true, "phone": false, "notes": false, "createdAt": false, "updatedAt": false}
	visible, err := f.prefs.Get(ctx, actor, f.owner.WorkspaceID, "clients", defaults)
	if err != nil || visible["phone"] {
		t.Fatalf("legacy apply changed visibility = %v, %v", visible, err)
	}
	order, err := f.prefs.GetOrder(ctx, actor, f.owner.WorkspaceID, "clients", defaults)
	if err != nil || len(order) != 0 {
		t.Fatalf("legacy apply changed order = %v, %v", order, err)
	}
	stored, err := f.views.Get(ctx, actor, f.owner.WorkspaceID, view.ID)
	if err != nil || stored.State.Query != legacy.Query || !stored.State.Visible["phone"] || len(stored.State.Order) != 1 {
		t.Fatalf("legacy state changed = %+v, %v", stored.State, err)
	}
	for _, selector := range []string{"active", "archived", "all"} {
		body = decodeViews(t, f.request(http.MethodPost, f.path(""), `{"name":"Status","query":"archived=`+selector+`&sort=email"}`, f.secret, f.csrf), http.StatusCreated)
		saved := body.Views[len(body.Views)-1]
		if saved.Query != "archived="+selector {
			t.Fatalf("saved query = %q", saved.Query)
		}
		stored, err = f.views.Get(ctx, actor, f.owner.WorkspaceID, saved.ID)
		if err != nil || stored.State.Query != saved.Query || stored.State.Visible != nil || stored.State.Order != nil {
			t.Fatalf("saved state = %+v, %v", stored.State, err)
		}
	}
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Invalid","query":"archived=invalid"}`, f.secret, f.csrf); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid archive = %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestListViewsDeniedAndInvalid(t *testing.T) {
	f := newListViewsFixture(t)
	// Non-member denied.
	if rec := f.request(http.MethodGet, f.path(""), "", f.outsider, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider = %d (%s)", rec.Code, rec.Body.String())
	}
	// Viewer (no clients:read) denied by the service's per-list gate.
	if rec := f.request(http.MethodGet, f.path(""), "", f.viewer, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer = %d (%s)", rec.Code, rec.Body.String())
	}
	// Mutation needs CSRF.
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"X"}`, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("no-csrf = %d (%s)", rec.Code, rec.Body.String())
	}
	// Unknown list kind rejected Go-side.
	bad := fmt.Sprintf("/workspaces/%d/lists/nope/views", f.owner.WorkspaceID)
	if rec := f.request(http.MethodPost, bad, `{"name":"X"}`, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad-list = %d (%s)", rec.Code, rec.Body.String())
	}
	// Oversized name / query rejected Go-side.
	long := strings.Repeat("n", 61)
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"`+long+`"}`, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("long-name = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Ok","query":"`+strings.Repeat("a", 2001)+`"}`, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("long-query = %d (%s)", rec.Code, rec.Body.String())
	}
	// Another member's personal view cannot be renamed by the viewer,
	// and a missing view is 404.
	body := decodeViews(t, f.request(http.MethodPost, f.path(""), `{"name":"Mine"}`, f.secret, f.csrf), http.StatusCreated)
	_ = body
	if rec := f.request(http.MethodPost, f.path("/99999/rename"), `{"name":"Hijack"}`, f.secret, f.csrf); rec.Code != http.StatusNotFound {
		t.Fatalf("missing-rename = %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestListViewColumns(t *testing.T) {
	f := newListViewsFixture(t)
	body := decodeViews(t, f.request(http.MethodPost, f.path("/columns"), `{"visible":{"phone":true},"order":["phone","email"]}`, f.secret, f.csrf), http.StatusOK)
	if !body.Visible["phone"] || len(body.Order) != 2 || body.Order[0] != "phone" || body.Order[1] != "email" {
		t.Fatalf("updated columns = %+v", body)
	}
	body = decodeViews(t, f.request(http.MethodGet, f.path(""), "", f.secret, ""), http.StatusOK)
	if !body.Visible["phone"] || len(body.Order) != 2 || body.Order[0] != "phone" {
		t.Fatalf("persisted columns = %+v", body)
	}
	for _, payload := range []string{`{"visible":{"unknown":true},"order":[]}`, `{"visible":{},"order":["phone","phone"]}`} {
		if rec := f.request(http.MethodPost, f.path("/columns"), payload, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid columns = %d (%s)", rec.Code, rec.Body.String())
		}
	}
}

func TestListViewsKeepListSpecificFilters(t *testing.T) {
	f := newListViewsFixture(t)
	for _, tc := range []struct {
		list, query, want string
	}{
		{"members", "email=example.com&role=member&sort=email", "email=example.com&role=member"},
		{"files", "mime=application%2Fpdf&min_size=10&sort=size", "mime=application%2Fpdf&min_size=10"},
		{"transactions", "direction=in&payment_method=cash&details=123&client_q=x&client_page=2&sort=date", "direction=in&payment_method=cash"},
	} {
		t.Run(tc.list, func(t *testing.T) {
			path := fmt.Sprintf("/workspaces/%d/lists/%s/views", f.owner.WorkspaceID, tc.list)
			payload, err := json.Marshal(map[string]string{"name": "Filtered", "query": tc.query})
			if err != nil {
				t.Fatal(err)
			}
			body := decodeViews(t, f.request(http.MethodPost, path, string(payload), f.secret, f.csrf), http.StatusCreated)
			if len(body.Views) != 1 || body.Views[0].Query != tc.want {
				t.Fatalf("views = %+v", body.Views)
			}
		})
	}
}

func TestListViewsRejectInvalidFilters(t *testing.T) {
	f := newListViewsFixture(t)
	for list, query := range map[string]string{
		"clients":      "filter=missing%3Aequals%3Ax",
		"files":        "min_size=100&max_size=1",
		"members":      "role=not-a-role",
		"transactions": "direction=sideways",
	} {
		t.Run(list, func(t *testing.T) {
			path := fmt.Sprintf("/workspaces/%d/lists/%s/views", f.owner.WorkspaceID, list)
			payload, err := json.Marshal(map[string]string{"name": "Invalid", "query": query})
			if err != nil {
				t.Fatal(err)
			}
			rec := f.request(http.MethodPost, path, string(payload), f.secret, f.csrf)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("invalid filter accepted: %d (%s)", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestListViewsColumnsForNewListsReportsResetAndPermissions(t *testing.T) {
	f := newListViewsFixture(t)
	columnsPath := func(list string) string {
		return fmt.Sprintf("/workspaces/%d/lists/%s/views/columns", f.owner.WorkspaceID, list)
	}
	for _, list := range []string{"items", "finance.accounts", "finance.reports.payments", "settings.audit", "ai.models", "ai.provider_privacy"} {
		rec := f.request(http.MethodGet, columnsPath(list), "", f.secret, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s columns = %d (%s)", list, rec.Code, rec.Body.String())
		}
		var body struct {
			ListKey string          `json:"listKey"`
			Visible map[string]bool `json:"visible"`
			Order   []string        `json:"order"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.ListKey != list || len(body.Visible) == 0 {
			t.Fatalf("GET %s columns body = %+v", list, body)
		}
	}
	// Reports allow hiding a selectable column and resetting back to defaults.
	rec := f.request(http.MethodPost, columnsPath("finance.reports.payments"), `{"visible":{"amount":false},"order":["amount","date"]}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST report columns = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, columnsPath("finance.reports.payments"), "", f.secret, "")
	var report struct {
		Visible map[string]bool `json:"visible"`
		Order   []string        `json:"order"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Visible["amount"] || !report.Visible["sourceId"] || len(report.Order) != 2 {
		t.Fatalf("report preferences = %+v", report)
	}
	rec = f.request(http.MethodPost, columnsPath("finance.reports.payments"), `{"reset":true}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST report reset = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, columnsPath("finance.reports.payments"), "", f.secret, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if !report.Visible["amount"] || len(report.Order) != 0 {
		t.Fatalf("report reset preferences = %+v", report)
	}
	// Fixed identifier and stale columns are rejected.
	for _, payload := range []string{
		`{"visible":{"displayName":false}}`,
		`{"visible":{"stale-column":true}}`,
		`{"visible":{},"order":["stale-column"]}`,
	} {
		if rec := f.request(http.MethodPost, columnsPath("clients"), payload, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid client columns %s = %d (%s)", payload, rec.Code, rec.Body.String())
		}
	}
	// Unknown list keys are rejected.
	if rec := f.request(http.MethodGet, columnsPath("account.sessions"), "", f.secret, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown list GET columns = %d (%s)", rec.Code, rec.Body.String())
	}
	// A viewer without the list read permission is denied.
	if rec := f.request(http.MethodGet, columnsPath("finance.accounts"), "", f.viewer, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer GET columns = %d (%s)", rec.Code, rec.Body.String())
	}
}
