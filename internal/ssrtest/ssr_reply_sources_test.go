//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRReplySourcesNativeJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)

	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	var adminID int64
	must(t, db.QueryRow(`INSERT INTO users(email,password_hash,email_verified_at,created_at) SELECT 'reply-admin@example.invalid',password_hash,email_verified_at,'2026-01-01' FROM users WHERE email=? RETURNING id`, fixtureOwnerEmail).Scan(&adminID))
	_, err = db.Exec(`INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES(?,?,'admin','2026-01-01')`, workspace, adminID)
	must(t, err)
	var entryID int64
	must(t, db.QueryRow(`INSERT INTO catalog_entries(workspace_id,name,duration_minutes,archived_at) VALUES(?,?,NULL,NULL) RETURNING id`, workspace, "Initial consultation").Scan(&entryID))
	_, err = db.Exec(`INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES(?,'manual',NULL,'USD','Standard','')`, entryID)
	must(t, err)
	must(t, db.Close())

	path := fmt.Sprintf("%s/workspaces/%d/settings/reply-sources", origin, workspace)
	tabFor := func(email string, javaScript bool) playwright.Page {
		tab := fixture.newTab(t, 375, 812, "")
		if !javaScript {
			disableJS(t, tab)
		}
		must(t, tab.Route("**/*", func(route playwright.Route) {
			if strings.HasPrefix(route.Request().URL(), origin+"/") {
				_ = route.Continue()
				return
			}
			_ = route.Abort()
		}))
		navigate(t, tab, origin+"/login")
		fill(t, tab, "#email", email)
		fill(t, tab, "#password", fixturePassword)
		click(t, tab, `form:has(#email) button[type="submit"]`)
		eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
		return tab
	}

	owner := tabFor(fixtureOwnerEmail, false)
	navigate(t, owner, path)
	waitVisible(t, owner, "#new-question")
	must(t, owner.Locator("#new-question").Focus())
	must(t, owner.Keyboard().Press("Tab"))
	if !eval[bool](t, owner, `document.activeElement?.id === 'new-answer-text'`) {
		t.Fatal("keyboard focus did not advance from question to answer")
	}
	fill(t, owner, "#new-question", "Opening hours?")
	fill(t, owner, "#new-answer-text", "Open weekdays.")
	click(t, owner, `button:has-text("Save draft")`)
	eventually(t, owner, `document.body.innerText.includes('Opening hours?') && document.body.innerText.includes('Draft') && document.body.innerText.includes('Open weekdays.')`, "draft preview unavailable")
	click(t, owner, `button:has-text("Approve this version")`)
	eventually(t, owner, `document.body.innerText.includes('Approved')`, "owner approval missing")

	admin := tabFor("reply-admin@example.invalid", false)
	navigate(t, admin, path)
	eventually(t, admin, `document.body.innerText.includes('Opening hours?') && document.body.innerText.includes('Approved')`, "admin cannot view approved source")
	fill(t, admin, `article textarea[name=answer]`, "Open Monday.")
	click(t, admin, `article button:has-text("Save draft")`)
	eventually(t, admin, `document.body.innerText.includes('Stale') && document.body.innerText.includes('Open Monday.')`, "edited content did not become stale")
	click(t, admin, `button:has-text("Approve this version")`)
	eventually(t, admin, `document.body.innerText.includes('Approved')`, "admin reapproval failed")
	click(t, admin, `button:has-text("Archive")`)
	eventually(t, admin, `document.body.innerText.includes('Archived')`, "archive failed")

	enhanced := tabFor(fixtureOwnerEmail, true)
	navigate(t, enhanced, path)
	waitVisible(t, enhanced, "#fact")
	_, err = enhanced.SelectOption("#fact", playwright.SelectOptionValues{Labels: &[]string{"Initial consultation — Standard"}})
	must(t, err)
	click(t, enhanced, `button:has-text("Add fact")`)
	eventually(t, enhanced, `document.body.innerText.includes('Draft') && document.body.innerText.includes('Initial consultation') && document.body.innerText.includes('Standard')`, "catalog fact draft unavailable")
	click(t, enhanced, `button:has-text("Approve this version")`)
	eventually(t, enhanced, `document.body.innerText.includes('Approved')`, "catalog fact approval failed")
	db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	_, err = db.Exec(`UPDATE catalog_prices SET variant='Changed' WHERE entry_id=?`, entryID)
	must(t, err)
	must(t, db.Close())
	navigate(t, enhanced, path)
	eventually(t, enhanced, `document.body.innerText.includes('Stale') && document.body.innerText.includes('Content changed or is no longer available')`, "catalog change did not stale approval")
	click(t, enhanced, `button:has-text("Approve this version")`)
	eventually(t, enhanced, `document.body.innerText.includes('Approved') && document.body.innerText.includes('Changed')`, "catalog fact reapproval failed")

	restricted := tabFor(fixtureMemberEmail, false)
	navigate(t, restricted, path)
	eventually(t, restricted, `document.body.innerText.includes('You cannot access reply sources.')`, "restricted user not denied")
	if eval[bool](t, restricted, `document.body.innerText.includes('Opening hours?') || !!document.querySelector('input[name=question]')`) {
		t.Fatal("restricted user saw source or controls")
	}
	if eval[bool](t, admin, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("reply sources overflowed at 375px")
	}
}
