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
	"github.com/chromedp/chromedp"
)

func TestUXAccountNotificationAndPasswordRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "account.db")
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
	if _, err := db.Exec(`CREATE TRIGGER account_notification_recovery_failure BEFORE INSERT ON user_notification_preferences BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`); err != nil {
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
	navigate(t, tab, "/account")
	run(t, tab, chromedp.SetValue("#notification-type", "system"), chromedp.SetValue("#notification-enabled", "false"))
	if inputValue(t, tab, "#notification-type") != "system" || inputValue(t, tab, "#notification-enabled") != "false" {
		t.Fatal("notification draft was not prepared")
	}
	click(t, tab, `form[action="/account/notifications"] button[type="submit"]`)
	waitVisible(t, tab, `[role="alert"]`)
	if inputValue(t, tab, "#notification-type") != "system" || inputValue(t, tab, "#notification-enabled") != "false" {
		t.Fatal("notification save failure discarded the draft")
	}
	if eval[bool](t, tab, `document.documentElement.outerHTML.includes("private storage failure")`) {
		t.Fatal("notification save failure exposed a storage error")
	}
	if _, err := db.Exec(`DROP TRIGGER account_notification_recovery_failure`); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `form[action="/account/notifications"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/account" && location.search.includes("saved=1")`, "notification retry did not succeed")
	navigate(t, tab, "/account")
	if !eval[bool](t, tab, `[...document.querySelectorAll('.settings-record')].some(row => row.textContent.includes('System') && row.textContent.includes('disabled'))`) {
		t.Fatal("retried notification preference was not saved")
	}

	const newPassword = "replacement-password-123"
	const confirmation = "different-password-456"
	fill(t, tab, "#current-password", fixturePassword)
	fill(t, tab, "#new-password", newPassword)
	fill(t, tab, "#password-confirmation", confirmation)
	click(t, tab, `form[action="/account/password"] button[type="submit"]`)
	waitVisible(t, tab, `[role="alert"]`)
	for _, selector := range []string{"#current-password", "#new-password", "#password-confirmation"} {
		if inputValue(t, tab, selector) != "" {
			t.Fatalf("password validation retained secret in %s", selector)
		}
	}
	for _, secret := range []string{fixturePassword, newPassword, confirmation} {
		if eval[bool](t, tab, `document.documentElement.outerHTML.includes(`+jsString(secret)+`)`) {
			t.Fatal("password validation echoed a secret")
		}
	}
	fill(t, tab, "#current-password", fixturePassword)
	fill(t, tab, "#new-password", newPassword)
	fill(t, tab, "#password-confirmation", newPassword)
	click(t, tab, `form[action="/account/password"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/account" && location.search.includes("saved=1")`, "password retry did not succeed")
	expectNoOverflow(t, tab, 320)
}
