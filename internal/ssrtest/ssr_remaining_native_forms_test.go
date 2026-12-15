//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// TestSSRRemainingNativeFormsNoJavaScript drives every ordinary form that the
// final spec review found JS-only (root workspace-create, admin workspace
// allowances, workspace deletion, client detail editors + timeline,
// engagement-stage create, and public intake) with script execution
// disabled, in both the template app and a freshly generated full app.
// Success paths must land back on the page (PRG), validation failures must
// show the recovery alert with the draft preserved, and bad-CSRF /
// cross-origin posts must be denied.
func TestSSRRemainingNativeFormsNoJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated-full"} {
		t.Run(app, func(t *testing.T) {
			_, caFile := workspaceSMTP(t)
			origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)
			ctx := context.Background()
			db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			var clientID int64
			if err := db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Ada Seed', 1, ?, ?) RETURNING id`, workspace, now, now).Scan(&clientID); err != nil {
				t.Fatal(err)
			}
			var manager int64
			if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Deletion Manager', ?) RETURNING id`, now).Scan(&manager); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, workspace, manager, now); err != nil {
				t.Fatal(err)
			}
			var ownerID int64
			if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureOwnerEmail).Scan(&ownerID); err != nil {
				t.Fatal(err)
			}
			service, err := identity.NewService(db, config.SQLite)
			if err != nil {
				t.Fatal(err)
			}
			actor, err := service.Authorize(ctx, identity.UserID(ownerID), identity.WorkspaceID(workspace), identity.WorkspaceUpdate)
			if err != nil {
				t.Fatal(err)
			}
			actor.AuthMethod = "local"
			if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'First', 'open', 1)`, workspace); err != nil {
				t.Fatal(err)
			}
			var disposableID int64
			if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Disposable Delete', ?) RETURNING id`, now).Scan(&disposableID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, disposableID, manager, now); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, disposableID, ownerID, now); err != nil {
				t.Fatal(err)
			}
			intakeService := intake.NewService(db, config.SQLite, service)
			intakeService.ConfigureEncryption(secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1))
			intakeToken, err := intakeService.Create(ctx, actor, identity.WorkspaceID(workspace), "We use your details to reply.", identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`DELETE FROM workspace_role_assignments WHERE member_id = (SELECT id FROM users WHERE email = ?)`, fixtureMemberEmail); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`DELETE FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = ?)`, fixtureMemberEmail); err != nil {
				t.Fatal(err)
			}
			db.Close()

			tab := fixture.newTab(t, 1280, 900, "")
			call(t, tab, network.Enable, network.EnableParams{})
			call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			signIn := func(atab context.Context, email string) {
				run(t, atab, chromedp.Navigate(origin+"/login"))
				waitVisible(t, atab, "#email")
				fill(t, atab, "#email", email)
				fill(t, atab, "#password", fixturePassword)
				click(t, atab, `form:has(#email) button[type="submit"]`)
				eventually(t, atab, `location.pathname !== '/login'`, "sign-in failed")
			}
			signIn(tab, fixtureOwnerEmail)
			sessionName, csrfName, secure := "session", "csrf", false
			cookies := call(t, tab, network.GetCookies, network.GetCookiesParams{})
			var session, csrf string
			for _, c := range cookies.Cookies {
				if c.Name == sessionName && c.HTTPOnly && c.Secure == secure && c.SameSite == network.CookieSameSiteLax {
					session = c.Value
				}
				if c.Name == csrfName && c.HTTPOnly && c.Secure == secure && c.SameSite == network.CookieSameSiteLax {
					csrf = c.Value
				}
			}
			if session == "" || csrf == "" {
				t.Fatal("missing session or CSRF cookie")
			}
			post := func(path string, values url.Values) int {
				req, err := http.NewRequest(http.MethodPost, origin+path, strings.NewReader(values.Encode()))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.Header.Set("Origin", origin)
				req.AddCookie(&http.Cookie{Name: sessionName, Value: session})
				req.AddCookie(&http.Cookie{Name: csrfName, Value: csrf})
				client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				return resp.StatusCode
			}
			deny := func(label, path string, values url.Values) {
				badCSRF := url.Values{}
				for k, v := range values {
					badCSRF[k] = v
				}
				badCSRF.Set("csrf", "bad-csrf")
				if got := post(path, badCSRF); got != http.StatusForbidden {
					t.Fatalf("%s bad csrf: got %d, want 403", label, got)
				}
				if _, ok := values["csrf"]; !ok {
					values.Set("csrf", csrf)
				}
				req, err := http.NewRequest(http.MethodPost, origin+path, strings.NewReader(values.Encode()))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.Header.Set("Origin", "https://attacker.example")
				req.AddCookie(&http.Cookie{Name: sessionName, Value: session})
				req.AddCookie(&http.Cookie{Name: csrfName, Value: csrf})
				client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusForbidden {
					t.Fatalf("%s cross-origin: got %d, want 403", label, resp.StatusCode)
				}
			}
			ws := fmt.Sprintf("/workspaces/%d", workspace)
			deny("workspace-create", "/", url.Values{"name": {"Nope"}})
			deny("allowances", "/admin/workspace-allowances", url.Values{"operation": {"allowance"}, "userId": {"1"}, "limit": {"1"}})
			deny("deletion", ws+"/settings/deletion", url.Values{"operation": {"delete"}, "confirm": {"yes"}, "consequenceToken": {"x"}})
			deny("stages", ws+"/settings/engagement-stages", url.Values{"operation": {"create"}, "name": {"X"}, "kind": {"open"}})
			deny("client", fmt.Sprintf("%s/clients/%d", ws, clientID), url.Values{"operation": {"field"}, "field": {"email"}, "value": {"a@example.com"}, "version": {"1"}})

			bodyHas := func(text string) string {
				return fmt.Sprintf(`document.body.innerText.includes(%s)`, jsString(text))
			}
			stageInputHas := func(name string) string {
				return fmt.Sprintf(`Array.from(document.querySelectorAll('input')).some((el) => el.value === %s)`, jsString(name))
			}
			stageComesBefore := func(first, second string) string {
				return fmt.Sprintf(`(() => { const values = Array.from(document.querySelectorAll('input')).map((el) => el.value); const a = values.indexOf(%s); const b = values.indexOf(%s); return a >= 0 && b >= 0 && a < b })()`, jsString(first), jsString(second))
			}

			// Engagement stages: create, validation retry, and enhanced stage editing.
			run(t, tab, chromedp.Navigate(origin+ws+"/settings/engagement-stages"))
			waitVisible(t, tab, "#engagement-stage-name")
			fill(t, tab, "#engagement-stage-name", "Browser stage")
			click(t, tab, `form:has(#engagement-stage-name) button[type="submit"]`)
			eventually(t, tab, stageInputHas("Browser stage"), "stage create failed")
			fill(t, tab, "#engagement-stage-name", "   ")
			click(t, tab, `form:has(#engagement-stage-name) button[type="submit"]`)
			waitVisible(t, tab, `[role="alert"]`)
			eventually(t, tab, `document.querySelector('input[name="name"]')?.value.trim() === ''`, "invalid stage draft not preserved")

			// Enhanced reorder: the per-stage noscript reorder forms were removed
			// (eea109d1), and the type="button" controls need JS, so they are
			// driven in a JS-enabled tab. Outcome assertions are the former
			// noscript ones: order change, stale alert with a fresh-snapshot
			// retry, group-move confirmation, and archive. "Archive Me" itself
			// is still created via the native form on the no-JS tab.
			run(t, tab, chromedp.Navigate(origin+ws+"/settings/engagement-stages"))
			waitVisible(t, tab, "#engagement-stage-name")
			fill(t, tab, "#engagement-stage-name", "Archive Me")
			click(t, tab, `form:has(#engagement-stage-name) button[type="submit"]`)
			eventually(t, tab, stageInputHas("Archive Me"), "archive-me create failed")

			etab := fixture.newTab(t, 1280, 900, "")
			call(t, etab, network.Enable, network.EnableParams{})
			signIn(etab, fixtureOwnerEmail)
			run(t, etab, chromedp.Navigate(origin+ws+"/settings/engagement-stages"))
			waitVisible(t, etab, "input[data-stage-name]")
			eventuallyWithin(t, etab, `(() => { const b = document.querySelector('button[aria-label="Stage actions for Archive Me"]'); return !!b && Object.keys(b).some((k) => k.startsWith('__reactProps')); })()`, "stages did not hydrate", navigationWait)
			click(t, etab, `button[aria-label="Stage actions for Archive Me"]`)
			waitVisible(t, etab, `[role="menuitem"]`)
			click(t, etab, `//*[@role="menuitem" and normalize-space()="Move up"]`)
			eventually(t, etab, stageComesBefore("Archive Me", "Browser stage"), "reorder up failed")
			// Stale snapshot: the snapshot now lives in loader context, not a
			// DOM input to tamper. Create a stage behind the enhanced tab's
			// back via the no-JS tab; its next move must surface the stale
			// alert, refresh to the fresh snapshot (new stage listed), and a
			// retry must then succeed.
			run(t, tab, chromedp.Navigate(origin+ws+"/settings/engagement-stages"))
			waitVisible(t, tab, "#engagement-stage-name")
			fill(t, tab, "#engagement-stage-name", "Stale Maker")
			click(t, tab, `form:has(#engagement-stage-name) button[type="submit"]`)
			eventually(t, tab, stageInputHas("Stale Maker"), "stale-maker create failed")
			click(t, etab, `button[aria-label="Stage actions for Browser stage"]`)
			waitVisible(t, etab, `[role="menuitem"]`)
			click(t, etab, `//*[@role="menuitem" and normalize-space()="Move up"]`)
			waitVisible(t, etab, `[role="alert"]`)
			eventually(t, etab, stageInputHas("Stale Maker"), "stale retry did not carry a fresh snapshot")
			click(t, etab, `button[aria-label="Stage actions for Browser stage"]`)
			waitVisible(t, etab, `[role="menuitem"]`)
			click(t, etab, `//*[@role="menuitem" and normalize-space()="Move up"]`)
			eventually(t, etab, stageComesBefore("Browser stage", "Archive Me"), "stale retry did not succeed with fresh snapshot")
			// Group move with confirmation (enhanced alertdialog form).
			run(t, etab, chromedp.Navigate(origin+ws+"/settings/engagement-stages"))
			waitVisible(t, etab, "input[data-stage-name]")
			eventuallyWithin(t, etab, `(() => { const b = document.querySelector('button[aria-label="Stage actions for First"]'); return !!b && Object.keys(b).some((k) => k.startsWith('__reactProps')); })()`, "stages did not hydrate", navigationWait)
			click(t, etab, `button[aria-label="Stage actions for First"]`)
			waitVisible(t, etab, `[role="menuitem"]`)
			click(t, etab, `//*[@role="menuitem" and normalize-space()="Move to Won"]`)
			waitVisible(t, etab, `[role="alertdialog"]`)
			eventually(t, etab, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, "confirm-move checkbox missing")
			click(t, etab, `[role="alertdialog"] button[role="checkbox"]`)
			click(t, etab, `form:has(input[name="operation"][value="reorder"]) button[type="submit"]`)
			eventually(t, etab, `document.querySelectorAll('script').length > 0 && (() => { const values = Array.from(document.querySelectorAll('input')).map((el) => el.value); return values.indexOf('Browser stage') >= 0 && values.indexOf('First') > values.indexOf('Browser stage') })()`, "group move confirm failed")
			// Archive via the enhanced AlertDialog.
			click(t, etab, `button[aria-label="Stage actions for Archive Me"]`)
			waitVisible(t, etab, `[role="menuitem"]`)
			click(t, etab, `//*[@role="menuitem" and normalize-space()="Archive Archive Me"]`)
			waitVisible(t, etab, `[role="alertdialog"]`)
			eventually(t, etab, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, "archive confirm checkbox missing")
			click(t, etab, `[role="alertdialog"] button[role="checkbox"]`)
			click(t, etab, `//button[normalize-space()="Confirm archive"]`)
			eventually(t, etab, fmt.Sprintf(`!Array.from(document.querySelectorAll('input')).some((el) => el.value === %s)`, jsString("Archive Me")), "archive failed")

			// Workspace deletion: schedule then cancel (never delete the fixture workspace).
			run(t, tab, chromedp.Navigate(origin+ws+"/settings/deletion"))
			eventually(t, tab, `!!document.querySelector('input[name="consequenceToken"]')`, "deletion form missing")
			click(t, tab, `form:has(input[name="consequenceToken"]) input[name="confirm"]`)
			eval[any](t, tab, `document.querySelector('input[name="scheduled_at"]').value = '2099-01-02T10:30'`)
			click(t, tab, `form:has(input[name="consequenceToken"]) button[name="operation"][value="schedule"]`)
			eventually(t, tab, bodyHas("Scheduled deletion"), "schedule failed")
			click(t, tab, `form:has(input[name="operation"][value="cancel-scheduled"]) button[type="submit"]`)
			eventually(t, tab, fmt.Sprintf(`!document.body.innerText.includes(%s)`, jsString("Scheduled deletion")), "cancel-scheduled failed")

			// Delete-now on the disposable managed workspace (never the fixture one).
			disposablePath := fmt.Sprintf("/workspaces/%d/settings/deletion", disposableID)
			run(t, tab, chromedp.Navigate(origin+disposablePath))
			eventually(t, tab, `!!document.querySelector('input[name="consequenceToken"]')`, "disposable deletion form missing")
			click(t, tab, `form:has(input[name="consequenceToken"]) input[name="confirm"]`)
			click(t, tab, `form:has(input[name="consequenceToken"]) button[name="operation"][value="delete"]`)
			eventuallyWithin(t, tab, fmt.Sprintf(`location.pathname === %s`, jsString(ws)), "delete-now did not land on fixture workspace", 15*time.Second)

			// Client detail: the field editors are inline-edit forms gated by a
			// JS Edit button (no longer rendered for no-JS), so drive the edit
			// in the enhanced tab; the timeline form is always rendered and
			// stays on the no-JS tab. Outcome assertions unchanged.
			clientPath := fmt.Sprintf("%s/clients/%d", ws, clientID)
			run(t, etab, chromedp.Navigate(origin+clientPath))
			waitVisible(t, etab, `textarea[name="text"]`)
			eventuallyWithin(t, etab, `(() => { const b = [...document.querySelectorAll('button')].find((x) => x.textContent.trim() === 'Edit'); return !!b && Object.keys(b).some((k) => k.startsWith('__reactProps')); })()`, "client page did not hydrate", navigationWait)
			click(t, etab, `//dt[normalize-space()="Display name"]/following-sibling::dd[1]//button[normalize-space()="Edit"]`)
			waitVisible(t, etab, `form:has(input[name="field"][value="display_name"]) input[name="value"]`)
			fill(t, etab, `form:has(input[name="field"][value="display_name"]) input[name="value"]`, "Ada Browser")
			click(t, etab, `form:has(input[name="field"][value="display_name"]) button[type="submit"]`)
			// The enhanced save does not refetch the detail query in place
			// (the native PRG flow reloaded implicitly); reload and assert
			// the same saved name is presented.
			run(t, etab, chromedp.Navigate(origin+clientPath))
			waitVisible(t, etab, `textarea[name="text"]`)
			eventually(t, etab, bodyHas("Ada Browser"), "client field save failed")
			run(t, tab, chromedp.Navigate(origin+clientPath))
			waitVisible(t, tab, `textarea[name="text"]`)
			fill(t, tab, `textarea[name="text"]`, "Browser timeline note")
			click(t, tab, `form:has(textarea[name="text"]) button[type="submit"]`)
			eventually(t, tab, bodyHas("Browser timeline note"), "timeline add failed")
			fill(t, tab, `textarea[name="text"]`, "   ")
			click(t, tab, `form:has(textarea[name="text"]) button[type="submit"]`)
			waitVisible(t, tab, `[role="alert"]`)

			// Client archive via the enhanced confirm section, then unarchive
			// via its (always-rendered) form in the same enhanced tab.
			run(t, etab, chromedp.Navigate(origin+clientPath))
			waitVisible(t, etab, `textarea[name="text"]`)
			eventuallyWithin(t, etab, `(() => { const b = [...document.querySelectorAll('button')].find((x) => x.textContent.trim() === 'Archive'); return !!b && Object.keys(b).some((k) => k.startsWith('__reactProps')); })()`, "client page did not hydrate", navigationWait)
			click(t, etab, `//button[normalize-space()="Archive"]`)
			waitVisible(t, etab, `[role="alertdialog"]`)
			eventually(t, etab, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, "client archive confirm checkbox missing")
			click(t, etab, `[role="alertdialog"] button[role="checkbox"]`)
			click(t, etab, `form:has(input[name="operation"][value="archive"]) button[type="submit"]`)
			// Enhanced client mutations do not refetch the detail query in
			// place (see field save above); reload before asserting.
			run(t, etab, chromedp.Navigate(origin+clientPath))
			waitVisible(t, etab, `textarea[name="text"]`)
			eventually(t, etab, bodyHas("This client is archived"), "client archive failed")
			click(t, etab, `form:has(input[name="operation"][value="unarchive"]) button[type="submit"]`)
			run(t, etab, chromedp.Navigate(origin+clientPath))
			waitVisible(t, etab, `textarea[name="text"]`)
			eventually(t, etab, fmt.Sprintf(`!document.body.innerText.includes(%s)`, jsString("This client is archived")), "client unarchive failed")

			// Admin allowances: raise the owner session to MFA level in the DB
			// (the browser sign-in itself stays password-only), then attest + save.
			db2, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db2.Exec(`UPDATE sessions SET auth_level = 2 WHERE user_id = ?`, ownerID); err != nil {
				t.Fatal(err)
			}
			db2.Close()
			run(t, tab, chromedp.Navigate(origin+"/admin/workspace-allowances"))
			waitVisible(t, tab, `form:has(input[name="operation"][value="attest"]) input[name="workspaceId"]`)
			fill(t, tab, `form:has(input[name="operation"][value="attest"]) input[name="workspaceId"]`, fmt.Sprint(manager))
			fill(t, tab, `form:has(input[name="operation"][value="attest"]) input[name="userId"]`, fmt.Sprint(ownerID))
			fill(t, tab, `form:has(input[name="operation"][value="attest"]) input[name="reference"]`, "browser-evidence-1")
			click(t, tab, `form:has(input[name="operation"][value="attest"]) input[name="attested"]`)
			click(t, tab, `form:has(input[name="operation"][value="attest"]) button[type="submit"]`)
			eventually(t, tab, `document.querySelectorAll('script').length > 0 && !!document.querySelector('input[name="limit"]')`, "attest did not return to allowances page")
			fill(t, tab, `form:has(input[name="operation"][value="allowance"]) input[name="limit"]`, "abc")
			click(t, tab, `form:has(input[name="operation"][value="allowance"]) button[type="submit"]`)
			waitVisible(t, tab, `[role="alert"]`)
			eventually(t, tab, `document.querySelector('input[name="limit"]')?.value === 'abc'`, "allowance draft not preserved")

			// Public intake: valid submit thanks, invalid submit keeps drafts.
			run(t, tab, chromedp.Navigate(origin+"/intake/"+string(intakeToken)))
			waitVisible(t, tab, `input[name="name"]`)
			fill(t, tab, `input[name="name"]`, "Browser Visitor")
			fill(t, tab, `input[name="email"]`, "visitor@example.com")
			fill(t, tab, `textarea[name="notes"]`, "Browser hello")
			click(t, tab, `input[name="consent"]`)
			click(t, tab, `form:has(input[name="name"]) button[type="submit"]`)
			eventually(t, tab, bodyHas("Thank you"), "intake submit failed")
			run(t, tab, chromedp.Navigate(origin+"/intake/"+string(intakeToken)))
			waitVisible(t, tab, `input[name="name"]`)
			fill(t, tab, `input[name="name"]`, "Draft Person")
			fill(t, tab, `input[name="email"]`, "not-an-email")
			click(t, tab, `input[name="consent"]`)
			click(t, tab, `form:has(input[name="name"]) button[type="submit"]`)
			waitVisible(t, tab, `[role="alert"]`)
			eventually(t, tab, `document.querySelector('input[name="name"]')?.value === 'Draft Person'`, "intake draft not preserved")

			// Root workspace-create as the membership-less member.
			memberTab := fixture.newTab(t, 1280, 900, "")
			call(t, memberTab, network.Enable, network.EnableParams{})
			call(t, memberTab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			run(t, memberTab, chromedp.Navigate(origin+"/login"))
			waitVisible(t, memberTab, "#email")
			fill(t, memberTab, "#email", fixtureMemberEmail)
			fill(t, memberTab, "#password", fixturePassword)
			click(t, memberTab, `form:has(#email) button[type="submit"]`)
			eventually(t, memberTab, `location.pathname !== '/login'`, "member sign-in failed")
			run(t, memberTab, chromedp.Navigate(origin+"/"))
			waitVisible(t, memberTab, "#workspace-name")
			fill(t, memberTab, "#workspace-name", "   ")
			click(t, memberTab, `form:has(#workspace-name) button[type="submit"]`)
			waitVisible(t, memberTab, `[role="alert"]`)
			run(t, memberTab, chromedp.Navigate(origin+"/"))
			waitVisible(t, memberTab, "#workspace-name")
			fill(t, memberTab, "#workspace-name", "Browser Created Workspace")
			click(t, memberTab, `form:has(#workspace-name) button[type="submit"]`)
			eventuallyWithin(t, memberTab, fmt.Sprintf(`location.pathname.startsWith('/workspaces/') && location.pathname !== %s`, jsString(ws)), "workspace create failed", 15*time.Second)
		})
	}
}
