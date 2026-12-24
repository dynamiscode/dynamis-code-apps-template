package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type clientsListFixture struct {
	handler  http.Handler
	db       *sql.DB
	service  *identity.Service
	clients  *clients.Service
	owner    identity.BootstrapResult
	secret   string
	viewer   string
	outsider string
}

func newClientsListFixture(t *testing.T) clientsListFixture {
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
	sessionFor := func(userID identity.UserID) string {
		t.Helper()
		session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return session.Secret
	}
	viewerID := insertUser("viewer@example.com")
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, owner.WorkspaceID, viewerID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	clientSvc := clients.NewService(db, config.SQLite, service, 10)
	handler := New(service, "service-secret", "https://app.example",
		WithClientsList(clientSvc))
	return clientsListFixture{handler: handler, service: service, clients: clientSvc, owner: owner, db: db,
		secret:   sessionFor(owner.UserID),
		viewer:   sessionFor(viewerID),
		outsider: sessionFor(insertUser("outsider@example.com"))}
}

func (f clientsListFixture) request(path, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	req.Header.Set("Authorization", "Bearer service-secret")
	if secret != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f clientsListFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/clients%s", f.owner.WorkspaceID, suffix)
}

type clientsCtxJSON struct {
	WorkspaceID   int64  `json:"workspaceId"`
	Total         int    `json:"total"`
	TotalAll      int    `json:"totalAll"`
	Page          int    `json:"page"`
	Limit         int    `json:"limit"`
	Archived      string `json:"archived"`
	ArchivedCount int    `json:"archivedCount"`
	CanCreate     bool   `json:"canCreate"`
	Clients       []struct {
		ID           string            `json:"id"`
		DisplayName  string            `json:"displayName"`
		Email        string            `json:"email"`
		ArchivedAt   string            `json:"archivedAt"`
		CustomValues map[string]string `json:"customValues"`
	} `json:"clients"`
	Fields []struct {
		ID      string `json:"id"`
		Label   string `json:"label"`
		Type    string `json:"type"`
		Choices []struct {
			Value string `json:"value"`
			Label string `json:"label"`
		} `json:"choices"`
	} `json:"fields"`
	Filters []struct {
		Field string `json:"field"`
		Op    string `json:"op"`
		Value string `json:"value"`
	} `json:"filters"`
	Facets map[string][]facetCountJSON `json:"facets"`
}

func TestClientsListScopedReader(t *testing.T) {
	testClientsListScopedReader(t, newClientsListFixture(t), config.SQLite)
}

func testClientsListScopedReader(t *testing.T, f clientsListFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	visible, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "Visible client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "Hidden client"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var viewerID, memberID int64
	if err := f.db.QueryRow(database.Rebind(driver, `SELECT u.id, m.id FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.email = ? AND m.workspace_id = ?`), "viewer@example.com", f.owner.WorkspaceID).Scan(&viewerID, &memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `UPDATE clients SET created_by_user_id = ? WHERE id = ?`), viewerID, visible.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'scoped', 1, 'Scoped', '[]', '[{"Permission":"clients:read","Conditions":["created_by_current_member"]}]')`), f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'scoped')`), f.owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}

	rec := f.request(f.path(""), f.viewer)
	if rec.Code != http.StatusOK {
		t.Fatalf("scoped list: %d %s", rec.Code, rec.Body.String())
	}
	var got clientsCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.TotalAll != 1 || len(got.Clients) != 1 || got.Clients[0].DisplayName != "Visible client" || got.CanCreate {
		t.Fatalf("scoped list = %+v", got)
	}
	if facetCountOf(got.Facets["archived"], clients.ArchivedActive) != 1 || strings.Contains(rec.Body.String(), "Hidden client") {
		t.Fatalf("scoped facets or hidden record leaked: %s", rec.Body.String())
	}
}

type clientsListCallCounter struct {
	clientsListService
	optionCalls int
	batchCalls  int
}

func (c *clientsListCallCounter) ListOptions(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	fieldID clients.FieldID,
) ([]clients.Option, error) {
	c.optionCalls++
	return c.clientsListService.ListOptions(ctx, actor, workspaceID, fieldID)
}

func (c *clientsListCallCounter) ListOptionsForFields(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	fieldIDs []clients.FieldID,
) (map[clients.FieldID][]clients.Option, error) {
	c.batchCalls++
	return c.clientsListService.ListOptionsForFields(ctx, actor, workspaceID, fieldIDs)
}

func TestClientsListBatchesChoiceOptions(t *testing.T) {
	f := newClientsListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	fieldIDs := make([]clients.FieldID, 0, 4)
	for i, label := range []string{"Tier", "Source", "Region", "Size"} {
		field, err := f.clients.DefineField(ctx, actor, f.owner.WorkspaceID,
			clients.FieldInput{Label: label, Type: clients.FieldTypeSingleChoice}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		for _, optionLabel := range []string{fmt.Sprintf("A%d", i), fmt.Sprintf("B%d", i)} {
			if _, err := f.clients.AddOption(ctx, actor, f.owner.WorkspaceID, field.ID, optionLabel, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
		}
		fieldIDs = append(fieldIDs, field.ID)
	}
	counter := &clientsListCallCounter{clientsListService: f.clients}
	handler := New(f.service, "service-secret", "https://app.example", WithClientsList(counter))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, prefix+f.path(""), nil)
	req.Header.Set("Authorization", "Bearer service-secret")
	req.AddCookie(&http.Cookie{Name: "session", Value: f.secret})
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("clients list: %d %s", rec.Code, rec.Body.String())
	}
	if counter.batchCalls != 1 || counter.optionCalls != 0 {
		t.Fatalf("option calls: batch=%d individual=%d, want 1 batch and 0 individual", counter.batchCalls, counter.optionCalls)
	}
	var got clientsCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Fields) != len(fieldIDs) {
		t.Fatalf("fields = %d, want %d", len(got.Fields), len(fieldIDs))
	}
	for _, field := range got.Fields {
		if len(field.Choices) != 2 {
			t.Fatalf("field %s choices = %+v", field.Label, field.Choices)
		}
	}
	if _, err := f.clients.ListOptionsForFields(ctx, actor, f.owner.WorkspaceID,
		[]clients.FieldID{fieldIDs[0], clients.FieldID(999999999)}); !errors.Is(err, clients.ErrFieldNotFound) {
		t.Fatalf("missing field option batch error = %v", err)
	}
}

func TestClientsListSearchFilterSortPageArchived(t *testing.T) {
	f := newClientsListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	field, err := f.clients.DefineField(ctx, actor, f.owner.WorkspaceID,
		clients.FieldInput{Label: "Tier", Type: clients.FieldTypeSingleChoice}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	option, err := f.clients.AddOption(ctx, actor, f.owner.WorkspaceID, field.ID, "Gold", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	acme, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID,
		clients.Input{DisplayName: "Acme Corp", Email: "acme@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID,
		clients.Input{DisplayName: "Beta LLC", Email: "beta@example.com"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	old, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID,
		clients.Input{DisplayName: "Old Archive"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.clients.Archive(ctx, actor, f.owner.WorkspaceID, old.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	var c clientsCtxJSON
	get := func(suffix string) clientsCtxJSON {
		t.Helper()
		rec := f.request(f.path(suffix), f.secret)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", suffix, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	// Default: active only, both actives, archived count/facts present.
	got := get("")
	if got.Total != 2 || got.TotalAll != 3 || got.ArchivedCount != 1 || !got.CanCreate {
		t.Fatalf("default = %+v", got)
	}
	if got.Archived != clients.ArchivedActive || len(got.Fields) != 1 || got.Fields[0].ID != field.ID.String() {
		t.Fatalf("fields = %+v archived=%q", got.Fields, got.Archived)
	}
	// Facets (UNBLOCK-A8): archived counts exclude the archived selector
	// (active 2 + archived 1 = TotalAll); the unset choice counts the two
	// active clients with no Tier value.
	if facetCountOf(got.Facets["archived"], clients.ArchivedActive) != 2 || facetCountOf(got.Facets["archived"], clients.ArchivedOnly) != 1 || facetSumOf(got.Facets["archived"]) != got.TotalAll {
		t.Fatalf("archived facets = %+v", got.Facets["archived"])
	}
	if tier := got.Facets[field.ID.String()]; facetCountOf(tier, "") != 2 || facetSumOf(tier) != got.Total {
		t.Fatalf("tier facets = %+v", tier)
	}

	// Search narrows within active clients.
	got = get("?q=acme")
	if got.Total != 1 || got.Clients[0].DisplayName != "Acme Corp" {
		t.Fatalf("search = %+v", got)
	}

	// Archived selector.
	got = get("?archived=archived")
	if got.Total != 1 || len(got.Clients) != 1 || got.Clients[0].DisplayName != "Old Archive" || got.Clients[0].ArchivedAt == "" {
		t.Fatalf("archived = %+v", got)
	}
	// Legacy pseudo-filter form reaches the same list.
	got = get("?filter=archiveStatus:equals:archived")
	if got.Total != 1 || got.Archived != "archived" {
		t.Fatalf("archived filter = %+v", got)
	}
	got = get("?archived=all")
	if got.Total != 3 {
		t.Fatalf("all = %+v", got)
	}

	// Sort displayName asc, page 2 of size 1.
	got = get("?sort=displayName&order=asc&limit=1&page=2")
	if got.Total != 2 || len(got.Clients) != 1 || got.Clients[0].DisplayName != "Beta LLC" {
		t.Fatalf("sort page = %+v", got)
	}

	// Custom-field equals filter on the choice, and set value round-trips.
	// (Set value needs the stored choice id; an equals filter with no match
	// still proves the filter validates against field choices.)
	got = get("?filter=" + field.ID.String() + ":equals:" + option.ID.String())
	if got.Total != 0 {
		t.Fatalf("choice filter total=%d", got.Total)
	}
	if len(got.Filters) != 1 || got.Filters[0].Field != field.ID.String() {
		t.Fatalf("filters echo = %+v", got.Filters)
	}
	// Exclude-self: the tier facets still count the active clients the
	// gold filter removed; archived facets keep the tier filter (empty).
	if tier := got.Facets[field.ID.String()]; facetCountOf(tier, "") != 2 {
		t.Fatalf("tier facets after filter = %+v", tier)
	}
	if archivedFacets := got.Facets["archived"]; len(archivedFacets) != 0 {
		t.Fatalf("archived facets after tier filter = %+v", archivedFacets)
	}
	if acme.ID == 0 {
		t.Fatal("acme id zero")
	}

	// Invalid queries are one 400 with no client data.
	for _, q := range []string{
		"?bogus=1", "?sort=nope", "?order=up", "?order=desc", "?limit=0", "?limit=101",
		"?page=0", "?archived=sometimes", "?match=some", "?filter=nope:equals:x",
		"?filter=email:bogus:x", "?filter=email:contains:", "?filter=createdAt:between:2026-01-01",
		"?archived=all&filter=archiveStatus:equals:all", "?q=" + strings.Repeat("a", 201),
	} {
		rec := f.request(f.path(q), f.secret)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "Acme") {
			t.Fatalf("%s leaked client data", q)
		}
	}

	// Non-reader member: 403 without leak. Non-member: concealed 404.
	rec := f.request(f.path(""), f.viewer)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "Acme") {
		t.Fatalf("viewer: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(f.path(""), f.outsider)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "Acme") || strings.Contains(rec.Body.String(), `"facets"`) {
		t.Fatalf("outsider: %d %s", rec.Code, rec.Body.String())
	}
	// Signed out.
	if rec := f.request(f.path(""), ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out: %d", rec.Code)
	}
}
