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
)

func TestUXDeniedMemberRemovalRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "denied-recovery.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Denied recovery"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Member remover", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}, {Permission: identity.MembersRead}, {Permission: identity.MembersDelete}}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, actor)
	if err != nil || len(roles) != 1 {
		t.Fatalf("member remover role: %v, %v", roles, err)
	}
	managerRole := roles[0].ID
	change = identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Member reader", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}}}}
	preview, err = auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err = auth.ListWorkspaceRoles(ctx, actor)
	if err != nil || len(roles) != 2 {
		t.Fatalf("member reader role: %v, %v", roles, err)
	}
	var readerRole identity.WorkspaceRoleID
	for _, role := range roles {
		if role.Name == "Member reader" {
			readerRole = role.ID
		}
	}
	if readerRole == "" {
		t.Fatal("member reader role missing")
	}
	const managerEmail = "removal-manager@example.com"
	const targetEmail = "removal-target@example.com"
	var manager, target identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for email, user := range map[string]*identity.UserID{managerEmail: &manager, targetEmail: &target} {
		if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at, email_verified_at) SELECT ?, password_hash, ?, ? FROM users WHERE id = ? RETURNING id`, email, now, now, owner.UserID).Scan(user); err != nil {
			t.Fatal(err)
		}
	}
	if err := auth.AddMember(ctx, actor, manager, identity.Member, identity.AuditContext{}, managerRole); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, actor, target, identity.Member, identity.AuditContext{}, readerRole); err != nil {
		t.Fatal(err)
	}
	var managerMember, targetMember identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, manager).Scan(&managerMember); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, target).Scan(&targetMember); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, managerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/members"
	navigate(t, tab, path)
	form := `form[data-webmcp-actions="member-remove"][data-webmcp-id="` + targetMember.String() + `"]`
	row := `.list-view-table tr:has(` + form + `)`
	waitVisible(t, tab, row+" summary")
	click(t, tab, row+" summary")
	click(t, tab, row+` input[name="confirm_remove"]`)

	if err := auth.SetMemberWorkspaceRoles(ctx, actor, managerMember, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	click(t, tab, row+` button[name="action"][value="remove"]`)
	eventually(t, tab, `document.querySelector('h1')?.textContent.trim() === 'Forbidden' && document.body.textContent.includes('The request could not be completed.')`, "stale removal did not show a safe denial")
	if eval[bool](t, tab, `document.body.textContent.includes(`+jsString(targetEmail)+`)`) {
		t.Fatal("denial exposed the target member")
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, target).Scan(&count); err != nil || count != 1 {
		t.Fatalf("target membership after denied removal: count=%d, err=%v", count, err)
	}

	if err := auth.SetMemberWorkspaceRoles(ctx, actor, managerMember, []identity.WorkspaceRoleID{managerRole}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	navigate(t, tab, path)
	waitVisible(t, tab, row+" summary")
	click(t, tab, row+" summary")
	click(t, tab, row+` input[name="confirm_remove"]`)
	click(t, tab, row+` button[name="action"][value="remove"]`)
	eventually(t, tab, `!`+rowTextCheck(targetEmail, ""), "authorized removal did not update the member list")
	if err := db.QueryRow(`SELECT count(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, target).Scan(&count); err != nil || count != 0 {
		t.Fatalf("target membership after authorized removal: count=%d, err=%v", count, err)
	}
}
