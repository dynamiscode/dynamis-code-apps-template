//go:build browser

package browsertest

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestManagedWorkspaceCreationJourney(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, tab, "/settings/general")
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	waitVisible(t, tab, "#managed-email")
	expectFocused(t, tab, "h1")
	press(t, tab, "\t")
	expectFocused(t, tab, "#managed-email")
	expectNoOverflow(t, tab, 320)
	expectAxeClean(t, tab)
	fill(t, tab, "#managed-email", fixtureMemberEmail)
	click(t, tab, `button[value="review"]`)
	waitVisible(t, tab, `button[value="edit"]`)
	expectFocused(t, tab, "h1")
	expectAxeClean(t, tab)
	click(t, tab, `button[value="edit"]`)
	waitVisible(t, tab, "#managed-email")
	click(t, tab, `button[value="review"]`)
	waitVisible(t, tab, `button[value="send"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, `input[aria-label="Invitation link"]`)
	expectFocused(t, tab, "div[autofocus]")
	expectAxeClean(t, tab)
	run(t, tab, chromedp.Focus(`div[role="region"][aria-label="Workspace creation invitations table"]`))
	expectFocused(t, tab, `div[role="region"][aria-label="Workspace creation invitations table"]`)
	call(t, tab, browser.SetPermission, browser.SetPermissionParams{Permission: &browser.PermissionDescriptor{Name: "clipboard-read"}, Setting: browser.PermissionSettingGranted, Origin: fixture.baseURL})
	click(t, tab, `button[data-copy-target="managed-invitation-link"]`)
	eventually(t, tab, `document.querySelector("[data-copy-status]").textContent.trim() !== ""`, "copy did not report completion")
	link := eval[string](t, tab, `document.querySelector('input[aria-label="Invitation link"]').value`)
	absoluteLink := link
	if strings.HasPrefix(absoluteLink, "/") {
		absoluteLink = fixture.baseURL + absoluteLink
	}
	if clipboard := eval[string](t, tab, `navigator.clipboard.readText()`, awaitPromise); clipboard != absoluteLink {
		t.Fatalf("clipboard did not contain the invitation link")
	}
	if !strings.Contains(link, "/managed-invitations/") {
		t.Fatal("copyable invitation link missing")
	}
	if !eval[bool](t, tab, `document.body.textContent.includes("could not be delivered") || document.body.textContent.includes("Sending the invitation reported an error")`) {
		t.Fatal("delivery failure was not explained")
	}
	if strings.HasPrefix(link, "/") {
		link = fixture.baseURL + link
	}
	run(t, tab, chromedp.Navigate(link))
	waitVisible(t, tab, `form[action="/logout"] button`)
	if eval[bool](t, tab, `document.body.textContent.includes("Invited by UI Baselines")`) {
		t.Fatal("wrong account saw invitation offer")
	}
	click(t, tab, `form[action="/logout"] button`)
	waitVisible(t, tab, "#email")
	fill(t, tab, "#email", fixtureMemberEmail)
	fill(t, tab, "#password", fixtureMemberPass)
	click(t, tab, `button[type="submit"]`)
	waitVisible(t, tab, "#managed-name")
	expectFocused(t, tab, "h1")
	expectNoOverflow(t, tab, 320)
	expectAxeClean(t, tab)
	fill(t, tab, "#managed-name", "Browser managed workspace")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Browser managed workspace")`, "new workspace was not entered")
}

func TestManagedWorkspaceUnknownDeliveryWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER browser_reject_managed_delivery BEFORE UPDATE OF delivery_failed_at ON managed_workspace_invitations WHEN NEW.email = 'unknown-delivery-browser@example.com' BEGIN SELECT RAISE(ABORT, 'delivery status unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DROP TRIGGER browser_reject_managed_delivery`)

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, tab, "/settings/general")
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	path := workspacePath + "/settings/managed-workspaces"
	navigate(t, tab, path)
	fill(t, tab, "#managed-email", "unknown-delivery-browser@example.com")
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, `input[aria-label="Invitation link"]`)
	navigate(t, tab, path)
	eventually(t, tab, `Array.from(document.querySelectorAll('tbody tr')).some(row => row.querySelector('th')?.textContent.trim() === 'unknown-delivery-browser@example.com' && Array.from(row.querySelectorAll('p')).some(p => p.getClientRects().length > 0 && p.textContent.includes('Delivery status is unknown. Check with the recipient before resending.')) && !!row.querySelector('button[value="resend"]:not([disabled])'))`, "unknown delivery warning or resend action missing without JavaScript")
}

func TestManagedWorkspaceInvitationRotationAndRevocation(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, tab, "/settings/general")
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	fill(t, tab, "#managed-email", "rotate@example.com")
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, `input[aria-label="Invitation link"]`)
	oldLink := eval[string](t, tab, `document.querySelector('input[aria-label="Invitation link"]').value`)
	click(t, tab, `tbody tr:first-child button[value="resend"]`)
	waitVisible(t, tab, `input[aria-label="Invitation link"]`)
	newLink := eval[string](t, tab, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if oldLink == newLink {
		t.Fatal("resend did not rotate the invitation link")
	}
	recipient := fixture.newTab(t, 320, 800, "")
	if strings.HasPrefix(oldLink, "/") {
		oldLink = fixture.baseURL + oldLink
	}
	run(t, recipient, chromedp.Navigate(oldLink))
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "old link remained usable")
	click(t, tab, `tbody tr:first-child input[name="confirm_revoke"]`)
	click(t, tab, `tbody tr:first-child button[value="revoke"]`)
	eventually(t, tab, `document.body.textContent.includes("Revoked")`, "revocation was not displayed")
	if strings.HasPrefix(newLink, "/") {
		newLink = fixture.baseURL + newLink
	}
	run(t, recipient, chromedp.Navigate(newLink))
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "revoked link remained usable")
}

func TestManagedWorkspaceResendDifferentManagerJourney(t *testing.T) {
	fixture := newFixture(t)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const firstEmail = "first-manager-resend@example.com"
	const secondEmail = "second-manager-resend@example.com"
	for _, email := range []string{firstEmail, secondEmail} {
		var userID string
		if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at, email_verified_at) SELECT ?, password_hash, created_at, email_verified_at FROM users WHERE email = ? RETURNING id`, email, fixtureOwnerEmail).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) SELECT workspace_id, ?, 'admin', created_at FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = ?) AND role = 'owner'`, userID, fixtureOwnerEmail); err != nil {
			t.Fatal(err)
		}
	}
	managerA := fixture.newTab(t, 1024, 800, "")
	signInAs(t, managerA, firstEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, managerA, "/settings/general")
	navigate(t, managerA, workspacePath+"/settings/managed-workspaces")
	fill(t, managerA, "#managed-email", fixtureMemberEmail)
	click(t, managerA, `input[name="limits_exercise"]`)
	click(t, managerA, `button[value="review"]`)
	click(t, managerA, `button[value="send"]`)
	waitVisible(t, managerA, `input[aria-label="Invitation link"]`)
	oldLink := eval[string](t, managerA, `document.querySelector('input[aria-label="Invitation link"]').value`)
	firstExpiry := eval[string](t, managerA, `document.querySelector("tbody tr:first-child td:nth-child(3)").textContent.trim()`)
	if strings.HasPrefix(oldLink, "/") {
		oldLink = fixture.baseURL + oldLink
	}
	recipient := fixture.newTab(t, 1024, 800, "")
	signInAs(t, recipient, fixtureMemberEmail, fixtureMemberPass)
	run(t, recipient, chromedp.Navigate(oldLink))
	waitVisible(t, recipient, "#managed-name")
	oldOffer := eval[string](t, recipient, `document.querySelector('form[action="/managed-invitations/continue"]').previousElementSibling.textContent.trim()`)
	if !strings.Contains(oldOffer, "Limits") || !strings.Contains(oldOffer, "management allowed") || firstExpiry == "" {
		t.Fatalf("missing original offer or expiry: %q %q", oldOffer, firstExpiry)
	}
	fill(t, managerA, "#managed-email", fixtureMemberEmail)
	click(t, managerA, `input[name="limits_exercise"]`)
	click(t, managerA, `button[value="review"]`)
	click(t, managerA, `button[value="send"]`)
	waitVisible(t, managerA, `input[aria-label="Invitation link"]`)
	secondExpiry := eval[string](t, managerA, `document.querySelector("tbody tr:first-child td:nth-child(3)").textContent.trim()`)
	if _, err := db.Exec(`UPDATE workspace_members SET role = 'member', management_role_revision = management_role_revision + 1 WHERE user_id = (SELECT id FROM users WHERE email = ?)`, firstEmail); err != nil {
		t.Fatal(err)
	}
	managerB := fixture.newTab(t, 1024, 800, "")
	signInAs(t, managerB, secondEmail, fixturePassword)
	navigate(t, managerB, workspacePath+"/settings/managed-workspaces")
	click(t, managerB, `tbody tr:nth-child(2) button[value="resend"]`)
	waitVisible(t, managerB, `input[aria-label="Invitation link"]`)
	firstLink := eval[string](t, managerB, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if got := eval[string](t, managerB, `document.querySelector("tbody tr:nth-child(2) td:nth-child(3)").textContent.trim()`); got != firstExpiry {
		t.Fatalf("first expiry changed: %q != %q", got, firstExpiry)
	}
	click(t, managerB, `tbody tr:first-child button[value="resend"]`)
	secondLink := eval[string](t, managerB, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if got := eval[string](t, managerB, `document.querySelector("tbody tr:first-child td:nth-child(3)").textContent.trim()`); got != secondExpiry {
		t.Fatalf("second expiry changed: %q != %q", got, secondExpiry)
	}
	navigate(t, recipient, "/managed-invitations/continue")
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "old handoff remained usable")
	run(t, recipient, chromedp.Navigate(oldLink))
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "old link remained usable")
	if strings.HasPrefix(firstLink, "/") {
		firstLink = fixture.baseURL + firstLink
	}
	run(t, recipient, chromedp.Navigate(firstLink))
	waitVisible(t, recipient, "#managed-name")
	if got := eval[string](t, recipient, `document.querySelector('form[action="/managed-invitations/continue"]').previousElementSibling.textContent.trim()`); got != oldOffer {
		t.Fatalf("resend changed offer: %q != %q", got, oldOffer)
	}
	fill(t, recipient, "#managed-name", "Resent browser workspace")
	click(t, recipient, `button[value="accept"]`)
	eventually(t, recipient, `document.body.textContent.includes("Resent browser workspace")`, "authorized resender's invitation was not accepted")
	if _, err := db.Exec(`UPDATE workspace_members SET role = 'member', management_role_revision = management_role_revision + 1 WHERE user_id = (SELECT id FROM users WHERE email = ?)`, secondEmail); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(secondLink, "/") {
		secondLink = fixture.baseURL + secondLink
	}
	run(t, recipient, chromedp.Navigate(secondLink))
	waitVisible(t, recipient, "#managed-name")
	fill(t, recipient, "#managed-name", "Unauthorized browser workspace")
	click(t, recipient, `button[value="accept"]`)
	eventually(t, recipient, `document.body.textContent.includes("The sender no longer has authority")`, "invitation was accepted after resender lost authority")
}

func TestManagedWorkspaceCapacityErrorPreservesInput(t *testing.T) {
	fixture := newFixture(t)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var workspaceID int64
	if err := db.QueryRow(`SELECT m.workspace_id FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.email = ? AND m.role = 'owner'`, fixtureOwnerEmail).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	var descendants, memberships int
	if err := db.QueryRow(`WITH RECURSIVE tree(id) AS (SELECT ? UNION SELECT r.workspace_id FROM managed_workspace_relationships r JOIN tree t ON r.managing_workspace_id = t.id) SELECT (SELECT COUNT(*) - 1 FROM tree), (SELECT COUNT(*) FROM workspace_members m JOIN tree t ON m.workspace_id = t.id)`, workspaceID).Scan(&descendants, &memberships); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit, membership_limit) VALUES (?, ?, ?)`, workspaceID, descendants, memberships); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, err := sql.Open("sqlite", fixture.appDBFile)
		if err == nil {
			_, _ = cleanup.Exec(`INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0) ON CONFLICT (id) DO NOTHING`)
			_, _ = cleanup.Exec(`DELETE FROM managed_workspace_limits WHERE workspace_id = ?`, workspaceID)
			cleanup.Close()
		}
	})
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, tab, "/settings/general")
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	fill(t, tab, "#managed-email", fixtureMemberEmail)
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, `input[aria-label="Invitation link"]`)
	link := eval[string](t, tab, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if strings.HasPrefix(link, "/") {
		link = fixture.baseURL + link
	}
	run(t, tab, chromedp.Navigate(link))
	click(t, tab, `form[action="/logout"] button`)
	waitVisible(t, tab, "#email")
	fill(t, tab, "#email", fixtureMemberEmail)
	fill(t, tab, "#password", fixtureMemberPass)
	click(t, tab, `button[type="submit"]`)
	waitVisible(t, tab, "#managed-name")
	fill(t, tab, "#managed-name", "Retry workspace")
	run(t, tab, chromedp.Click("#managed-locale"), chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	if got := eval[string](t, tab, `document.querySelector("#managed-locale").value`); got != "es" {
		t.Fatalf("keyboard did not select Spanish: %q", got)
	}
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Workspace capacity has been reached")`, "workspace capacity error was not shown")
	expectFocused(t, tab, "div[autofocus]")
	if got := eval[string](t, tab, `document.querySelector("#managed-name").value`); got != "Retry workspace" {
		t.Fatalf("name was lost: %q", got)
	}
	if got := eval[string](t, tab, `document.querySelector("#managed-locale").value`); got != "es" {
		t.Fatalf("language was lost: %q", got)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET descendant_workspace_limit = descendant_workspace_limit + 1 WHERE workspace_id = ?`, workspaceID); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Membership capacity has been reached")`, "membership capacity error was not shown")
	expectFocused(t, tab, "div[autofocus]")
	if got := eval[string](t, tab, `document.querySelector("#managed-name").value`); got != "Retry workspace" {
		t.Fatalf("name was lost after membership limit: %q", got)
	}
	if got := eval[string](t, tab, `document.querySelector("#managed-locale").value`); got != "es" {
		t.Fatalf("language was lost after membership limit: %q", got)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = membership_limit + 1 WHERE workspace_id = ?`, workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM managed_workspace_capacity_revision WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Capacity cannot be verified")`, "uncertain capacity was not distinguished")
	if got := eval[string](t, tab, `document.querySelector("#managed-name").value`); got != "Retry workspace" {
		t.Fatalf("name was lost after accounting uncertainty: %q", got)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0)`); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Retry workspace")`, "retry did not enter workspace")
}

func TestManagedWorkspaceCreatorAllowancePreservesInput(t *testing.T) {
	fixture := newFixture(t)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var userID int64
	if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureMemberEmail).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creator_attributions WHERE creator_user_id = ?`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, ?)`, userID, count); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, err := sql.Open("sqlite", fixture.appDBFile)
		if err == nil {
			_, _ = cleanup.Exec(`DELETE FROM workspace_creation_allowances WHERE user_id = ?`, userID)
			cleanup.Close()
		}
	})
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, tab, "/settings/general")
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	fill(t, tab, "#managed-email", fixtureMemberEmail)
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, `input[aria-label="Invitation link"]`)
	link := eval[string](t, tab, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if strings.HasPrefix(link, "/") {
		link = fixture.baseURL + link
	}
	run(t, tab, chromedp.Navigate(link))
	click(t, tab, `form[action="/logout"] button`)
	waitVisible(t, tab, "#email")
	fill(t, tab, "#email", fixtureMemberEmail)
	fill(t, tab, "#password", fixtureMemberPass)
	click(t, tab, `button[type="submit"]`)
	waitVisible(t, tab, "#managed-name")
	fill(t, tab, "#managed-name", "Allowance retry")
	run(t, tab, chromedp.Click("#managed-locale"), chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	click(t, tab, `button[value="accept"]`)
	expected := fmt.Sprintf("You have created %d of %d allowed workspaces", count, count)
	eventually(t, tab, `document.body.textContent.includes(`+jsString(expected)+`)`, "creator allowance and count were not shown")
	expectFocused(t, tab, "div[autofocus]")
	expectNoOverflow(t, tab, 320)
	if got := eval[string](t, tab, `document.querySelector("#managed-name").value`); got != "Allowance retry" {
		t.Fatalf("name was lost: %q", got)
	}
	if got := eval[string](t, tab, `document.querySelector("#managed-locale").value`); got != "es" {
		t.Fatalf("language was lost: %q", got)
	}
	direct := fixture.newTab(t, 320, 800, "")
	signInAs(t, direct, fixtureMemberEmail, fixtureMemberPass)
	navigate(t, direct, "/")
	click(t, direct, `details:has(form[action="/workspaces"]) summary`)
	fill(t, direct, "#workspace-name", "Direct retry")
	click(t, direct, `form[action="/workspaces"] button[type="submit"]`)
	eventually(t, direct, `document.body.textContent.includes(`+jsString(expected)+`)`, "direct creation did not show the same allowance")
	if got := eval[string](t, direct, `document.querySelector("#workspace-name").value`); got != "Direct retry" {
		t.Fatalf("direct creation name was lost: %q", got)
	}
	if _, err := db.Exec(`UPDATE workspace_creation_allowances SET workspace_limit = ? WHERE user_id = ?`, count+1, userID); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Allowance retry")`, "retry did not enter workspace")
}

func TestManagedWorkspaceExpiredLinkJourney(t *testing.T) {
	fixture := newFixture(t)
	manager := fixture.newTab(t, 320, 800, "")
	signInAs(t, manager, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, manager, "/settings/general")
	navigate(t, manager, workspacePath+"/settings/managed-workspaces")
	fill(t, manager, "#managed-email", "expired@example.com")
	click(t, manager, `button[value="review"]`)
	click(t, manager, `button[value="send"]`)
	waitVisible(t, manager, `input[aria-label="Invitation link"]`)
	link := eval[string](t, manager, `document.querySelector('input[aria-label="Invitation link"]').value`)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET expires_at = '2000-01-01T00:00:00.000000000Z' WHERE email = 'expired@example.com'`); err != nil {
		t.Fatal(err)
	}
	recipient := fixture.newTab(t, 320, 800, "")
	if strings.HasPrefix(link, "/") {
		link = fixture.baseURL + link
	}
	run(t, recipient, chromedp.Navigate(link))
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "expired link was not rejected")
	expectFocused(t, recipient, "div[autofocus]")
	if eval[bool](t, recipient, `document.body.textContent.includes("Invited by")`) {
		t.Fatal("expired link disclosed an offer")
	}
}
