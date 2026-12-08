//go:build browser

package browsertest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
)

func TestMCPConsentDenialInBrowser(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "consent.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Test"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	callbacks := make(chan url.Values, 1)
	callback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callbacks <- r.URL.Query()
		_, _ = w.Write([]byte("Callback received"))
	}))
	defer callback.Close()
	client, err := auth.RegisterOAuthClient(ctx, "Browser client", []string{callback.URL + "/callback"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	const resource = "https://app.example.com/mcp"
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableMCPOAuth(resource)
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 390, 844, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	params := url.Values{
		"response_type": {"code"}, "client_id": {client.ClientID}, "redirect_uri": {callback.URL + "/callback"},
		"code_challenge": {"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"}, "code_challenge_method": {"S256"},
		"resource": {resource}, "scope": {"resources:read"}, "state": {"browser-state"},
	}
	navigate(t, tab, "/oauth/authorize?"+params.Encode())
	waitVisible(t, tab, `input[name="workspace_id"]`)
	if !eval[bool](t, tab, `!!document.querySelector('input[name="workspace_id"]:checked') && document.querySelector('input[name="workspace_id"]').required && !document.querySelector('button[name="decision"][value="approve"]').formNoValidate && document.querySelector('button[name="decision"][value="deny"]').formNoValidate`) {
		t.Fatal("consent controls lost workspace selection or submit validation")
	}
	assertTabFocus(t, tab, `.skip-link`)
	assertTabFocus(t, tab, `input[name="workspace_id"]:checked`)
	press(t, tab, " ")
	if !eval[bool](t, tab, `document.activeElement.matches('input[name="workspace_id"]:checked')`) {
		t.Fatal("keyboard activation lost the selected workspace")
	}
	assertTabFocus(t, tab, `button[name="decision"][value="approve"]`)
	assertTabFocus(t, tab, `button[name="decision"][value="deny"]`)
	press(t, tab, "\r")
	select {
	case values := <-callbacks:
		if values.Get("error") != "access_denied" || values.Get("state") != "browser-state" || values.Has("code") {
			t.Fatalf("denial callback: %v", values)
		}
	case <-time.After(actionWait):
		t.Fatal("denial did not reach the client callback")
	}
}
