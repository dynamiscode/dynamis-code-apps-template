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

func TestUXRoleDraftRecoveryAndPermissionLoss(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "role-recovery.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Role recovery"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Role manager", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}, {Permission: identity.RolesCreate}}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, actor)
	if err != nil || len(roles) != 1 {
		t.Fatalf("manager role: %v, %v", roles, err)
	}
	managerRole := roles[0].ID
	var user identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at, email_verified_at) SELECT ?, password_hash, ?, ? FROM users WHERE id = ? RETURNING id`, "role-manager@example.com", now, now, owner.UserID).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, actor, user, identity.Member, identity.AuditContext{}, managerRole); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, user).Scan(&member); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, "role-manager@example.com", fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/roles/new"
	navigate(t, tab, path)
	waitVisible(t, tab, "#role-name")
	run(t, tab, chromedp.SendKeys("#role-name", "Original draft"))
	click(t, tab, `button[name="action"][value="preview"]`)
	waitVisible(t, tab, `input[name="confirm"]`)
	run(t, tab, chromedp.Focus("#role-name"), chromedp.KeyEvent(kb.End), chromedp.SendKeys("#role-name", " revised"))
	click(t, tab, `input[name="confirm"]`)
	click(t, tab, `button[name="action"][value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("This preview is out of date") && document.querySelector('#role-name')?.value === 'Original draft revised' && !document.querySelector('input[name="preview_token"]')`, "stale preview did not retain the revised draft")
	click(t, tab, `button[name="action"][value="preview"]`)
	waitVisible(t, tab, `input[name="confirm"]`)
	click(t, tab, `input[name="confirm"]`)
	click(t, tab, `button[name="action"][value="apply"]`)
	eventually(t, tab, `location.pathname.endsWith('/settings/roles') && document.body.textContent.includes('Original draft revised')`, "reviewed draft was not saved")

	navigate(t, tab, path)
	waitVisible(t, tab, "#role-name")
	run(t, tab, chromedp.SendKeys("#role-name", "Access lost draft"))
	click(t, tab, `button[name="action"][value="preview"]`)
	waitVisible(t, tab, `input[name="confirm"]`)
	if err := auth.SetMemberWorkspaceRoles(ctx, actor, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `input[name="confirm"]`)
	click(t, tab, `button[name="action"][value="apply"]`)
	eventually(t, tab, `document.querySelector('[role="alert"]')?.textContent.includes('current access') && document.querySelector('#role-draft')?.value.includes('Access lost draft') && !document.querySelector('input[name="preview_token"]')`, "permission loss did not preserve the submitted draft safely")
	if err := auth.SetMemberWorkspaceRoles(ctx, actor, member, []identity.WorkspaceRoleID{managerRole}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[name="action"][value="preview"]`)
	eventually(t, tab, `document.querySelector('#role-name')?.value === 'Access lost draft' && !!document.querySelector('input[name="confirm"]')`, "restored access did not allow the retained draft to be reviewed")
	click(t, tab, `input[name="confirm"]`)
	click(t, tab, `button[name="action"][value="apply"]`)
	eventually(t, tab, `location.pathname.endsWith('/settings/roles') && document.body.textContent.includes('Access lost draft')`, "restored draft was not saved")
}
