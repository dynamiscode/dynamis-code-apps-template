//go:build browser

package browsertest

import (
	"context"
	"fmt"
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

func TestManagedWorkspaceGrantJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "grants.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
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
	managerPath := "/workspaces/" + owner.WorkspaceID.String() + "/settings/managed-workspaces"
	navigate(t, tab, managerPath)
	fill(t, tab, "#managed-email", fixtureOwnerEmail)
	click(t, tab, `input[name="limits_exercise"]`)
	click(t, tab, `input[name="limits_delegate"]`)
	click(t, tab, `button[value="review"]`)
	eventually(t, tab, `document.body.textContent.includes("delegation allowed")`, "offer review omitted selected grants")
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, "#managed-invitation-link")
	if !eval[bool](t, tab, `(() => { const region = document.querySelector('[role="region"][aria-label="Workspace creation invitations table"]'); return region && region.scrollWidth > region.clientWidth && document.documentElement.scrollWidth <= innerWidth; })()`) {
		t.Fatal("invitation table is not contained in a horizontal scroll region at 320px")
	}
	run(t, tab, chromedp.Focus(`[role="region"][aria-label="Workspace creation invitations table"]`), chromedp.KeyEvent(kb.ArrowRight))
	eventually(t, tab, `document.querySelector('[role="region"][aria-label="Workspace creation invitations table"]').scrollLeft > 0`, "invitation table could not be scrolled by keyboard")
	link := eval[string](t, tab, `document.querySelector('#managed-invitation-link').value`)
	navigate(t, tab, link)
	waitVisible(t, tab, "#managed-name")
	if !eval[bool](t, tab, `document.body.textContent.includes("delegation allowed") && document.body.textContent.includes("management not allowed")`) {
		t.Fatal("recipient did not see exact offer")
	}
	fill(t, tab, "#managed-name", "Managed child")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `!location.pathname.startsWith('/managed-invitations')`, "acceptance did not navigate to workspace")
	childPath := eval[string](t, tab, `location.pathname`)
	navigate(t, tab, managerPath)
	grantKeyboardActivate(t, tab, `a[href$="/grants"]`, kb.Enter)
	grantKeyboardActivate(t, tab, `input[name="limits_delegate"]`, " ")
	grantKeyboardActivate(t, tab, `input[name="features_exercise"]`, " ")
	eval[string](t, tab, `document.querySelector('input[name="revision"]').value = "-1"`)
	grantKeyboardActivate(t, tab, `button[value="preview"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("request or your authority changed") && document.querySelector('input[name="features_exercise"]').checked && !document.querySelector('input[name="limits_delegate"]').checked`, "stale review did not preserve the manager's draft")
	grantKeyboardActivate(t, tab, `button[value="preview"]`, kb.Enter)
	eventually(t, tab, `!!document.querySelector('input[name="review_token"]')`, "corrected review did not open")
	eval[string](t, tab, `document.querySelector('input[name="review_token"]').value = "invalid"`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("request or your authority changed") && document.querySelector('input[name="features_exercise"]').checked && !document.querySelector('input[name="limits_delegate"]').checked`, "failed confirmation lost the manager's draft")
	grantKeyboardActivate(t, tab, `button[value="preview"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("Workspace: Managed child.") && document.body.textContent.includes("Managed by Manager.") && document.querySelector('button[value="edit"]')?.textContent.trim() === "Edit grants"`, "grant review did not identify the target, manager, and edit action")
	eventually(t, tab, `document.body.textContent.includes("Nothing changes until the owner approves the entire request")`, "mixed request did not explain atomic approval")
	if !eval[bool](t, tab, `document.body.textContent.includes("No downstream delegated authority is currently affected")`) {
		t.Fatal("review falsely reported downstream losses without descendants")
	}
	if eval[bool](t, tab, `!!document.querySelector('input[name="impact_graph_revision"]') || !document.querySelector('input[name="review_token"]')?.value`) {
		t.Fatal("review did not use an opaque scoped token")
	}
	if !eval[bool](t, tab, `[...document.querySelectorAll('li')].some(li => li.textContent.includes('Limits') && li.textContent.includes('delegation allowed') && li.textContent.includes('delegation not allowed')) && [...document.querySelectorAll('li')].some(li => li.textContent.includes('Features') && li.textContent.includes('management not allowed') && li.textContent.includes('management allowed'))`) {
		t.Fatal("mixed review did not identify changed rights")
	}
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("owner has been asked")`, "mixed request was not submitted")
	navigate(t, tab, childPath+"/settings/management")
	waitVisible(t, tab, `button[value="reject"]`)
	if !eval[bool](t, tab, `[...document.querySelectorAll('h2')].find(h => h.textContent.trim() === 'Direct grants').nextElementSibling.textContent.includes('delegation allowed') && document.body.textContent.includes('Approval requested')`) {
		t.Fatal("mixed request did not leave existing authority in place")
	}
	grantKeyboardActivate(t, tab, `button[value="reject"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("requested grants were rejected")`, "mixed request was not rejected")
	navigate(t, tab, managerPath)
	click(t, tab, `a[href$="/grants"]`)
	click(t, tab, `input[name="features_exercise"]`)
	click(t, tab, `button[value="preview"]`)
	eventually(t, tab, `document.body.textContent.includes("Nothing changes until the owner approves the entire request")`, "grant change was not reviewed")
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("owner has been asked")`, "approval request was not submitted")
	navigate(t, tab, childPath+"/settings/management")
	waitVisible(t, tab, `button[value="approve"]`)
	if !eval[bool](t, tab, `document.body.textContent.includes("Approval requested") && document.documentElement.scrollWidth <= innerWidth`) {
		t.Fatal("approval review is missing or overflows at 320px")
	}
	expectNoCriticalOrSeriousAxe(t, tab)
	run(t, tab, chromedp.Focus("h1"), chromedp.KeyEvent(kb.Tab))
	if !eval[bool](t, tab, `document.activeElement && document.activeElement !== document.body`) {
		t.Fatal("keyboard focus did not reach a control")
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_grant_approval BEFORE UPDATE ON managed_workspace_relationships BEGIN SELECT RAISE(ABORT, 'save failed'); END`); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[value="approve"]`)
	eventually(t, tab, `document.body.textContent.includes("The change could not be made") && !!document.querySelector('button[value="approve"]')`, "failed approval did not report the save failure and retain the request")
	if _, err := db.Exec(`DROP TRIGGER fail_grant_approval`); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[value="approve"]`)
	eventually(t, tab, `document.body.textContent.includes("requested grants were approved")`, "approval outcome was not shown")
	childManagerPath := childPath + "/settings/managed-workspaces"
	navigate(t, tab, childManagerPath)
	fill(t, tab, "#managed-email", fixtureOwnerEmail)
	click(t, tab, `input[name="limits_exercise"]`)
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, "#managed-invitation-link")
	link = eval[string](t, tab, `document.querySelector('#managed-invitation-link').value`)
	navigate(t, tab, link)
	waitVisible(t, tab, "#managed-name")
	fill(t, tab, "#managed-name", "Grandchild")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `!location.pathname.startsWith('/managed-invitations')`, "grandchild creation did not complete")
	navigate(t, tab, managerPath)
	eventually(t, tab, `document.body.textContent.includes("Other managed descendants") && document.body.textContent.includes("Grandchild")`, "authorized descendant missing")
	descendantPath := eval[string](t, tab, `[...document.querySelectorAll('a')].find(a => a.textContent.trim() === 'Grandchild').getAttribute('href')`)
	navigate(t, tab, descendantPath)
	if !eval[bool](t, tab, `document.body.textContent.includes("Workspace: Grandchild.") && document.body.textContent.includes("Managed by Managed child.")`) {
		t.Fatal("descendant grant page did not identify the target and its direct manager")
	}
	if eval[bool](t, tab, `!!document.querySelector('input[name="limits_exercise"]')`) {
		t.Fatal("indirect controls were editable")
	}
	navigate(t, tab, managerPath)
	click(t, tab, `a[href$="/grants"]`)
	click(t, tab, `input[name="limits_delegate"]`)
	click(t, tab, `input[name="connections_exercise"]`)
	click(t, tab, `button[value="preview"]`)
	eventually(t, tab, `document.body.textContent.includes("If approved, downstream delegated authority currently affected") && document.body.textContent.includes("Limits")`, "mixed preview omitted conditional downstream loss")
	click(t, tab, `button[value="edit"]`)
	click(t, tab, `input[name="connections_exercise"]`)
	click(t, tab, `button[value="preview"]`)
	eventually(t, tab, `document.body.textContent.includes("Downstream delegated authority affected immediately") && document.body.textContent.includes("Limits")`, "narrowing review omitted actual downstream loss")
	if !eval[bool](t, tab, `[...document.querySelectorAll('li')].some(li => li.textContent.includes('Limits') && li.textContent.includes('delegation allowed') && li.textContent.includes('delegation not allowed'))`) {
		t.Fatal("narrowing review did not identify removed delegation")
	}
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("grants were updated")`, "delegation revocation failed")
	if status := fixture.navigateStatus(t, tab, descendantPath); status != 403 {
		t.Fatalf("descendant authority survived revocation: HTTP %d", status)
	}
	navigate(t, tab, managerPath)
	click(t, tab, `a[href$="/grants"]`)
	click(t, tab, `input[name="connections_exercise"]`)
	click(t, tab, `button[value="preview"]`)
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("owner has been asked")`, "first request was not sent")
	ownerTab := fixture.newTab(t, 320, 800, "")
	signInAs(t, ownerTab, fixtureOwnerEmail, fixturePassword)
	navigate(t, ownerTab, childPath+"/settings/management")
	waitVisible(t, ownerTab, `button[value="approve"]`)
	navigate(t, tab, managerPath)
	click(t, tab, `a[href$="/grants"]`)
	click(t, tab, `input[name="connections_delegate"]`)
	click(t, tab, `button[value="preview"]`)
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("owner has been asked")`, "replacement request was not sent")
	click(t, ownerTab, `button[value="approve"]`)
	eventually(t, ownerTab, `document.body.textContent.includes("request or your authority changed")`, "superseded approval was not rejected")
	click(t, ownerTab, `button[value="reject"]`)
	eventually(t, ownerTab, `document.body.textContent.includes("requested grants were rejected")`, "rejection outcome was not shown")
	var admin identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at, email_verified_at) SELECT ?, password_hash, ?, ? FROM users WHERE id = ? RETURNING id`, "grant-admin@example.com", now, now, owner.UserID).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	rootActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, rootActor, admin, identity.Admin, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, admin).Scan(&member); err != nil {
		t.Fatal(err)
	}
	adminTab := fixture.newTab(t, 320, 800, "")
	signInAs(t, adminTab, "grant-admin@example.com", fixturePassword)
	if status := fixture.navigateStatus(t, adminTab, childPath+"/clients"); status != 403 && status != 404 {
		t.Fatalf("manager gained access to child client data: HTTP %d", status)
	}
	navigate(t, adminTab, managerPath)
	click(t, adminTab, `a[href$="/grants"]`)
	click(t, adminTab, `input[name="connections_exercise"]`)
	click(t, adminTab, `button[value="preview"]`)
	click(t, adminTab, `button[value="apply"]`)
	eventually(t, adminTab, `document.body.textContent.includes("owner has been asked")`, "administrator request was not sent")
	navigate(t, ownerTab, childPath+"/settings/management")
	waitVisible(t, ownerTab, `button[value="approve"]`)
	run(t, tab, chromedp.EmulateViewport(1280, 800))
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/members")
	roleForm := `form[data-webmcp-actions="member-role-update"][data-webmcp-id="` + member.String() + `"]`
	click(t, tab, `tr:has(`+roleForm+`) summary`)
	tableForm := `tr:has(` + roleForm + `) ` + roleForm
	click(t, tab, tableForm+` select[name="role"]`)
	run(t, tab, chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	click(t, tab, tableForm+` input[name="confirm_role"]`)
	click(t, tab, tableForm+` button[value="role"]`)
	if status := fixture.navigateStatus(t, adminTab, managerPath); status != 403 {
		t.Fatalf("former administrator retained management access: HTTP %d", status)
	}
	click(t, ownerTab, `button[value="approve"]`)
	eventually(t, ownerTab, `document.body.textContent.includes("request or your authority changed")`, "role loss did not invalidate the request")
}

func grantKeyboardActivate(t *testing.T, tab context.Context, selector, key string) {
	t.Helper()
	match := fmt.Sprintf(`document.activeElement.matches(%q)`, selector)
	for i := 0; i < 150 && !eval[bool](t, tab, match); i++ {
		run(t, tab, chromedp.KeyEvent(kb.Tab))
	}
	if !eval[bool](t, tab, match) {
		t.Fatalf("keyboard could not reach %s", selector)
	}
	run(t, tab, chromedp.KeyEvent(key))
}
