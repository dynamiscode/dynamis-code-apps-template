//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRInventoryNativeJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)

	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	var entryID int64
	must(t, db.QueryRow(`INSERT INTO catalog_entries(workspace_id,name) VALUES (?,'Synthetic stock') RETURNING id`, workspace).Scan(&entryID))
	_, err = db.Exec(`UPDATE workspace_roles SET grants='[{"Permission":"workspace:read"},{"Permission":"catalog_entries:read"},{"Permission":"inventory:read"}]' WHERE workspace_id=? AND id='browser-member'`, workspace)
	must(t, err)
	must(t, db.Close())

	entryKey := catalog.EntryID(entryID).String()
	detailURL := fmt.Sprintf("%s/workspaces/%d/catalog?entry=%s", origin, workspace, entryKey)
	login := func(email string) playwright.Page {
		tab := fixture.newTab(t, 390, 844, "")
		disableJS(t, tab)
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

	owner := login(fixtureOwnerEmail)
	navigate(t, owner, detailURL)
	eventually(t, owner, `document.body.innerText.includes('Not tracked')`, "untracked inventory state missing")
	must(t, owner.Locator(`section:has(#catalog-stock-title) summary`).Focus())
	must(t, owner.Keyboard().Press("Enter"))
	fill(t, owner, `input[name="unit"]`, "pieces")
	fill(t, owner, `input[name="quantity"]`, "5")
	fill(t, owner, `input[name="threshold"]`, "2")
	fill(t, owner, `input[name="effectiveOn"]`, "2026-01-02")
	must(t, owner.Locator(`button:has-text("Enable tracking")`).Focus())
	must(t, owner.Keyboard().Press("Enter"))
	eventually(t, owner, `document.body.innerText.includes('Stock saved.') && document.body.innerText.includes('Available quantity: 5 pieces')`, "opening stock was not saved")

	must(t, owner.Locator(`section:has(#catalog-stock-title) summary`).Focus())
	must(t, owner.Keyboard().Press("Enter"))
	fill(t, owner, `section:has(#catalog-stock-title) input[name="quantity"]`, "-10")
	fill(t, owner, `section:has(#catalog-stock-title) input[name="effectiveOn"]`, "2026-01-03")
	fill(t, owner, `section:has(#catalog-stock-title) textarea[name="reason"]`, "Damaged stock")
	must(t, owner.Locator(`button:has-text("Review adjustment")`).Focus())
	must(t, owner.Keyboard().Press("Enter"))
	eventually(t, owner, `document.body.innerText.includes('Stock cannot be negative') && document.querySelector('input[name="quantity"]')?.value === '-10'`, "invalid adjustment did not preserve draft")

	fill(t, owner, `input[name="quantity"]`, "-3")
	fill(t, owner, `textarea[name="reason"]`, "Damaged stock")
	click(t, owner, `button:has-text("Review again")`)
	eventually(t, owner, `document.body.innerText.includes('Resulting stock') && document.body.innerText.includes('2 pieces') && document.body.innerText.includes('Damaged stock')`, "adjustment review did not show result")
	click(t, owner, `button:has-text("Confirm adjustment")`)
	eventually(t, owner, `document.body.innerText.includes('Available quantity: 2 pieces') && document.body.innerText.includes('Low stock') && document.body.innerText.includes('Damaged stock')`, "confirmed inventory adjustment missing")
	if eval[bool](t, owner, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("inventory detail overflowed at 390px")
	}

	reader := login(fixtureMemberEmail)
	navigate(t, reader, detailURL)
	eventually(t, reader, `document.body.innerText.includes('2 pieces') && document.body.innerText.includes('Damaged stock')`, "read-only user cannot see stock history")
	if eval[bool](t, reader, `document.body.innerText.includes('Adjust stock') || document.body.innerText.includes('Enable tracking')`) {
		t.Fatal("read-only user saw inventory mutation controls")
	}
}
