package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestCatalogCreateOnlyConcealsEntries(t *testing.T) {
	env := newClientsTestEnv(t)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandlerWithServices(env.auth, nil, nil, cfg.HTTP, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	h.EnableCatalog(catalog.NewService(env.db, env.auth, nil))
	h.SetCurrencyService(currency.NewService(env.db, env.auth))
	routes := h.Routes()
	path := "/workspaces/" + env.workspaceID.String() + "/catalog"
	seed := request(routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "name": {"Private entry"}, "mode": {"manual"}, "currency": {"USD"}, "variant": {"Standard"}}, env.cookies, nil)
	if seed.Code != http.StatusSeeOther {
		t.Fatalf("seed: %d", seed.Code)
	}
	if _, err := env.db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'catalog-creator', 1, 'Catalog creator', '[]', '[{"Permission":"catalog_entries:create"},{"Permission":"prices:create"},{"Permission":"currencies:read"}]')`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := env.db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('catalog-creator@example.com','now') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	owner, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.auth.AddMember(ctx, owner, user, identity.Member, identity.AuditContext{}, "catalog-creator"); err != nil {
		t.Fatal(err)
	}
	session, err := env.auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	page := request(routes, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "Private entry") || !strings.Contains(page.Body.String(), `name="name"`) {
		t.Fatalf("create page = %d %s", page.Code, page.Body.String())
	}
	result := request(routes, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "name": {"Created privately"}, "mode": {"manual"}, "currency": {"USD"}, "variant": {"Standard"}}, cookies, nil)
	if result.Code != http.StatusSeeOther || result.Header().Get("Location") != path+"?created=1" {
		t.Fatalf("create response = %d %q", result.Code, result.Header().Get("Location"))
	}
	page = request(routes, http.MethodGet, path+"?created=1", nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "Created privately") || strings.Contains(page.Body.String(), "Private entry") || !strings.Contains(page.Body.String(), "Item saved.") {
		t.Fatalf("success page = %d %s", page.Code, page.Body.String())
	}
}
