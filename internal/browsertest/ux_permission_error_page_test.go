//go:build browser

package browsertest

import (
	"context"
	"net/http"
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

func TestUXPermissionErrorPage(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "permission-error.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Permission page"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	const privateRole = "Confidential permission page role"
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: privateRole, Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}}}}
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
	const memberEmail = "permission-page-member@example.com"
	var member identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at, email_verified_at) SELECT ?, password_hash, ?, ? FROM users WHERE id = ? RETURNING id`, memberEmail, now, now, owner.UserID).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, actor, member, identity.Member, identity.AuditContext{}, roles[0].ID); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/roles"
	ownerTab := fixture.newTab(t, 1024, 800, "")
	signInAs(t, ownerTab, fixtureOwnerEmail, fixturePassword)
	if status := fixture.navigateStatus(t, ownerTab, path); status != http.StatusOK {
		t.Fatalf("owner roles page status = %d, want 200", status)
	}
	eventually(t, ownerTab, `document.body.textContent.includes(`+jsString(privateRole)+`)`, "owner could not see the private role")

	for _, mode := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(mode.name, func(t *testing.T) {
			tab := fixture.newTab(t, 1024, 800, "")
			signInAs(t, tab, memberEmail, fixturePassword)
			if mode.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			if status := fixture.navigateStatus(t, tab, path); status != http.StatusForbidden {
				t.Fatalf("restricted roles page status = %d, want 403", status)
			}
			eventually(t, tab, `document.title.includes('Forbidden') && document.querySelector('h1')?.textContent.trim() === 'Forbidden' && document.body.textContent.includes('The request could not be completed.')`, "denial page did not explain the forbidden request")
			if eval[bool](t, tab, `document.documentElement.outerHTML.includes(`+jsString(privateRole)+`)`) {
				t.Fatal("denial page exposed the private role")
			}
			expectFocused(t, tab, "h1")
			press(t, tab, kb.Tab)
			expectFocused(t, tab, `main a[href="/"]`)
			press(t, tab, kb.Enter)
			eventually(t, tab, `location.pathname === '/' || /^\/workspaces\/[^/]+$/.test(location.pathname)`, "home link did not return the member to an accessible page")
			if eval[bool](t, tab, `document.body.textContent.includes('Forbidden')`) {
				t.Fatal("home link returned another forbidden page")
			}
		})
	}
}
