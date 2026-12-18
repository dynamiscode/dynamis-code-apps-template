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
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type catalogFixture struct {
	handler      http.Handler
	auth         *identity.Service
	db           *sql.DB
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	viewerSecret string
}

func newCatalogFixture(t *testing.T) catalogFixture {
	t.Helper()
	service, db := testIdentity(t)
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
		WithCatalog(catalog.NewService(db, service, nil), currency.NewService(db, service)))

	// A viewer member with a read-only catalog role: catalog read scope,
	// no write scope, mirroring the catalog authorization test setup.
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'catalog-reader', 1, 'Catalog reader', '[]', '[{"Permission":"catalog_entries:read"},{"Permission":"prices:read"},{"Permission":"currencies:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatalf("viewer-role-seed: %v", err)
	}
	var viewerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, "viewer@example.com").Scan(&viewerID); err != nil {
		t.Fatalf("viewer-user-row: %v", err)
	}
	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("inviter: %v", err)
	}
	if err := service.AddMember(ctx, ownerActor, viewerID, identity.Member, identity.AuditContext{}, "catalog-reader"); err != nil {
		t.Fatalf("viewer-member: %v", err)
	}
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("viewer-session: %v", err)
	}
	return catalogFixture{
		handler: handler, auth: service, db: db, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret, viewerSecret: viewerSession.Secret,
	}
}

func (f catalogFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f catalogFixture) path(suffix string, workspaceID ...identity.WorkspaceID) string {
	ws := f.owner.WorkspaceID
	if len(workspaceID) > 0 {
		ws = workspaceID[0]
	}
	return fmt.Sprintf("/workspaces/%d/catalog%s", ws, suffix)
}

type catalogContextBody struct {
	CatalogEnabled bool `json:"catalogEnabled"`
	CanRead        bool `json:"canRead"`
	CanCreate      bool `json:"canCreate"`
	CanUpdate      bool `json:"canUpdate"`
	CanArchive     bool `json:"canArchive"`
	CanPriceCreate bool `json:"canPriceCreate"`
	CanPriceUpdate bool `json:"canPriceUpdate"`
	CanPriceDelete bool `json:"canPriceDelete"`
	CanDelete      bool `json:"canDelete"`
	Entries        []struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		DurationMinutes *int   `json:"durationMinutes"`
		Revision        int64  `json:"revision"`
		Archived        bool   `json:"archived"`
		Prices          []struct {
			ID       string  `json:"id"`
			Revision int64   `json:"revision"`
			Mode     string  `json:"mode"`
			Amount   *string `json:"amount"`
			Currency string  `json:"currency"`
			Variant  string  `json:"variant"`
		} `json:"prices"`
	} `json:"entries"`
	Currencies []struct {
		Code     string `json:"code"`
		Decimals int    `json:"decimals"`
		Default  bool   `json:"default"`
	} `json:"currencies"`
}

func (f catalogFixture) context(t *testing.T, secret string, workspaceID ...identity.WorkspaceID) catalogContextBody {
	t.Helper()
	rec := f.request(http.MethodGet, f.path("/context", workspaceID...), "", secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET catalog = %d (%s)", rec.Code, rec.Body.String())
	}
	var body catalogContextBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestCatalogMissingUseCasesCannotFallThrough(t *testing.T) {
	f := newCatalogFixture(t)
	rec := f.request(http.MethodPost, f.path(""), `{"name":"Protected","price":{"mode":"manual","currency":"USD","variant":"Standard"}}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed catalog entry = %d (%s)", rec.Code, rec.Body.String())
	}
	entry := f.context(t, f.secret).Entries[0]
	legacy := f.handler
	f.handler = New(f.auth, "service-secret", "https://app.example",
		WithCatalog(catalog.NewService(f.db, f.auth, nil), currency.NewService(f.db, f.auth)),
		WithUseCaseExposure(func(id string) bool { return id != "catalog_archive_v1" && id != "catalog_unarchive_v1" }))

	for _, test := range []struct{ path, body string }{
		{"/" + entry.ID + "/archive", `{"archived":true}`},
		{"/" + entry.ID + "/archive", `{"archived":false}`},
		{"/" + entry.ID + "/unarchive", `{}`},
	} {
		if rec := f.request(http.MethodPost, f.path(test.path), test.body, f.secret, f.csrf); rec.Code != http.StatusNotFound {
			t.Errorf("missing use case POST %s %s = %d, want 404", test.path, test.body, rec.Code)
		}
	}
	f.handler = legacy
	if f.context(t, f.secret).Entries[0].Archived {
		t.Fatal("missing archive use case changed the entry")
	}
	if rec := f.request(http.MethodPost, f.path("/"+entry.ID+"/archive"), `{"archived":true}`, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("seed archived entry = %d (%s)", rec.Code, rec.Body.String())
	}
	f.handler = New(f.auth, "service-secret", "https://app.example",
		WithCatalog(catalog.NewService(f.db, f.auth, nil), currency.NewService(f.db, f.auth)),
		WithUseCaseExposure(func(id string) bool { return id != "catalog_archive_v1" && id != "catalog_unarchive_v1" }))
	if rec := f.request(http.MethodPost, f.path("/"+entry.ID+"/archive"), `{"archived":false}`, f.secret, f.csrf); rec.Code != http.StatusNotFound {
		t.Errorf("missing restore use case via legacy archive = %d, want 404", rec.Code)
	}
	f.handler = legacy
	if !f.context(t, f.secret).Entries[0].Archived {
		t.Fatal("missing restore use case changed the entry")
	}
	f.handler = New(f.auth, "service-secret", "https://app.example",
		WithCatalog(catalog.NewService(f.db, f.auth, nil), currency.NewService(f.db, f.auth)),
		WithUseCaseExposure(func(string) bool { return false }))
	for _, suffix := range []string{"", "/" + entry.ID + "/edit", "/" + entry.ID + "/delete", "/" + entry.ID + "/prices", "/" + entry.ID + "/prices/abcd/edit", "/" + entry.ID + "/prices/abcd/delete"} {
		if rec := f.request(http.MethodPost, f.path(suffix), `{}`, f.secret, f.csrf); rec.Code != http.StatusNotFound {
			t.Errorf("missing descriptor POST %s = %d, want 404", suffix, rec.Code)
		}
	}
}

func TestCatalogContextPermissionsAndDisabledState(t *testing.T) {
	f := newCatalogFixture(t)

	if rec := f.request(http.MethodGet, f.path("/context"), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}

	viewer := f.context(t, f.viewerSecret)
	if !viewer.CanRead || viewer.CanCreate || viewer.CanUpdate || viewer.CanArchive || viewer.CanPriceCreate || viewer.CanDelete {
		t.Fatalf("viewer facts = %+v, want read-only", viewer)
	}
	if !viewer.CatalogEnabled {
		t.Fatal("viewer catalogEnabled = false, want true for an unrestricted workspace")
	}
	if len(viewer.Currencies) == 0 {
		t.Fatal("viewer currencies empty, want the configured default currency")
	}

	// Viewer mutations are denied by Go, even with a valid CSRF shape: the
	// viewer session simply lacks the permission.
	createBody := `{"name":"Denied","price":{"mode":"fixed","amount":"9.99","currency":"USD","variant":"Standard"}}`
	if rec := f.request(http.MethodPost, f.path(""), createBody, f.viewerSecret, "bogus-csrf"); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d (%s), want 403", rec.Code, rec.Body.String())
	}

	// Restricting the catalog feature on a managed child workspace flips the
	// honest disabled fact and blocks creates there.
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
	disabled := f.context(t, f.secret, child)
	if disabled.CatalogEnabled {
		t.Fatal("restricted child catalogEnabled = true, want false")
	}
	if rec := f.request(http.MethodPost, f.path("", child), createBody, f.secret, f.csrf); rec.Code != http.StatusForbidden {
		t.Fatalf("restricted child create = %d (%s), want 403", rec.Code, rec.Body.String())
	}
}

func TestCatalogEditorCRUDArchiveAndPriceValidation(t *testing.T) {
	f := newCatalogFixture(t)

	empty := f.context(t, f.secret)
	if len(empty.Entries) != 0 {
		t.Fatalf("entries = %d, want empty start", len(empty.Entries))
	}
	if !empty.CanCreate || !empty.CanUpdate || !empty.CanArchive || !empty.CanDelete || !empty.CanPriceCreate || !empty.CanPriceUpdate || !empty.CanPriceDelete {
		t.Fatalf("owner facts = %+v, want full editor access", empty)
	}

	// Owner without CSRF is forbidden.
	rec := f.request(http.MethodPost, f.path(""), `{"name":"X","price":{"mode":"manual","currency":"USD","variant":"Standard"}}`, f.secret, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF = %d, want 403", rec.Code)
	}

	// Invalid price: USD allows two decimals, three is rejected by Go.
	rec = f.request(http.MethodPost, f.path(""), `{"name":"Bad","price":{"mode":"fixed","amount":"12.345","currency":"USD","variant":"Standard"}}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity || decodeProblem(t, rec)["code"] != "catalog-invalid" {
		t.Fatalf("over-precise create = %d (%s), want 422 catalog-invalid", rec.Code, rec.Body.String())
	}
	// Invalid price: a manual price must not carry an amount.
	rec = f.request(http.MethodPost, f.path(""), `{"name":"Bad","price":{"mode":"manual","amount":"1.00","currency":"USD","variant":"Standard"}}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("manual-with-amount create = %d (%s), want 422", rec.Code, rec.Body.String())
	}

	// Valid create persists with Go-owned price validation.
	rec = f.request(http.MethodPost, f.path(""), `{"name":"Consult","durationMinutes":60,"price":{"mode":"fixed","amount":"12.30","currency":"USD","variant":"Standard"}}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d (%s)", rec.Code, rec.Body.String())
	}
	after := f.context(t, f.secret)
	if len(after.Entries) != 1 || after.Entries[0].Name != "Consult" || len(after.Entries[0].Prices) != 1 {
		t.Fatalf("after create = %+v", after.Entries)
	}
	entry := after.Entries[0]
	price := entry.Prices[0]
	if price.Amount == nil || *price.Amount != "12.30" || price.Currency != "USD" || price.Revision == 0 {
		t.Fatalf("created price = %+v, want 12.30 USD with a revision", price)
	}
	if entry.DurationMinutes == nil || *entry.DurationMinutes != 60 {
		t.Fatalf("duration = %v, want 60", entry.DurationMinutes)
	}

	// Edit with the current revision; a stale revision conflicts.
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/edit"), fmt.Sprintf(`{"name":"Consultation","durationMinutes":45,"revision":%d}`, entry.Revision), f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/edit"), fmt.Sprintf(`{"name":"Stale","revision":%d}`, entry.Revision), f.secret, f.csrf)
	if rec.Code != http.StatusConflict || decodeProblem(t, rec)["code"] != "catalog-changed" {
		t.Fatalf("stale edit = %d (%s), want 409 catalog-changed", rec.Code, rec.Body.String())
	}

	// Add a manual price, then edit and delete it; the last price is protected.
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/prices"), `{"mode":"manual","currency":"USD","variant":"Extended"}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add price = %d (%s)", rec.Code, rec.Body.String())
	}
	var added struct {
		Price struct {
			ID       string `json:"id"`
			Revision int64  `json:"revision"`
		} `json:"price"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &added); err != nil {
		t.Fatal(err)
	}
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/prices/"+added.Price.ID+"/edit"), fmt.Sprintf(`{"mode":"fixed","amount":"20.00","currency":"USD","variant":"Extended","revision":%d}`, added.Price.Revision), f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit price = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/prices/"+added.Price.ID+"/delete"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete price = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/prices/"+price.ID+"/delete"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusConflict || decodeProblem(t, rec)["code"] != "catalog-last-price" {
		t.Fatalf("delete last price = %d (%s), want 409 catalog-last-price", rec.Code, rec.Body.String())
	}

	// Archive, then restore.
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/archive"), `{"archived":true}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := f.context(t, f.secret).Entries[0]; !got.Archived || got.Name != "Consultation" {
		t.Fatalf("archived entry = %+v", got)
	}
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/archive"), `{"archived":false}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := f.context(t, f.secret).Entries[0]; got.Archived {
		t.Fatal("restored entry still archived")
	}

	// Delete requires confirmation and removes the entry.
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/delete"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("delete without confirm = %d (%s), want 422", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+entry.ID+"/delete"), `{"confirm":true}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := f.context(t, f.secret).Entries; len(got) != 0 {
		t.Fatalf("entries after delete = %+v, want empty", got)
	}
}
