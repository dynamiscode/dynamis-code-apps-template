//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp/kb"
)

func TestSecurityAuthenticatorSetupRecoversAfterReauthenticationFailure(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "security.db")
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
	auth, err := identity.NewServiceWithMFA(db, cfg.Database.Driver, identity.MFAConfig{
		Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"),
		RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"}, DisplayName: "Test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Test"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, "/security")
	if !eval[bool](t, tab, `document.querySelector('#passkey-enroll button[type="submit"]').disabled && [...document.querySelectorAll('noscript p')].some(p => p.textContent.trim() && p.getClientRects().length)`) {
		t.Fatal("no-script page did not explain unavailable passkeys or prevent API submission")
	}
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: false})
	navigate(t, tab, "/security")
	fill(t, tab, "#totp-password", "incorrect-password")
	grantKeyboardActivate(t, tab, `form[action="/security/totp/start"] button[type="submit"]`, kb.Enter)
	waitVisible(t, tab, `[role="alert"]`)
	waitVisible(t, tab, `form[action="/security/totp/start"]`)
	expectNoOverflow(t, tab, 320)
	fill(t, tab, "#totp-password", fixturePassword)
	grantKeyboardActivate(t, tab, `form[action="/security/totp/start"] button[type="submit"]`, kb.Enter)
	waitVisible(t, tab, `form[action="/security/totp/complete"]`)
	expectNoOverflow(t, tab, 320)
}
