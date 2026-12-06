//go:build browser

package browsertest

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestManagedWorkspaceCreationJourney(t *testing.T) {
	tab := newTab(t, 320, 800, "")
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
	click(t, tab, `button[data-copy-target="managed-invitation-link"]`)
	eventually(t, tab, `document.querySelector("[data-copy-status]").textContent.trim() !== "" || document.querySelector("#managed-invitation-link").value.startsWith(location.origin)`, "copy did not provide a usable link")
	link := eval[string](t, tab, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if !strings.Contains(link, "/managed-invitations/") {
		t.Fatal("copyable invitation link missing")
	}
	if !eval[bool](t, tab, `document.body.textContent.includes("could not be delivered")`) {
		t.Fatal("delivery failure was not explained")
	}
	if strings.HasPrefix(link, "/") {
		link = baseURL + link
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

func TestManagedWorkspaceInvitationRotationAndRevocation(t *testing.T) {
	tab := newTab(t, 320, 800, "")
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
	recipient := newTab(t, 320, 800, "")
	if strings.HasPrefix(oldLink, "/") {
		oldLink = baseURL + oldLink
	}
	run(t, recipient, chromedp.Navigate(oldLink))
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "old link remained usable")
	click(t, tab, `tbody tr:first-child input[name="confirm_revoke"]`)
	click(t, tab, `tbody tr:first-child button[value="revoke"]`)
	eventually(t, tab, `document.body.textContent.includes("Revoked")`, "revocation was not displayed")
	if strings.HasPrefix(newLink, "/") {
		newLink = baseURL + newLink
	}
	run(t, recipient, chromedp.Navigate(newLink))
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "revoked link remained usable")
}

func TestManagedWorkspaceCapacityErrorPreservesInput(t *testing.T) {
	db, err := sql.Open("sqlite", appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var workspaceID int64
	if err := db.QueryRow(`SELECT m.workspace_id FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.email = ? AND m.role = 'owner'`, fixtureOwnerEmail).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	var descendants int
	if err := db.QueryRow(`WITH RECURSIVE tree(id) AS (SELECT ? UNION SELECT r.workspace_id FROM managed_workspace_relationships r JOIN tree t ON r.managing_workspace_id = t.id) SELECT COUNT(*) - 1 FROM tree`, workspaceID).Scan(&descendants); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit) VALUES (?, ?)`, workspaceID, descendants); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, err := sql.Open("sqlite", appDBFile)
		if err == nil {
			_, _ = cleanup.Exec(`DELETE FROM managed_workspace_limits WHERE workspace_id = ?`, workspaceID)
			cleanup.Close()
		}
	})
	tab := newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, tab, "/settings/general")
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	fill(t, tab, "#managed-email", fixtureMemberEmail)
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, `input[aria-label="Invitation link"]`)
	link := eval[string](t, tab, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if strings.HasPrefix(link, "/") {
		link = baseURL + link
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
	eventually(t, tab, `document.body.textContent.includes("capacity has been reached")`, "capacity error was not shown")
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
	eventually(t, tab, `document.body.textContent.includes("Retry workspace")`, "retry did not enter workspace")
}

func TestManagedWorkspaceExpiredLinkJourney(t *testing.T) {
	manager := newTab(t, 320, 800, "")
	signInAs(t, manager, fixtureOwnerEmail, fixturePassword)
	workspacePath := openWorkspaceSettings(t, manager, "/settings/general")
	navigate(t, manager, workspacePath+"/settings/managed-workspaces")
	fill(t, manager, "#managed-email", "expired@example.com")
	click(t, manager, `button[value="review"]`)
	click(t, manager, `button[value="send"]`)
	waitVisible(t, manager, `input[aria-label="Invitation link"]`)
	link := eval[string](t, manager, `document.querySelector('input[aria-label="Invitation link"]').value`)
	db, err := sql.Open("sqlite", appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET expires_at = '2000-01-01T00:00:00.000000000Z' WHERE email = 'expired@example.com'`); err != nil {
		t.Fatal(err)
	}
	recipient := newTab(t, 320, 800, "")
	if strings.HasPrefix(link, "/") {
		link = baseURL + link
	}
	run(t, recipient, chromedp.Navigate(link))
	eventually(t, recipient, `document.body.textContent.includes("This invitation is unavailable")`, "expired link was not rejected")
	if eval[bool](t, recipient, `document.body.textContent.includes("Invited by")`) {
		t.Fatal("expired link disclosed an offer")
	}
}
