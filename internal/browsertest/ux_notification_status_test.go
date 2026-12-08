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
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp/kb"
)

func TestUXNotificationStatusAndRecipientIsolation(t *testing.T) {
	fixture := newFixture(t)
	for _, mode := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(mode.name, func(t *testing.T) {
			ctx := context.Background()
			cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
			if err != nil {
				t.Fatal(err)
			}
			cfg.Database.Driver = config.SQLite
			cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "notifications.db")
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
			owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Notification status"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
			if err != nil {
				t.Fatal(err)
			}
			change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Restricted member", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}}}}
			preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
			if err != nil {
				t.Fatal(err)
			}
			if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			roles, err := auth.ListWorkspaceRoles(ctx, actor)
			if err != nil || len(roles) != 1 {
				t.Fatalf("restricted role: %v, %v", roles, err)
			}
			const memberEmail = "notification-status-member@example.com"
			var member identity.UserID
			now := time.Now().UTC().Format(time.RFC3339Nano)
			if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at, email_verified_at) SELECT ?, password_hash, ?, ? FROM users WHERE id = ? RETURNING id`, memberEmail, now, now, owner.UserID).Scan(&member); err != nil {
				t.Fatal(err)
			}
			var memberID identity.MemberID
			if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, member, identity.Member, now).Scan(&memberID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`, owner.WorkspaceID, memberID, roles[0].ID); err != nil {
				t.Fatal(err)
			}
			handler, err := web.NewHandler(auth, cfg.HTTP, "")
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(handler.Routes())
			t.Cleanup(server.Close)

			ownerTab := fixture.newTab(t, 320, 800, "")
			signInOn(t, ownerTab, server.URL)
			if mode.noJS {
				call(t, ownerTab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigateTo(t, ownerTab, server.URL+"/notifications")
			eventually(t, ownerTab, `(() => {
				const empty = document.querySelector('[aria-labelledby="notification-empty-title"]');
				return empty?.getClientRects().length > 0 && empty.textContent.includes('No notifications.') &&
					empty.textContent.includes('Updates you receive will appear here.') &&
					empty.querySelector('a[href="/account"]')?.textContent.includes('Manage notification preferences') &&
					document.querySelector('[data-unread-count]')?.textContent.trim() === '0';
			})()`, "empty notification state or unread count was not visible")

			create := func(recipient identity.UserID, title string) {
				t.Helper()
				_, err := auth.CreateNotification(ctx, identity.Principal{AuthMethod: "system"}, identity.NotificationInput{
					RecipientUserID: recipient, WorkspaceID: owner.WorkspaceID,
					NotificationType: "system", Title: title, Body: title + " body",
				}, identity.AuditContext{})
				if err != nil {
					t.Fatal(err)
				}
			}
			create(owner.UserID, "Owner first notice")
			create(owner.UserID, "Owner second notice")
			create(member, "Member private notice")
			navigateTo(t, ownerTab, server.URL+"/notifications")
			eventually(t, ownerTab, `(() => {
				const cards = [...document.querySelectorAll('.notification-list li')];
				return document.querySelector('[data-unread-count]')?.textContent.trim() === '2' &&
					['Owner first notice', 'Owner second notice'].every(title => {
						const card = cards.find(card => card.querySelector('h2')?.textContent.trim() === title);
						return card?.getClientRects().length > 0 && [...card.querySelectorAll('span')].some(s => s.textContent.trim() === 'Unread' && s.getClientRects().length > 0) &&
							card.querySelector('button')?.textContent.trim() === 'Mark as read';
					}) && !document.body.textContent.includes('Member private notice');
			})()`, "owner unread notices, count, or recipient isolation were incorrect")
			grantKeyboardActivate(t, ownerTab, `.notification-list li:last-child button`, kb.Enter)
			eventually(t, ownerTab, `(() => {
				const cards = [...document.querySelectorAll('.notification-list li')];
				const read = cards.find(card => [...card.querySelectorAll('span')].some(s => s.textContent.trim() === 'read' && s.getClientRects().length > 0));
				const unread = cards.find(card => [...card.querySelectorAll('span')].some(s => s.textContent.trim() === 'Unread' && s.getClientRects().length > 0));
				return document.querySelector('[data-unread-count]')?.textContent.trim() === '1' && read && !read.querySelector('button') &&
					unread?.querySelector('button')?.textContent.trim() === 'Mark as read';
			})()`, "marking a notice read did not update its status and unread count")

			memberTab := fixture.newTab(t, 320, 800, "")
			navigateTo(t, memberTab, server.URL+"/login")
			fill(t, memberTab, "#email", memberEmail)
			fill(t, memberTab, "#password", fixturePassword)
			click(t, memberTab, `button[type="submit"]`)
			eventually(t, memberTab, `location.pathname === '/' || /^\/workspaces\/[^/]+$/.test(location.pathname)`, "member sign-in did not reach a workspace")
			if mode.noJS {
				call(t, memberTab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigateTo(t, memberTab, server.URL+"/notifications")
			eventually(t, memberTab, `(() => {
				const text = document.body.textContent;
				return text.includes('Member private notice') && !text.includes('Owner first notice') && !text.includes('Owner second notice') &&
					document.querySelector('[data-unread-count]')?.textContent.trim() === '1';
			})()`, "member notification page exposed another recipient or showed the wrong unread count")
		})
	}
}
