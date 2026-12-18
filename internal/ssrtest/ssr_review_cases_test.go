//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRReviewCasesConditionalClientScope(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	grants := `[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"review_cases:read","Conditions":["assigned_to_current_member"]}]`
	_, err = db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, grants, workspace)
	must(t, err)
	var member, owner, ownClient, hiddenClient, ownCase, hiddenCase, otherWorkspace int64
	must(t, db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureMemberEmail).Scan(&member))
	must(t, db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureOwnerEmail).Scan(&owner))
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Own client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, member).Scan(&ownClient))
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Hidden client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, owner).Scan(&hiddenClient))
	must(t, db.QueryRow(`INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, 'Own case', 'Call', 'own', '2026-01-01T00:00:00Z') RETURNING id`, workspace, ownClient, member, owner).Scan(&ownCase))
	must(t, db.QueryRow(`INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, 'Hidden case', 'Call', 'hidden', '2026-01-01T00:00:00Z') RETURNING id`, workspace, hiddenClient, member, owner).Scan(&hiddenCase))
	must(t, db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Other workspace', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&otherWorkspace))
	must(t, db.Close())
	tab := fixture.newTab(t, 375, 812, "")
	disableJS(t, tab)
	navigate(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureMemberEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form:has(#email) button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "member sign-in failed")
	root := fmt.Sprintf("%s/workspaces/%d", origin, workspace)
	navigate(t, tab, root+"/clients/"+id.EncodeKey(id.TypeClient, ownClient))
	eventually(t, tab, `document.body.innerText.includes('Own client') && document.body.innerText.includes('Own case')`, "own client and case unavailable")
	navigate(t, tab, root+"/review-cases")
	if !eval[bool](t, tab, `document.body.innerText.includes('Own case') && !document.body.innerText.includes('Hidden case')`) {
		t.Fatal("conditional case list leaked another client")
	}
	navigate(t, tab, root+"/review-cases/"+id.EncodeKey(id.TypeReviewCase, hiddenCase))
	eventually(t, tab, `document.body.innerText.includes('Case unavailable')`, "other client case was not denied")
	navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/review-cases/%s", origin, otherWorkspace, id.EncodeKey(id.TypeReviewCase, ownCase)))
	if eval[bool](t, tab, `document.body.innerText.includes('Own case') || document.body.innerText.includes('Hidden case')`) {
		t.Fatal("other workspace leaked case data")
	}
	db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	_, err = db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]`, workspace)
	must(t, err)
	must(t, db.Close())
	navigate(t, tab, root+"/review-cases/"+id.EncodeKey(id.TypeReviewCase, ownCase))
	eventually(t, tab, `document.body.innerText.includes('Case unavailable')`, "revoked case access was not denied")
	if eval[bool](t, tab, `document.body.innerText.includes('Own case')`) {
		t.Fatal("revoked access leaked case")
	}
	evidence := "/tmp/dyco-spec-drafts/evidence-431"
	must(t, os.MkdirAll(evidence, 0755))
	_, err = tab.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "conditional-revoked-mobile.png")), FullPage: playwright.Bool(true)})
	must(t, err)
}

func TestSSRReviewCaseWideKeyboardAndDenied(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	var client, caseID int64
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) SELECT ?, id, 'Case fixture', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, fixtureOwnerEmail).Scan(&client))
	must(t, db.QueryRow(`INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) SELECT ?, ?, id, id, 'Wide case', 'Call', 'fixture', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, client, fixtureOwnerEmail).Scan(&caseID))
	must(t, db.Close())
	evidence := "/tmp/dyco-spec-drafts/evidence-431"
	must(t, os.MkdirAll(evidence, 0755))
	root := fmt.Sprintf("%s/workspaces/%d", origin, workspace)
	wide := fixture.newTab(t, 1440, 900, "")
	disableJS(t, wide)
	navigate(t, wide, origin+"/login")
	fill(t, wide, "#email", fixtureOwnerEmail)
	fill(t, wide, "#password", fixturePassword)
	click(t, wide, `form:has(#email) button[type="submit"]`)
	eventually(t, wide, `location.pathname !== '/login'`, "owner sign-in failed")
	navigate(t, wide, root+"/review-cases")
	focused := false
	for range 80 {
		must(t, wide.Keyboard().Press("Tab"))
		if eval[bool](t, wide, `document.activeElement?.tagName === 'A' && document.activeElement.textContent.trim() === 'Wide case'`) {
			focused = eval[bool](t, wide, `document.activeElement.matches(':focus-visible')`)
			break
		}
	}
	if !focused {
		t.Fatal("case link did not receive visible keyboard focus")
	}
	must(t, wide.Keyboard().Press("Enter"))
	must(t, wide.WaitForURL("**/review-cases/*"))
	eventually(t, wide, `document.body.innerText.includes('Wide case')`, "keyboard case navigation failed")
	if eval[bool](t, wide, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("wide page overflow")
	}
	_, err = wide.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "open-wide-keyboard.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	conflicting := fixture.newTab(t, 1440, 900, "")
	disableJS(t, conflicting)
	navigate(t, conflicting, origin+"/login")
	fill(t, conflicting, "#email", fixtureOwnerEmail)
	fill(t, conflicting, "#password", fixturePassword)
	click(t, conflicting, `form:has(#email) button[type="submit"]`)
	eventually(t, conflicting, `location.pathname !== '/login'`, "second owner sign-in failed")
	casePath := root + "/review-cases/" + id.EncodeKey(id.TypeReviewCase, caseID)
	navigate(t, conflicting, casePath+"/resolve")
	fill(t, conflicting, `textarea[name="note"]`, "Second draft")
	click(t, wide, `a:has-text("Resolve case")`)
	fill(t, wide, `textarea[name="note"]`, "First resolution")
	click(t, wide, `button:has-text("Resolve case")`)
	eventually(t, wide, `document.body.innerText.includes('First resolution')`, "first resolution missing")
	click(t, conflicting, `button:has-text("Resolve case")`)
	waitVisible(t, conflicting, `[role="alert"]`)
	if eval[string](t, conflicting, `document.querySelector('[name=note]').value`) != "Second draft" || !eval[bool](t, conflicting, `document.body.innerText.includes('First resolution')`) {
		t.Fatal("conflict did not preserve draft and show current resolution")
	}
	if eval[bool](t, conflicting, `!!document.querySelector('button[type=submit]')`) {
		t.Fatal("resolved case offered an impossible retry")
	}
	_, err = conflicting.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "conflict-wide.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	denied := fixture.newTab(t, 1440, 900, "")
	disableJS(t, denied)
	navigate(t, denied, origin+"/login")
	fill(t, denied, "#email", fixtureMemberEmail)
	fill(t, denied, "#password", fixturePassword)
	click(t, denied, `form:has(#email) button[type="submit"]`)
	eventually(t, denied, `location.pathname !== '/login'`, "member sign-in failed")
	navigate(t, denied, casePath)
	eventually(t, denied, `document.body.innerText.includes('Case unavailable')`, "permission denied state missing")
	if eval[bool](t, denied, `document.body.innerText.includes('Wide case')`) {
		t.Fatal("denied case leaked content")
	}
	_, err = denied.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "denied-wide.png")), FullPage: playwright.Bool(true)})
	must(t, err)

	db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	_, err = db.Exec(`UPDATE users SET locale = 'es' WHERE email = ?`, fixtureOwnerEmail)
	must(t, err)
	var spanishCase int64
	must(t, db.QueryRow(`INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) SELECT ?, ?, id, id, 'Consulta', 'Llamar', 'spanish', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, client, fixtureOwnerEmail).Scan(&spanishCase))
	must(t, db.Close())
	spanish := fixture.newTab(t, 375, 812, "")
	disableJS(t, spanish)
	navigate(t, spanish, origin+"/login")
	fill(t, spanish, "#email", fixtureOwnerEmail)
	fill(t, spanish, "#password", fixturePassword)
	click(t, spanish, `form:has(#email) button[type="submit"]`)
	eventually(t, spanish, `location.pathname !== '/login'`, "Spanish owner sign-in failed")
	navigate(t, spanish, root+"/review-cases/"+id.EncodeKey(id.TypeReviewCase, spanishCase)+"/resolve")
	eventually(t, spanish, `document.body.innerText.includes('Resolver caso')`, "Spanish resolution form missing")
	fill(t, spanish, `textarea[name="note"]`, " ")
	click(t, spanish, `button:has-text("Resolver caso")`)
	waitVisible(t, spanish, `[role="alert"]`)
	if !eval[bool](t, spanish, `document.documentElement.lang === 'es' && document.body.innerText.includes('Revisa los datos') && document.querySelector('[name=note]').value === ' '`) {
		t.Fatal("Spanish validation did not preserve the draft")
	}
	_, err = spanish.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "validation-spanish-mobile.png")), FullPage: playwright.Bool(true)})
	must(t, err)
}

func TestSSRReviewCasesNoJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	var client, entry int64
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) SELECT ?, id, 'Case fixture', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, fixtureOwnerEmail).Scan(&client))
	must(t, db.QueryRow(`INSERT INTO client_timeline_entries (workspace_id, client_id, author_id, entry_type, text, created_at) SELECT ?, ?, id, 'note', 'Synthetic question', '2026-01-01T00:00:00Z' FROM users WHERE email = ? RETURNING id`, workspace, client, fixtureOwnerEmail).Scan(&entry))
	must(t, db.Close())
	evidence := "/tmp/dyco-spec-drafts/evidence-431"
	must(t, os.MkdirAll(evidence, 0755))
	tab := fixture.newTab(t, 375, 812, "")
	disableJS(t, tab)
	navigate(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form:has(#email) button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
	root := fmt.Sprintf("%s/workspaces/%d", origin, workspace)
	clientPath := root + "/clients/" + id.EncodeKey(id.TypeClient, client)
	navigate(t, tab, root+"/review-cases")
	eventually(t, tab, `document.body.innerText.includes('No cases match these filters.')`, "empty queue missing")
	_, err = tab.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "empty-mobile.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	navigate(t, tab, clientPath)
	click(t, tab, `a:has-text("Create case from this entry")`)
	fill(t, tab, `textarea[name="reason"]`, "Needs staff review")
	fill(t, tab, `textarea[name="nextAction"]`, "Call client")
	click(t, tab, `button:has-text("Create case")`)
	eventually(t, tab, `document.body.innerText.includes('Needs staff review')`, "created case missing")
	click(t, tab, `a:has-text("Needs staff review")`)
	eventually(t, tab, `document.body.innerText.includes('View source entry')`, "source link missing")
	_, err = tab.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "case-mobile.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	click(t, tab, `a:has-text("Resolve case")`)
	fill(t, tab, `textarea[name="note"]`, " ")
	click(t, tab, `button:has-text("Resolve case")`)
	waitVisible(t, tab, `[role="alert"]`)
	if !strings.Contains(eval[string](t, tab, `document.querySelector('[name=note]').value`), " ") {
		t.Fatal("invalid note draft was lost")
	}
	fill(t, tab, `textarea[name="note"]`, "Called client")
	click(t, tab, `button:has-text("Retry")`)
	eventually(t, tab, `document.body.innerText.includes('Called client')`, "resolution missing")
	_, err = tab.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(evidence, "resolved-mobile.png")), FullPage: playwright.Bool(true)})
	must(t, err)
	click(t, tab, `a:has-text("View source entry")`)
	waitVisible(t, tab, `#timeline-`+id.EncodeKey(id.TypeClientTimelineEntry, entry))
	if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("mobile overflow")
	}
}
