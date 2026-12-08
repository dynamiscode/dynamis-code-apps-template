package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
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
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), `name="remove_USD"`) || strings.Contains(page.Body.String(), `name="snapshot"`) || strings.Contains(page.Body.String(), "/settings/general") {
		t.Fatalf("write-only page = %d %s", page.Code, page.Body.String())
	}
	match := regexp.MustCompile(`name="revision" value="([^"]+)"`).FindStringSubmatch(page.Body.String())
	if len(match) != 2 {
		t.Fatal("write-only page did not provide a revision")
	}
	token := match[1]
	secondSession, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	secondCookies := []*http.Cookie{{Name: "session", Value: secondSession.Secret}, {Name: "csrf", Value: secondSession.CSRFSecret}}
	secondPage := request(h.Routes(), http.MethodGet, path, nil, secondCookies, nil)
	secondMatch := regexp.MustCompile(`name="revision" value="([^"]+)"`).FindStringSubmatch(secondPage.Body.String())
	if secondPage.Code != http.StatusOK || len(secondMatch) != 2 {
		t.Fatalf("second write-only page = %d %s", secondPage.Code, secondPage.Body.String())
	}
	invalid := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "revision": {token}, "new_code": {"EUR"}, "default": {"USD"}}, cookies, nil)
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), `value="EUR" selected`) {
		t.Fatalf("invalid default = %d %s", invalid.Code, invalid.Body.String())
	}
	before, err := currency.NewService(db, auth).ListCurrencies(ctx, owner, boot.WorkspaceID)
	if err != nil || len(before) != 1 || before[0].Code != "USD" || !before[0].Default {
		t.Fatalf("invalid save changed currencies = %+v, %v", before, err)
	}
	writer, err := auth.Authorize(ctx, user, boot.WorkspaceID, "currencies:update")
	if err != nil {
		t.Fatal(err)
	}
	if err := currency.NewService(db, auth).SetCurrenciesAtRevision(ctx, writer, boot.WorkspaceID, before, before, 0); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("conditional save without read permission: %v", err)
	}
	result := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "revision": {token}, "new_code": {"EUR"}}, cookies, nil)
	if result.Code != http.StatusSeeOther || result.Header().Get("Location") != path+"?saved=1" {
		t.Fatalf("write-only save = %d %q", result.Code, result.Header().Get("Location"))
	}
	stale := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {secondSession.CSRFSecret}, "revision": {secondMatch[1]}, "new_code": {"GBP"}, "default": {"__new"}}, secondCookies, nil)
	if stale.Code != http.StatusConflict || !strings.Contains(stale.Body.String(), `value="GBP" selected`) || !strings.Contains(stale.Body.String(), `value="__new" checked`) || strings.Contains(stale.Body.String(), `name="remove_EUR"`) {
		t.Fatalf("stale write-only draft: %d %s", stale.Code, stale.Body.String())
	}
	if strings.Contains(stale.Body.String(), "Current saved currencies") || !strings.Contains(stale.Body.String(), "Reload currency settings") {
		t.Fatal("write-only conflict exposed saved currencies or omitted recovery")
	}
	for _, revision := range []string{"-1", "invalid"} {
		response := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "revision": {revision}, "new_code": {"GBP"}}, cookies, nil)
		if response.Code != http.StatusConflict {
			t.Fatalf("invalid revision %q: %d %s", revision, response.Code, response.Body.String())
		}
	}
	missing := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "new_code": {"GBP"}, "default": {"__new"}}, cookies, nil)
	if missing.Code != http.StatusConflict {
		t.Fatalf("missing revision: %d %s", missing.Code, missing.Body.String())
	}
	currencies, err := currency.NewService(db, auth).ListCurrencies(ctx, owner, boot.WorkspaceID)
	if err != nil || len(currencies) != 2 || currencies[0].Code != "USD" || !currencies[0].Default || currencies[1].Code != "EUR" {
		t.Fatalf("preserved currencies = %+v, %v", currencies, err)
	}
	fresh := request(h.Routes(), http.MethodGet, path, nil, secondCookies, nil)
	freshMatch := regexp.MustCompile(`name="revision" value="([^"]+)"`).FindStringSubmatch(fresh.Body.String())
	if fresh.Code != http.StatusOK || len(freshMatch) != 2 {
		t.Fatalf("fresh write-only page = %d %s", fresh.Code, fresh.Body.String())
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES ($1, 'GBP', 2, FALSE)`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspace_currencies WHERE workspace_id = $1 AND code = 'GBP'`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	aba := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {secondSession.CSRFSecret}, "revision": {freshMatch[1]}, "new_code": {"GBP"}, "default": {"__new"}}, secondCookies, nil)
	if aba.Code != http.StatusConflict || !strings.Contains(aba.Body.String(), `value="GBP" selected`) || !strings.Contains(aba.Body.String(), `value="__new" checked`) {
		t.Fatalf("ABA write-only draft: %d %s", aba.Code, aba.Body.String())
	}
	currencies, err = currency.NewService(db, auth).ListCurrencies(ctx, owner, boot.WorkspaceID)
	if err != nil || len(currencies) != 2 || currencies[0].Code != "USD" || !currencies[0].Default || currencies[1].Code != "EUR" {
		t.Fatalf("ABA save changed currencies = %+v, %v", currencies, err)
	}
}
