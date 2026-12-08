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
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestInvitationListKeyboardAndRestrictedAccess(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "invitations.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Invitation list"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateInvitation(ctx, actor, "existing@example.com", identity.Admin, time.Hour, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'offered',1,'Offered','[]','[]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	sessions := make(map[string]identity.NewSession)
	for _, role := range []struct{ name, permission string }{{"creator", "invitations:create"}, {"reader", "invitations:read"}} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, owner.WorkspaceID, role.name, role.name, `[{"Permission":"`+role.permission+`"}]`); err != nil {
			t.Fatal(err)
		}
		var user identity.UserID
		now := time.Now().UTC().Format(time.RFC3339Nano)
		if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES (?,?) RETURNING id`, role.name+"@example.com", now).Scan(&user); err != nil {
			t.Fatal(err)
		}
		var member identity.MemberID
		if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, owner.WorkspaceID, user, now).Scan(&member); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,?)`, owner.WorkspaceID, member, role.name); err != nil {
			t.Fatal(err)
		}
		session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		sessions[role.name] = session
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/invitations"
	checkList := func(t *testing.T, tab context.Context) {
		t.Helper()
		region := `[role="region"][aria-labelledby="invitation-list-title"]`
		eventually(t, tab, `(() => {
			const region = document.querySelector('[role="region"][aria-labelledby="invitation-list-title"]');
			const row = [...(region?.querySelectorAll('tbody tr') || [])].find(row => row.textContent.includes('existing@example.com'));
			const help = document.getElementById(region?.getAttribute('aria-describedby'));
			return !!row && row.getClientRects().length > 0 && region.tabIndex === 0 &&
				!!document.getElementById(region.getAttribute('aria-labelledby'))?.textContent.trim() &&
				!!help?.textContent.trim() && region.scrollWidth > region.clientWidth &&
				document.documentElement.scrollWidth <= innerWidth;
		})()`, "invitation list is not visible, labelled, or contained on mobile")
		run(t, tab, chromedp.Focus(region), chromedp.KeyEvent(kb.ArrowRight))
		eventually(t, tab, `document.querySelector('[role="region"][aria-labelledby="invitation-list-title"]').scrollLeft > 0`, "keyboard did not scroll invitation list")
	}

	ownerTab := fixture.newTab(t, 320, 800, "")
	signInAs(t, ownerTab, fixtureOwnerEmail, fixturePassword)
	navigate(t, ownerTab, path)
	checkList(t, ownerTab)
	waitVisible(t, ownerTab, `input[name="confirm_revoke"]`)
	run(t, ownerTab, chromedp.Focus(`input[name="confirm_revoke"]`), chromedp.KeyEvent(" "))
	if !eval[bool](t, ownerTab, `(() => { const input = document.querySelector('input[name="confirm_revoke"]'); const region = input.closest('[role="region"]'); const r = input.getBoundingClientRect(), p = region.getBoundingClientRect(); return document.activeElement === input && r.width > 0 && r.left >= p.left && r.right <= p.right; })()`) {
		t.Fatal("keyboard focus did not reveal the invitation action")
	}
	if !eval[bool](t, ownerTab, `document.querySelector('input[name="confirm_revoke"]')?.checked`) {
		t.Fatal("keyboard did not toggle invitation revocation confirmation")
	}

	for _, role := range []string{"creator", "reader"} {
		t.Run(role, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			session := sessions[role]
			call(t, tab, network.SetCookie, network.SetCookieParams{Name: "session", Value: session.Secret, URL: fixture.baseURL, Path: "/"})
			call(t, tab, network.SetCookie, network.SetCookieParams{Name: "csrf", Value: session.CSRFSecret, URL: fixture.baseURL, Path: "/"})
			navigate(t, tab, path)
			if role == "reader" {
				checkList(t, tab)
				if eval[bool](t, tab, `!!document.querySelector('#invite-email, [name="action"][value="resend"], [name="action"][value="revoke"]')`) {
					t.Fatal("read-only member saw invitation mutation controls")
				}
				return
			}
			waitVisible(t, tab, "#invite-email")
			if eval[bool](t, tab, `!!document.querySelector('#invitation-list-title') || document.body.textContent.includes('existing@example.com')`) {
				t.Fatal("create-only member saw existing invitations")
			}
			run(t, tab, chromedp.Focus("#invite-email"), chromedp.KeyEvent("new@example.com"), chromedp.Focus(`input[name="role_ids"][value="offered"]`), chromedp.KeyEvent(" "), chromedp.Focus(`button[name="action"][value="create"]`), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `document.querySelector('[role="status"]')?.textContent.includes('The request was processed.')`, "keyboard invitation submission did not complete")
			if eval[bool](t, tab, `!!document.querySelector('#invitation-list-title, input[aria-label="Copy this invitation link"]') || document.body.textContent.includes('existing@example.com')`) {
				t.Fatal("create-only submission disclosed invitation details")
			}
		})
	}
}
