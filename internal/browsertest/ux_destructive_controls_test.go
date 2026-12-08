//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestMemberRemovalKeyboardCancellationAndServerConfirmation(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "destructive-controls.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Confirmation"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	const memberEmail = "confirmation-member@example.com"
	invitation, err := auth.CreateInvitation(ctx, actor, memberEmail, identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, memberFixturePassword, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/members"
	navigate(t, tab, path)
	eventually(t, tab, rowTextCheck(memberEmail, ""), "member row missing")
	const row = `.list-view-table tbody tr:has(form[data-webmcp-actions="member-remove"])`
	const summary = row + ` details > summary`
	const checkbox = row + ` form[data-webmcp-actions="member-remove"] input[name="confirm_remove"]`
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	waitVisible(t, tab, checkbox)
	run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
	if !eval[bool](t, tab, `document.querySelector('`+checkbox+`').checked`) {
		t.Fatal("keyboard did not select removal confirmation")
	}
	run(t, tab, chromedp.KeyEvent(" "))
	run(t, tab, chromedp.Focus(row+` form[data-webmcp-actions="member-remove"] button`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `(() => {
		const checkbox = document.querySelector('`+checkbox+`');
		const summary = checkbox.form.querySelector('.error-summary[role="alert"]');
		return !checkbox.checked && checkbox.required && !checkbox.validity.valid &&
			document.activeElement === summary &&
			!!summary.querySelector('a[href="#' + checkbox.id + '"]');
	})()`, "unconfirmed removal did not focus an error summary linked to the confirmation")
	run(t, tab, chromedp.KeyEvent(kb.Tab))
	eventually(t, tab, `document.activeElement === document.querySelector('`+row+` form[data-webmcp-actions="member-remove"] .error-summary a')`, "error summary link did not receive keyboard focus")
	pressDialogEnter(t, tab)
	eventually(t, tab, `document.activeElement === document.querySelector('`+checkbox+`')`, "error summary did not return focus to confirmation")
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `!document.querySelector('`+row+` details').open`, "keyboard did not close member actions")

	const form = row + ` form[data-webmcp-actions="member-remove"]`
	csrf := inputValue(t, tab, form+` input[name="csrf"]`)
	memberID := inputValue(t, tab, form+` input[name="member_id"]`)
	if status := postStatus(t, tab, path, map[string]string{"csrf": csrf, "member_id": memberID, "action": "remove"}); status != 422 {
		t.Fatalf("unconfirmed removal status = %d, want 422", status)
	}
	navigate(t, tab, path)
	eventually(t, tab, rowTextCheck(memberEmail, ""), "unconfirmed removal changed the member list")
	member := fixture.newTab(t, 1280, 900, "")
	signInAs(t, member, memberEmail, memberFixturePassword)
	if status := fixture.navigateStatus(t, member, "/workspaces/"+owner.WorkspaceID.String()); status != 200 {
		t.Fatalf("member workspace after canceled removal = %d, want 200", status)
	}
}
