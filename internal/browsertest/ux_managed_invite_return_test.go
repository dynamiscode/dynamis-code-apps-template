//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
)

func TestManagedInviteReturnAfterSessionFailure(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "managed-return.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Return manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	const email, password = "return-recipient@example.com", "return-recipient-password"
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, email, identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	mailer := &managedBrowserMailer{}
	server := httptest.NewUnstartedServer(nil)
	handler, err := web.NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "http://"+server.Listener.Addr().String(), mailer)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	handler.SetWorkspaceMode(config.WorkspaceModeMulti)
	server.Config.Handler = handler.Routes()
	server.Start()
	defer server.Close()

	tab := fixture.newTab(t, 1280, 900, "")
	// Avoid the shared browser helpers' URL diagnostics on secret-bearing pages.
	action := func(steps ...chromedp.Action[chromedp.Void]) {
		t.Helper()
		deadline, cancel := context.WithTimeout(tab, 10*time.Second)
		defer cancel()
		if err := chromedp.Do(deadline, steps...); err != nil {
			t.Fatal("browser action failed")
		}
	}
	action(chromedp.Navigate(server.URL+"/managed-invitations/"+invitation.Secret), chromedp.WaitVisible(`button[value="register"]`), chromedp.Click(`button[value="register"]`), chromedp.WaitVisible(`[role="status"]`))
	mailer.mu.Lock()
	verification := regexp.MustCompile(`/managed-invitations/verify/[A-Za-z0-9_-]+`).FindString(mailer.body)
	mailer.mu.Unlock()
	if verification == "" {
		t.Fatal("verification email contained no link")
	}
	action(chromedp.Navigate(server.URL+verification), chromedp.WaitVisible("#managed-password"), chromedp.SendKeys("#managed-password", password))
	if _, err := db.Exec(`CREATE TRIGGER reject_session BEFORE INSERT ON sessions BEGIN SELECT RAISE(FAIL, 'session unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	action(chromedp.Click(`button[type="submit"]`), chromedp.WaitVisible("#email"))
	if !eval[bool](t, tab, `location.pathname === "/login" && new URLSearchParams(location.search).get("return_to") === "/managed-invitations/continue"`) {
		t.Fatal("registration did not redirect to sign-in with the invitation return path")
	}
	if _, err := db.Exec(`DROP TRIGGER reject_session`); err != nil {
		t.Fatal(err)
	}
	fill(t, tab, "#email", email)
	fill(t, tab, "#password", password)
	click(t, tab, `button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/managed-invitations/continue" && document.body.textContent.includes("Return manager") && !!document.querySelector("#managed-name")`, "sign-in did not return to the invitation")
	fill(t, tab, "#managed-name", "Recovered workspace")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Recovered workspace")`, "recovered invitation was not accepted")
}
