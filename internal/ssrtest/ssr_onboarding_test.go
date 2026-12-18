//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"github.com/mxschmitt/playwright-go"
)

func TestSSROnboardingJourney(t *testing.T) {
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var client int64
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Onboarding fixture', 1, ?, ?) RETURNING id`, workspace, now, now).Scan(&client))
	_, err = db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read"},{"Permission":"onboarding:read"}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
	must(t, err)
	must(t, db.Close())
	dir := t.TempDir()
	browser := newFixture(t, fixtureNone)
	page := browser.newTab(t, 390, 844, "")
	navigate(t, page, origin+"/login")
	fill(t, page, "#email", fixtureOwnerEmail)
	fill(t, page, "#password", fixturePassword)
	click(t, page, `form:has(#email) button[type="submit"]`)
	eventually(t, page, `location.pathname !== '/login'`, "sign-in failed")
	path := fmt.Sprintf("/workspaces/%d/clients/%s", workspace, id.EncodeKey(id.TypeClient, client))
	disableJS(t, page)
	if _, err := page.Goto(origin+path, playwright.PageGotoOptions{Timeout: playwright.Float(60000)}); err != nil {
		t.Fatal(err)
	}
	waitVisible(t, page, "#onboarding-heading")
	if !eval[bool](t, page, `document.body.textContent.includes('Record both agreement and payment')`) {
		t.Fatal("missing blocked reason")
	}
	_, err = page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(dir + "/mobile-empty.png"), FullPage: playwright.Bool(true)})
	must(t, err)
	summary := page.Locator(`details:has(#onboarding-agreement-external) > summary`)
	must(t, summary.Focus())
	must(t, summary.Press("Enter"))
	fill(t, page, "#onboarding-agreement-external", "signed agreement reference")
	click(t, page, `form:has(#onboarding-agreement-external) button`)
	waitVisible(t, page, "#onboarding-heading")
	if !eval[bool](t, page, `document.body.textContent.includes('Record both agreement and payment')`) {
		t.Fatal("partial state missing blocked reason")
	}
	click(t, page, `details:has(#onboarding-payment-external) > summary`)
	fill(t, page, "#onboarding-transaction", "invalid-reference")
	click(t, page, `form:has(#onboarding-transaction) button`)
	waitVisible(t, page, `[role="alert"]`)
	if !eval[bool](t, page, `document.querySelector('input[name="evidenceReference"]')?.value === 'invalid-reference'`) {
		t.Fatal("error lost the evidence draft")
	}
	_, err = page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(dir + "/mobile-error.png"), FullPage: playwright.Bool(true)})
	must(t, err)
	navigate(t, page, origin+path)
	click(t, page, `details:has(#onboarding-payment-external) > summary`)
	fill(t, page, "#onboarding-payment-external", "receipt reference")
	click(t, page, `form:has(#onboarding-payment-external) button`)
	waitVisible(t, page, `input[name="confirm"]`)
	if !eval[bool](t, page, `document.body.textContent.includes('Ready to activate')`) {
		t.Fatal("ready state missing")
	}
	click(t, page, `input[name="confirm"]`)
	click(t, page, `form:has(input[name="confirm"]) button`)
	waitVisible(t, page, `form:has(input[name="step"][value="orientation"]) button`)
	click(t, page, `form:has(input[name="step"][value="welcome"]) button`)
	click(t, page, `form:has(input[name="step"][value="orientation"]) button`)
	if !eval[bool](t, page, `document.body.textContent.includes('Completed')`) {
		t.Fatal("completed state missing")
	}
	click(t, page, `form:has(input[name="step"][value="revoke_agreement"]) button`)
	if !eval[bool](t, page, `document.body.textContent.includes('Needs review')`) {
		t.Fatal("revocation state missing")
	}
	must(t, page.SetViewportSize(320, 800))
	eventually(t, page, `innerWidth === 320 && document.documentElement.scrollWidth <= innerWidth`, "review state overflows at 320px")
	_, err = page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(dir + "/mobile-review.png"), FullPage: playwright.Bool(true)})
	must(t, err)
	if eval[bool](t, page, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("mobile overflow")
	}
	wide := browser.newTab(t, 1440, 900, "")
	navigate(t, wide, origin+"/login")
	fill(t, wide, "#email", fixtureMemberEmail)
	fill(t, wide, "#password", fixturePassword)
	click(t, wide, `form:has(#email) button[type="submit"]`)
	eventually(t, wide, `location.pathname !== '/login'`, "member sign-in failed")
	navigate(t, wide, origin+path)
	waitVisible(t, wide, "#onboarding-heading")
	if eval[bool](t, wide, `!!document.querySelector('form input[name="operation"][value="onboarding"]')`) {
		t.Fatal("reader has onboarding mutation form")
	}
	_, err = wide.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(dir + "/wide-reader.png"), FullPage: playwright.Bool(true)})
	must(t, err)
}
