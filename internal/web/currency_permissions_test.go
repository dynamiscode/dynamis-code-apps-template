package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestCurrencyUpdateOnlyPreservesHiddenConfiguration(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Currencies",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	h.SetCurrencyService(currency.NewService(db, auth))
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'currency-writer', 1, 'Currency writer', '[]', '[{"Permission":"currencies:update"}]')`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('currency-writer@example.com','now') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, owner, user, identity.Member, identity.AuditContext{}, "currency-writer"); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + boot.WorkspaceID.String() + "/settings/currencies"
	page := request(h.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), `name="remove_USD"`) || strings.Contains(page.Body.String(), "/settings/general") {
		t.Fatalf("write-only page = %d %s", page.Code, page.Body.String())
	}
	result := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "new_code": {"EUR"}}, cookies, nil)
	if result.Code != http.StatusSeeOther || result.Header().Get("Location") != path+"?saved=1" {
		t.Fatalf("write-only save = %d %q", result.Code, result.Header().Get("Location"))
	}
	currencies, err := currency.NewService(db, auth).ListCurrencies(ctx, owner, boot.WorkspaceID)
	if err != nil || len(currencies) != 2 || currencies[0].Code != "USD" || !currencies[0].Default || currencies[1].Code != "EUR" {
		t.Fatalf("preserved currencies = %+v, %v", currencies, err)
	}
}
