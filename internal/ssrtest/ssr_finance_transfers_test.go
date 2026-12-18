//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRFinanceTransferNativeJourney(t *testing.T) {
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) { financeTransferNativeJourney(t, app) })
	}
}

func financeTransferNativeJourney(t *testing.T, app string) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"finance_accounts:read"},{"Permission":"currencies:read"}]`, workspace); err != nil {
		t.Fatal(err)
	}
	db.Close()
	tab := fixture.newTab(t, 320, 800, "")
	tab.SetDefaultNavigationTimeout(60000)
	navigate(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form:has(#email) button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "owner sign-in failed")
	disableJS(t, tab)
	create := func(name, amount string) string {
		navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/finance/accounts/new", origin, workspace))
		fill(t, tab, "#account-name", name)
		_, err = tab.SelectOption("#account-currency", playwright.SelectOptionValues{Values: &[]string{"USD"}})
		must(t, err)
		fill(t, tab, "#account-amount", amount)
		fill(t, tab, "#account-date", "2026-01-01")
		fill(t, tab, "#account-reference", "Opening evidence")
		click(t, tab, `button[type="submit"]`)
		eventually(t, tab, `document.body.textContent.includes('Account saved.')`, "account creation failed")
		return tab.URL()
	}
	sourceURL := create("Transfer till", "100.00")
	create("Transfer bank", "0.00")
	navigate(t, tab, sourceURL)
	must(t, tab.Locator(`button[name="transferAction"][value="start"]`).Focus())
	must(t, tab.Keyboard().Press("Enter"))
	_, err = tab.SelectOption(`select[name="destinationAccountId"]`, playwright.SelectOptionValues{Labels: &[]string{"Transfer bank"}})
	must(t, err)
	fill(t, tab, `input[name="amount"]`, "25.00")
	fill(t, tab, `input[name="effectiveOn"]`, "2026-01-02")
	click(t, tab, `button:has-text("Review transfer")`)
	eventually(t, tab, `document.body.textContent.includes('Transfer till') && document.body.textContent.includes('Transfer bank') && document.body.textContent.includes('25.00')`, "transfer review missing effects")
	click(t, tab, `button:has-text("Confirm transfer")`)
	eventually(t, tab, `document.body.textContent.includes('Transfer recorded') && document.body.textContent.includes('View source movement') && document.body.textContent.includes('View destination movement')`, "transfer confirmation or linked movements missing")
	click(t, tab, `a:has-text("View source movement")`)
	click(t, tab, `button:has-text("Correct transfer")`)
	fill(t, tab, `input[name="effectiveOn"]`, "2026-01-03")
	fill(t, tab, `input[name="reason"]`, "Incorrect transfer")
	click(t, tab, `button:has-text("Review")`)
	eventually(t, tab, `document.body.textContent.includes('Incorrect transfer') && document.body.textContent.includes('Transfer bank')`, "correction review missing")
	click(t, tab, `button:has-text("Confirm")`)
	eventually(t, tab, `document.body.textContent.includes('Transfer corrected')`, "correction not confirmed")
	click(t, tab, `a:has-text("View source movement")`)
	eventually(t, tab, `document.body.textContent.includes('Incorrect transfer')`, "correction history missing")
	eventually(t, tab, `document.readyState === 'complete' && document.querySelector('#movements > div') !== null && getComputedStyle(document.querySelector('#movements > div')).overflowX === 'auto'`, "transfer styles not ready")
	if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("transfer journey overflows at 320px")
	}
	reader := fixture.newTab(t, 320, 800, "")
	reader.SetDefaultNavigationTimeout(60000)
	navigate(t, reader, origin+"/login")
	fill(t, reader, "#email", fixtureMemberEmail)
	fill(t, reader, "#password", fixturePassword)
	click(t, reader, `form:has(#email) button[type="submit"]`)
	eventually(t, reader, `location.pathname !== '/login'`, "reader sign-in failed")
	disableJS(t, reader)
	navigate(t, reader, sourceURL)
	if eval[bool](t, reader, `!!document.querySelector('button[name="transferAction"]')`) {
		t.Fatal("reader can submit a transfer")
	}
}
