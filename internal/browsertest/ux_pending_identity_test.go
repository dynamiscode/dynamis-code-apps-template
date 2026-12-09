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
)

func TestUXIdentityAccountDraftSurvivesNativeValidationError(t *testing.T) {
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
	fill(t, tab, "#display-name", "Unsaved profile")
	fill(t, tab, "#account-timezone", "Not/A_Timezone")
	click(t, tab, `form[action="/account/profile"] button[type="submit"]`)
	waitVisible(t, tab, `[role="alert"]`)
	if inputValue(t, tab, "#display-name") != "Unsaved profile" || inputValue(t, tab, "#account-timezone") != "Not/A_Timezone" {
		t.Fatal("profile validation discarded the native form draft")
	}
	expectNoOverflow(t, tab, 320)
}

func TestUXIdentityReminderAuthorityOffersOnlyOwnToken(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 390, 844, "")
	signIn(t, tab)
	openWorkspaceSettings(t, tab, "/settings/reminder-authority")
	waitVisible(t, tab, "#authority-token")
	if eval[bool](t, tab, `!!document.querySelector('[name="action"][value="save_other"], #authority-user-id, #authority-token-id')`) {
		t.Fatal("reminder authority offered another member's token")
	}
	if !eval[bool](t, tab, `!!document.querySelector('button[name="action"][value="save"]') && !!document.querySelector('button[name="action"][value="clear"]')`) {
		t.Fatal("reminder authority lost current-user save or clear")
	}
	expectNoOverflow(t, tab, 390)
}
