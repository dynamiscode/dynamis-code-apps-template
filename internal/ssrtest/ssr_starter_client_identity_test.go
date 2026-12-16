//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRClientCustomFieldSelectAtNarrowWidth(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated-full"} {
		t.Run(app, func(t *testing.T) {
			_, caFile := workspaceSMTP(t)
			origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)
			db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			var owner, client int64
			if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureOwnerEmail).Scan(&owner); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO client_fields (workspace_id, created_by_user_id, label, field_type, slot, created_at, updated_at) VALUES (?, ?, 'Approved', 'yes_no', 1, ?, ?)`, workspace, owner, now, now); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, custom_values, version, created_at, updated_at) VALUES (?, ?, 'Select fixture', '{"f01":"true"}', 1, ?, ?) RETURNING id`, workspace, owner, now, now).Scan(&client); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}

			tab := fixture.newTab(t, 390, 844, "")
			navigate(t, tab, origin+"/login")
			waitVisible(t, tab, "#email")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			click(t, tab, `form:has(#email) button[type="submit"]`)
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
			navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/clients", origin, workspace))
			click(t, tab, `a:visible:has-text("Select fixture")`)
			eventuallyWithin(t, tab, `(() => { const b = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]//button', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!b && Object.keys(b).some((k) => k.startsWith('__reactProps')); })()`, "client field did not hydrate", navigationWait)
			click(t, tab, `//dt[normalize-space()="Approved"]/following-sibling::dd[1]//button[normalize-space()="Edit"]`)
			click(t, tab, `form:has(input[name="fieldId"]) [role="combobox"]`)
			eventually(t, tab, `Array.from(document.querySelectorAll('[role="option"]')).some(o => o.textContent.trim() === 'No')`, "No option did not appear")
			click(t, tab, `//*[@role="option" and normalize-space(.)="No"]`)
			eventually(t, tab, `document.querySelector('form:has(input[name="fieldId"]) [role="combobox"]')?.textContent.trim() === 'No'`, "selected value did not update")
			eventually(t, tab, `new FormData(document.querySelector('form:has(input[name="fieldId"])')).get('value') === 'false'`, "selected value was not reflected in the form")
			click(t, tab, `form:has(input[name="fieldId"]) button[type="submit"]`)
			eventually(t, tab, `(() => { const dd = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!dd && /^No(?:\s|Edit|$)/.test(dd.textContent.trim()) && !dd.querySelector('form'); })()`, "field value did not save")
			reload(t, tab)
			eventually(t, tab, `(() => { const dd = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!dd && /^No(?:\s|Edit|$)/.test(dd.textContent.trim()); })()`, "saved field value did not persist")
		})
	}
}

func TestSSRGeneratedClientIdentityWithHiddenName(t *testing.T) {
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "generated-full", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Recognizable client', 1, ?, ?)`, workspace, now, now); err != nil {
		t.Fatal(err)
	}
	db.Close()

	tab := newFixture(t, fixtureNone).newTab(t, 320, 800, "")
	navigate(t, tab, origin+"/login")
	waitVisible(t, tab, "#email")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form:has(#email) button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
	path := fmt.Sprintf("/workspaces/%d/clients", workspace)
	disableJS(t, tab)
	if _, err := tab.Goto(origin+path, playwright.PageGotoOptions{Timeout: playwright.Float(60000)}); err != nil {
		t.Fatalf("navigate to generated clients: %v", err)
	}
	click(t, tab, `details:has(form input[name="action"][value="columns"]) > summary`)
	click(t, tab, `form:has(input[name="action"][value="columns"]) input[name="visible"][value="displayName"]`)
	click(t, tab, `form:has(input[name="action"][value="columns"]) button[type="submit"]:not([name])`)
	eventually(t, tab, `document.querySelector('tbody a')?.textContent.trim() === 'Recognizable client' && document.querySelector('tbody a')?.getAttribute('href').includes('/clients/')`, "native rendering lost the client link")
	click(t, tab, `details:has(form input[name="action"][value="columns"]) > summary`)
	if eval[bool](t, tab, `document.querySelector('form:has(input[name="action"][value="columns"]) input[name="visible"][value="displayName"]').checked`) {
		t.Fatal("display name preference was not saved")
	}
	click(t, tab, `details:has(form input[name="action"][value="columns"]) > summary`)
	if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("client page overflows at 320px")
	}
}
