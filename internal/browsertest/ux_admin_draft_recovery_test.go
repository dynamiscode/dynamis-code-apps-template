//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXAdminDraftRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "admin-drafts.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Draft recovery"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateInvitation(ctx, actor, "duplicate@example.com", identity.Admin, time.Hour, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'draftrole',1,'Draft role','[]','[]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	workspace := "/workspaces/" + owner.WorkspaceID.String()

	typeInput := func(tab context.Context, selector, value string) {
		t.Helper()
		run(t, tab, chromedp.Focus(selector), chromedp.KeyEvent(kb.End+strings.Repeat(kb.Backspace, 40)+value))
	}
	t.Run("invitation creation failure", func(t *testing.T) {
		tab := fixture.newTab(t, 320, 800, "")
		signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
		navigate(t, tab, workspace+"/settings/invitations")
		typeInput(tab, "#invite-email", "duplicate@example.com")
		run(t, tab, chromedp.Focus("#invite-role"), chromedp.KeyEvent("a"))
		click(t, tab, `input[name="role_ids"][value="draftrole"]`)
		typeInput(tab, "#invite-life", "120")
		click(t, tab, `button[name="action"][value="create"]`)
		eventually(t, tab, `document.querySelector('[role="alert"]') && document.querySelector('#invite-email')?.value === 'duplicate@example.com' && document.querySelector('#invite-role')?.value === 'admin' && document.querySelector('#invite-life')?.value === '120' && document.querySelector('input[name="role_ids"][value="draftrole"]')?.checked`, "failed invitation did not preserve the complete draft")
		typeInput(tab, "#invite-email", "recovered@example.com")
		click(t, tab, `button[name="action"][value="create"]`)
		eventually(t, tab, `document.body.textContent.includes('recovered@example.com') && !document.querySelector('[role="alert"]')`, "corrected invitation was not created")
	})

	t.Run("deleted preset detachment", func(t *testing.T) {
		tab := fixture.newTab(t, 320, 800, "")
		signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
		base := workspace + "/settings/managed-workspaces/presets"
		navigate(t, tab, base)
		typeInput(tab, "#preset-name", "Recovery preset")
		click(t, tab, "form details:first-of-type summary")
		run(t, tab, chromedp.Focus("#grants_action"), chromedp.KeyEvent("s"))
		click(t, tab, `input[name="limits_exercise"]`)
		click(t, tab, "form details:nth-of-type(2) summary")
		run(t, tab, chromedp.Focus("#memberships_action"), chromedp.KeyEvent("s"))
		typeInput(tab, "#memberships_value", "3")
		click(t, tab, `button[value="save"]`)
		eventually(t, tab, `document.body.textContent.includes('Preset changes saved.')`, "preset was not saved")

		other := fixture.newTab(t, 320, 800, "")
		signInAs(t, other, fixtureOwnerEmail, fixturePassword)
		navigate(t, other, base)
		click(t, other, `a[href*="?preset="]`)
		waitVisible(t, other, `button[value="delete"]`)

		navigate(t, tab, base+"/invite")
		typeInput(tab, "#preset-email", "preset-recipient@example.com")
		run(t, tab, chromedp.Focus("#selected_preset"), chromedp.KeyEvent("r"))
		click(t, tab, `input[name="confirm_replace"]`)
		click(t, tab, `button[value="load"]`)
		eventually(t, tab, `document.querySelector('input[name="preset_id"]')?.value !== ''`, "preset was not loaded")
		click(t, tab, `button[value="review"]`)
		waitVisible(t, tab, `button[value="send"]`)
		if !eval[bool](t, tab, `document.body.textContent.includes('Set 3') && !!document.querySelector('input[name="review_token"]')?.value`) {
			t.Fatal("initial review omitted selected limit")
		}
		click(t, tab, `button[value="edit"]`)
		eventually(t, tab, `document.querySelector('#preset-email') && !document.querySelector('input[name="review_token"]')`, "editing did not discard the prior review")
		click(t, other, `input[name="confirm_delete"]`)
		click(t, other, `button[value="delete"]`)
		eventually(t, other, `!document.querySelector('a[href*="?preset="]')`, "preset was not deleted")
		click(t, tab, `button[value="review"]`)
		eventually(t, tab, `document.querySelector('[role="alert"]') && document.querySelector('button[value="detach"]') && !document.querySelector('input[name="review_token"]') && document.querySelector('#preset-email')?.value === 'preset-recipient@example.com' && document.querySelector('#memberships_value')?.value === '3'`, "deleted preset did not preserve the draft and require recovery")
		click(t, tab, `button[value="detach"]`)
		eventually(t, tab, `document.querySelector('input[name="preset_id"]')?.value === '' && !document.querySelector('input[name="review_token"]') && !document.querySelector('button[value="send"]') && document.querySelector('#preset-email')?.value === 'preset-recipient@example.com' && document.querySelector('#memberships_action')?.value === 'set' && document.querySelector('#memberships_value')?.value === '3' && document.querySelector('#grants_action')?.value === 'set' && document.querySelector('input[name="limits_exercise"]')?.checked`, "detachment lost choices or retained the old review")
		click(t, tab, `button[value="review"]`)
		eventually(t, tab, `document.querySelector('input[name="review_token"]')?.value && document.querySelector('button[value="send"]') && document.body.textContent.includes('preset-recipient@example.com') && document.body.textContent.includes('Set 3')`, "detached choices could not be freshly reviewed")
		click(t, tab, `button[value="send"]`)
		waitVisible(t, tab, "#preset-invitation-link")
	})
}
