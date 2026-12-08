//go:build browser

package browsertest

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestManagedWorkspaceDeletionAndRecoveryJourney(t *testing.T) {
	fixture := newFixture(t)
	manager := fixture.newTab(t, 320, 800, "")
	signInAs(t, manager, fixtureOwnerEmail, fixturePassword)
	root := openBaselineWorkspaceSettings(t, manager)
	navigate(t, manager, root+"/settings/deletion")
	eventually(t, manager, `document.body.textContent.includes("Unmanaged root workspaces cannot be deleted")`, "root deletion was not blocked")
	if eval[bool](t, manager, `document.querySelector('button[value="delete"], button[value="schedule"]') !== null`) {
		t.Fatal("root deletion actions were available")
	}
	navigate(t, manager, root+"/settings/managed-workspaces")
	fill(t, manager, "#managed-email", fixtureMemberEmail)
	click(t, manager, `input[name="connections_exercise"]`)
	click(t, manager, `input[name="connections_delegate"]`)
	click(t, manager, `button[value="review"]`)
	click(t, manager, `button[value="send"]`)
	waitVisible(t, manager, `input[aria-label="Invitation link"]`)
	link := eval[string](t, manager, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if strings.HasPrefix(link, "/") {
		link = fixture.baseURL + link
	}
	owner := fixture.newTab(t, 320, 800, "")
	run(t, owner, chromedp.Navigate(link))
	click(t, owner, `a[href^="/login?return_to="]`)
	fill(t, owner, "#email", fixtureMemberEmail)
	fill(t, owner, "#password", fixtureMemberPass)
	click(t, owner, `button[type="submit"]`)
	waitVisible(t, owner, "#managed-name")
	fill(t, owner, "#managed-name", "Lifecycle browser workspace")
	click(t, owner, `button[value="accept"]`)
	eventually(t, owner, `document.body.textContent.includes("Lifecycle browser workspace")`, "workspace was not created")
	workspace := eval[string](t, owner, `location.pathname`)
	staleOwner := fixture.newTab(t, 320, 800, "")
	signInAs(t, staleOwner, fixtureMemberEmail, fixtureMemberPass)
	navigate(t, staleOwner, workspace+"/settings/deletion")
	eventually(t, staleOwner, `document.body.textContent.includes("No direct children will be moved.")`, "empty deletion preview was not shown")
	eventually(t, staleOwner, `(() => { const details = document.querySelector('[aria-label="Details of affected controls"]'); return details && details.textContent.includes("Management authority") && details.textContent.includes("UI Baselines") && details.textContent.includes("Unavailable while deleted"); })()`, "deletion preview omitted management consequences")
	navigate(t, owner, workspace+"/settings/managed-workspaces")
	fill(t, owner, "#managed-email", fixtureOwnerEmail)
	click(t, owner, `input[name="connections_exercise"]`)
	click(t, owner, `button[value="review"]`)
	click(t, owner, `button[value="send"]`)
	waitVisible(t, owner, `input[aria-label="Invitation link"]`)
	childLink := eval[string](t, owner, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if strings.HasPrefix(childLink, "/") {
		childLink = fixture.baseURL + childLink
	}
	run(t, manager, chromedp.Navigate(childLink))
	waitVisible(t, manager, "#managed-name")
	fill(t, manager, "#managed-name", "Promoted browser workspace")
	click(t, manager, `button[value="accept"]`)
	eventually(t, manager, `document.body.textContent.includes("Promoted browser workspace")`, "child workspace was not created")
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) SELECT c.id, p.id, 'smtp', 'sender@example.com', '', 'localhost', 25, '', 'private-ciphertext', 1, '', 0, '', ?, ? FROM workspaces c JOIN workspaces p ON p.name = ? WHERE c.name = ?`, now, now, "Lifecycle browser workspace", "Promoted browser workspace"); err != nil {
		t.Fatal(err)
	}
	navigate(t, owner, workspace+"/settings/managed-workspaces")
	fill(t, owner, "#managed-email", fixtureOwnerEmail)
	click(t, owner, `button[value="review"]`)
	click(t, owner, `button[value="send"]`)
	waitVisible(t, owner, `input[aria-label="Invitation link"]`)
	childLink = eval[string](t, owner, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if strings.HasPrefix(childLink, "/") {
		childLink = fixture.baseURL + childLink
	}
	run(t, manager, chromedp.Navigate(childLink))
	waitVisible(t, manager, "#managed-name")
	fill(t, manager, "#managed-name", "Recovery browser workspace")
	click(t, manager, `button[value="accept"]`)
	eventually(t, manager, `document.body.textContent.includes("Recovery browser workspace")`, "recovery workspace was not created")
	childWorkspace := eval[string](t, manager, `location.pathname`)
	navigate(t, manager, childWorkspace+"/settings/deletion")
	waitVisible(t, manager, "#deletion-preview")
	click(t, manager, `input[name="confirm"]`)
	click(t, manager, `button[value="delete"]`)
	waitVisible(t, manager, `section[aria-label="Recovery browser workspace"] button`)
	click(t, staleOwner, `input[name="confirm"]`)
	click(t, staleOwner, `button[value="delete"]`)
	eventually(t, staleOwner, `document.body.textContent.includes("The consequences changed") && document.body.textContent.includes("Promoted browser workspace")`, "stale preview did not require review of the current child")
	eventually(t, staleOwner, `(() => { const details = document.querySelector('[aria-label="Details of affected controls"]'); return details && details.textContent.includes("sender@example.com") && details.textContent.includes("Instance default connection") && details.textContent.includes("availability is not known"); })()`, "sender fallback was not explained")
	if eval[bool](t, staleOwner, `document.body.textContent.includes("private-ciphertext")`) {
		t.Fatal("connection credential was disclosed")
	}
	expectFocused(t, staleOwner, "div[autofocus]")
	navigate(t, owner, workspace+"/settings/deletion")
	waitVisible(t, owner, "#deletion-preview")
	eventually(t, owner, `document.querySelector("#deletion-preview").parentElement.textContent.includes("Promoted browser workspace")`, "deletion preview omitted the direct child")
	expectFocused(t, owner, "h1")
	expectNoOverflow(t, owner, 320)
	expectAxeClean(t, owner)
	date := time.Now().UTC().Add(48 * time.Hour)
	want := date.Format("2006-01-02") + "T12:00"
	run(t, owner, chromedp.Focus("#deletion-date"))
	tree := call(t, owner, accessibility.GetFullAXTree, accessibility.GetFullAXTreeParams{})
	var dateKeys string
	var yearEnd int
	var period bool
	for _, node := range tree.Nodes {
		if node.Role == nil || string(node.Role.Value) != `"spinbutton"` || node.Name == nil {
			continue
		}
		name := string(node.Name.Value)
		switch {
		case strings.Contains(name, "Day"):
			dateKeys += date.Format("02")
		case strings.Contains(name, "Month"):
			dateKeys += date.Format("01")
		case strings.Contains(name, "Year"):
			dateKeys += date.Format("2006")
			yearEnd = len(dateKeys)
		case strings.Contains(name, "AM/PM"):
			period = true
		}
	}
	if len(dateKeys) != 8 || yearEnd == 0 {
		t.Fatal("date input does not expose its day, month and year fields")
	}
	dateKeys += "1200"
	if period {
		dateKeys += "p"
	}
	for index, digit := range dateKeys {
		if index == yearEnd {
			run(t, owner, chromedp.KeyEvent(kb.Tab))
		}
		key := string(digit)
		code := "Digit" + key
		virtualKey := int64(digit)
		if digit == 'p' {
			code, virtualKey = "KeyP", 'P'
		}
		call(t, owner, input.DispatchKeyEvent, input.DispatchKeyEventParams{Type: input.DispatchKeyEventTypeKeyDown, Key: key, Code: code, Text: key, WindowsVirtualKeyCode: virtualKey})
		call(t, owner, input.DispatchKeyEvent, input.DispatchKeyEventParams{Type: input.DispatchKeyEventTypeKeyUp, Key: key, Code: code, WindowsVirtualKeyCode: virtualKey})
	}
	if got := eval[string](t, owner, `document.querySelector("#deletion-date").value`); got != want {
		t.Fatalf("deletion date = %q, want %q", got, want)
	}
	run(t, owner, chromedp.Focus(`input[name="confirm"]`), chromedp.KeyEvent(" "))
	run(t, owner, chromedp.Focus(`button[value="schedule"]`), chromedp.KeyEvent("\r"))
	waitVisible(t, owner, `button[value="cancel"]`)
	run(t, owner, chromedp.Focus(`button[value="cancel"]`), chromedp.KeyEvent("\r"))
	eventuallyWithin(t, owner, `document.querySelector('button[value="cancel"]') === null`, "scheduled deletion was not canceled", navigationWait)
	waitVisible(t, owner, `button[value="delete"]`)
	run(t, owner, chromedp.Focus(`input[name="confirm"]`), chromedp.KeyEvent(" "))
	run(t, owner, chromedp.Focus(`button[value="delete"]`), chromedp.KeyEvent("\r"))
	waitVisible(t, owner, `form[action^="/recoverable-workspaces/"] button`)
	navigate(t, manager, root+"/settings/managed-workspaces")
	eventually(t, manager, `document.body.textContent.includes("Promoted browser workspace")`, "direct child was not promoted")
	expectNoOverflow(t, owner, 320)
	expectAxeClean(t, owner)
	navigate(t, manager, "/recoverable-workspaces")
	eventually(t, manager, `document.querySelector('section[aria-label="Recovery browser workspace"]').textContent.includes("temporarily unavailable")`, "original manager unavailability was not explained")
	if eval[bool](t, manager, `document.querySelector('section[aria-label="Recovery browser workspace"] form') !== null`) {
		t.Fatal("restore was offered while the original manager was unavailable")
	}
	if eval[bool](t, manager, `document.querySelector('section[aria-label="Lifecycle browser workspace"]') !== null`) {
		t.Fatal("manager saw another owner's deleted workspace")
	}
	run(t, owner, chromedp.Focus(`form[action^="/recoverable-workspaces/"] button`), chromedp.KeyEvent("\r"))
	eventually(t, owner, `location.pathname === "/" && document.body.textContent.includes("Lifecycle browser workspace")`, "restored workspace was not listed")
	navigate(t, manager, "/recoverable-workspaces")
	waitVisible(t, manager, `section[aria-label="Recovery browser workspace"] form button`)
	click(t, manager, `section[aria-label="Recovery browser workspace"] form button`)
	eventually(t, manager, `location.pathname === "/" && document.body.textContent.includes("Recovery browser workspace")`, "child workspace was not restored")
}

func openBaselineWorkspaceSettings(t *testing.T, tab context.Context) string {
	t.Helper()
	if eval[bool](t, tab, `location.pathname === "/"`) {
		path := eval[string](t, tab, `Array.from(document.querySelectorAll('.cards a[href^="/workspaces/"]')).find(a => a.textContent.includes("UI Baselines"))?.getAttribute("href") || ""`)
		if path == "" {
			t.Fatal("baseline workspace was not listed")
		}
		click(t, tab, `a[href="`+path+`"]`)
	}
	return openWorkspaceSettings(t, tab, "/settings/general")
}
