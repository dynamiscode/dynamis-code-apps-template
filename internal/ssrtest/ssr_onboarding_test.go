//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"github.com/mxschmitt/playwright-go"
)

func TestSSROnboardingScopedAccess(t *testing.T) {
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var own, other, foreignWorkspace, foreign int64
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Owned onboarding client', 1, ?, ?, (SELECT id FROM users WHERE email = ?)) RETURNING id`, workspace, now, now, fixtureMemberEmail).Scan(&own))
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Hidden onboarding client', 1, ?, ?, (SELECT id FROM users WHERE email = ?)) RETURNING id`, workspace, now, now, fixtureOwnerEmail).Scan(&other))
	must(t, db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Other workspace', ?) RETURNING id`, now).Scan(&foreignWorkspace))
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at, created_by_user_id) VALUES (?, 'Foreign onboarding client', 1, ?, ?, (SELECT id FROM users WHERE email = ?)) RETURNING id`, foreignWorkspace, now, now, fixtureMemberEmail).Scan(&foreign))
	_, err = db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:update","Conditions":["created_by_current_member"]}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
	must(t, err)

	dir := t.TempDir()
	if evidence := os.Getenv("DCS438_EVIDENCE_DIR"); evidence != "" {
		must(t, os.MkdirAll(evidence, 0755))
		dir = evidence
	}
	browser := newFixture(t, fixtureNone)
	page := browser.newTab(t, 320, 800, "")
	navigate(t, page, origin+"/login")
	fill(t, page, "#email", fixtureMemberEmail)
	fill(t, page, "#password", fixturePassword)
	click(t, page, `form:has(#email) button[type="submit"]`)
	eventually(t, page, `location.pathname !== '/login'`, "member sign-in failed")
	disableJS(t, page)
	path := func(workspace, client int64) string {
		return fmt.Sprintf("/workspaces/%d/clients/%s", workspace, id.EncodeKey(id.TypeClient, client))
	}
	navigate(t, page, origin+path(workspace, own))
	waitVisible(t, page, "#onboarding-heading")
	eventually(t, page, `document.documentElement.scrollWidth <= innerWidth`, "owned client overflows at 320px")
	_, err = page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, "scoped-mobile-owned.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	summary := page.Locator(`details:has(#onboarding-agreement-external) > summary`)
	must(t, summary.Focus())
	must(t, summary.Press("Enter"))
	fill(t, page, "#onboarding-agreement-external", "scoped agreement reference")
	click(t, page, `form:has(#onboarding-agreement-external) button`)
	waitVisible(t, page, "#onboarding-heading")
	if !eval[bool](t, page, `document.body.textContent.includes('scoped agreement reference')`) {
		t.Fatal("owned agreement was not visible after save")
	}
	navigate(t, page, origin+path(workspace, other))
	if eval[bool](t, page, `document.body.textContent.includes('Hidden onboarding client') || !!document.querySelector('#onboarding-heading')`) {
		t.Fatal("another member's client is visible")
	}
	_, err = page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, "scoped-mobile-denied.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	navigate(t, page, origin+path(foreignWorkspace, foreign))
	if eval[bool](t, page, `document.body.textContent.includes('Foreign onboarding client') || !!document.querySelector('#onboarding-heading')`) {
		t.Fatal("foreign workspace client is visible")
	}
	navigate(t, page, origin+path(workspace, own))
	waitVisible(t, page, "#onboarding-heading")
	must(t, page.SetViewportSize(1440, 900))
	_, err = page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, "scoped-wide-owned.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	click(t, page, `details:has(#onboarding-payment-external) > summary`)
	fill(t, page, "#onboarding-payment-external", "should not save after revocation")
	_, err = db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:read","Conditions":["created_by_current_member"]}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
	must(t, err)
	click(t, page, `form:has(#onboarding-payment-external) button`)
	waitVisible(t, page, `[role="alert"]`)
	_, err = page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, "scoped-wide-revoked.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	navigate(t, page, origin+path(workspace, own))
	waitVisible(t, page, "#onboarding-heading")
	if eval[bool](t, page, `document.body.textContent.includes('should not save after revocation') || !!document.querySelector('form input[name="operation"][value="onboarding"]')`) {
		t.Fatal("revoked mutation saved or controls remained available")
	}
}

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
