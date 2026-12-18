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

func TestSSRReceiptWithoutExpenseCategoryAccess(t *testing.T) {
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) { receiptWithoutExpenseCategoryAccess(t, app) })
	}
}

func receiptWithoutExpenseCategoryAccess(t *testing.T, app string) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"finance_accounts:read"},{"Permission":"finance_accounts:update"},{"Permission":"transactions:read"},{"Permission":"transactions:create"},{"Permission":"currencies:read"},{"Permission":"payment_methods:read"}]`, workspace); err != nil {
		t.Fatal(err)
	}
	db.Close()

	owner := fixture.newTab(t, 320, 800, "")
	navigate(t, owner, origin+"/login")
	fill(t, owner, "#email", fixtureOwnerEmail)
	fill(t, owner, "#password", fixturePassword)
	click(t, owner, `form:has(#email) button[type="submit"]`)
	eventually(t, owner, `location.pathname !== '/login'`, "owner sign-in failed")
	disableJS(t, owner)
	navigate(t, owner, fmt.Sprintf("%s/workspaces/%d/finance/accounts/new", origin, workspace))
	fill(t, owner, "#account-name", "Restricted till")
	_, err = owner.SelectOption("#account-currency", playwright.SelectOptionValues{Values: &[]string{"USD"}})
	must(t, err)
	fill(t, owner, "#account-amount", "20.00")
	fill(t, owner, "#account-date", "2026-01-01")
	fill(t, owner, "#account-reference", "Opening evidence")
	click(t, owner, `button[type="submit"]`)
	eventually(t, owner, `document.body.textContent.includes('Account saved.')`, "account creation failed")

	member := fixture.newTab(t, 320, 800, "")
	navigate(t, member, origin+"/login")
	fill(t, member, "#email", fixtureMemberEmail)
	fill(t, member, "#password", fixturePassword)
	click(t, member, `form:has(#email) button[type="submit"]`)
	eventually(t, member, `location.pathname !== '/login'`, "member sign-in failed")
	disableJS(t, member)
	navigate(t, member, owner.URL())
	click(t, member, `button[value="start-out"]`)
	eventually(t, member, `document.body.textContent.includes('Expense categories are unavailable')`, "expense should be denied")
	click(t, member, `a:has-text("Cancel and return to account")`)
	click(t, member, `button[value="start-in"]`)
	fill(t, member, `input[name="amount"]`, "7.00")
	fill(t, member, `input[name="effectiveOn"]`, "2026-01-02")
	fill(t, member, `input[name="description"]`, "Restricted receipt")
	fill(t, member, `input[name="receiptCategory"]`, "Sales")
	_, err = member.SelectOption(`select[name="paymentMethod"]`, playwright.SelectOptionValues{Values: &[]string{"cash"}})
	must(t, err)
	click(t, member, `button[value="review"]`)
	eventually(t, member, `document.body.textContent.includes('Review movement')`, "receipt review unavailable")
	click(t, member, `button[value="confirm"]`)
	eventually(t, member, `document.body.textContent.includes('Movement saved.') && document.body.textContent.includes('Restricted receipt') && document.body.textContent.includes('27.00')`, "receipt was not recorded")
}

func TestSSRFinanceMovementNativeJourney(t *testing.T) {
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) { financeMovementNativeJourney(t, app) })
	}
}

func financeMovementNativeJourney(t *testing.T, app string) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO transactions_expense_categories (workspace_id, name) VALUES (?, 'Supplies')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"finance_accounts:read"},{"Permission":"transactions:read"},{"Permission":"currencies:read"},{"Permission":"payment_methods:read"},{"Permission":"expense_categories:read"}]`, workspace); err != nil {
		t.Fatal(err)
	}
	db.Close()
	tab := fixture.newTab(t, 320, 800, "")
	navigate(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form:has(#email) button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "owner sign-in failed")
	disableJS(t, tab)
	navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/finance/accounts/new", origin, workspace))
	fill(t, tab, "#account-name", "Till")
	_, err = tab.SelectOption("#account-currency", playwright.SelectOptionValues{Values: &[]string{"USD"}})
	must(t, err)
	fill(t, tab, "#account-amount", "100.00")
	fill(t, tab, "#account-date", "2026-01-01")
	fill(t, tab, "#account-reference", "Opening evidence")
	click(t, tab, `button[type="submit"]`)
	eventually(t, tab, `document.body.textContent.includes('Account saved.')`, "account creation failed")
	accountURL := tab.URL()
	must(t, tab.Locator(`button[value="start-in"]`).Focus())
	must(t, tab.Keyboard().Press("Enter"))
	eventually(t, tab, `!!document.querySelector('input[name="amount"]')`, "income form unavailable")
	fill(t, tab, `input[name="amount"]`, "0")
	fill(t, tab, `input[name="effectiveOn"]`, "2026-01-02")
	fill(t, tab, `input[name="description"]`, "Cash sale")
	fill(t, tab, `input[name="receiptCategory"]`, "Sales")
	_, err = tab.SelectOption(`select[name="paymentMethod"]`, playwright.SelectOptionValues{Values: &[]string{"cash"}})
	must(t, err)
	click(t, tab, `button[value="review"]`)
	eventually(t, tab, `document.body.textContent.includes('positive amount') && document.querySelector('input[name="description"]').value === 'Cash sale'`, "invalid draft was not retained")
	click(t, tab, `button[value="edit"]`)
	fill(t, tab, `input[name="amount"]`, "10.00")
	click(t, tab, `button[value="review"]`)
	eventually(t, tab, `document.body.textContent.includes('Review movement') && document.body.textContent.includes('increase')`, "income review missing")
	click(t, tab, `a:has-text("Cancel and return to account")`)
	eventually(t, tab, `document.body.textContent.includes('100.00') && !document.body.textContent.includes('Cash sale')`, "cancel changed account history")
	click(t, tab, `button[value="start-in"]`)
	fill(t, tab, `input[name="amount"]`, "10.00")
	fill(t, tab, `input[name="effectiveOn"]`, "2026-01-02")
	fill(t, tab, `input[name="description"]`, "Cash sale")
	fill(t, tab, `input[name="receiptCategory"]`, "Sales")
	_, err = tab.SelectOption(`select[name="paymentMethod"]`, playwright.SelectOptionValues{Values: &[]string{"cash"}})
	must(t, err)
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="confirm"]`)
	eventually(t, tab, `document.body.textContent.includes('Movement saved.') && document.body.textContent.includes('Cash sale')`, "income not recorded")
	click(t, tab, `button[value="start-out"]`)
	fill(t, tab, `input[name="amount"]`, "5.00")
	fill(t, tab, `input[name="effectiveOn"]`, "2026-01-03")
	fill(t, tab, `input[name="description"]`, "Paper")
	_, err = tab.SelectOption(`select[name="categoryId"]`, playwright.SelectOptionValues{Labels: &[]string{"Supplies"}})
	must(t, err)
	_, err = tab.SelectOption(`select[name="paymentMethod"]`, playwright.SelectOptionValues{Values: &[]string{"cash"}})
	must(t, err)
	click(t, tab, `button[value="review"]`)
	eventually(t, tab, `document.body.textContent.includes('decrease') && document.body.textContent.includes('Supplies')`, "expense review missing")
	click(t, tab, `button[value="confirm"]`)
	eventually(t, tab, `document.body.textContent.includes('Movement saved.') && document.body.textContent.includes('Paper')`, "expense not recorded")
	click(t, tab, `tr:has-text("Cash sale") button[value="start-correction"]`)
	fill(t, tab, `input[name="effectiveOn"]`, "2026-01-04")
	fill(t, tab, `input[name="reason"]`, "Wrong sale")
	click(t, tab, `button[value="review"]`)
	eventually(t, tab, `document.body.textContent.includes('compensating movement') && document.body.textContent.includes('decrease')`, "correction review missing")
	click(t, tab, `button[value="confirm"]`)
	eventually(t, tab, `document.body.textContent.includes('Wrong sale') && document.body.textContent.includes('View original movement')`, "correction history missing")
	click(t, tab, `button[value="start-out"]`)
	fill(t, tab, `input[name="amount"]`, "1000.00")
	fill(t, tab, `input[name="effectiveOn"]`, "2026-01-05")
	fill(t, tab, `input[name="description"]`, "Too much")
	_, err = tab.SelectOption(`select[name="categoryId"]`, playwright.SelectOptionValues{Labels: &[]string{"Supplies"}})
	must(t, err)
	_, err = tab.SelectOption(`select[name="paymentMethod"]`, playwright.SelectOptionValues{Values: &[]string{"cash"}})
	must(t, err)
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="confirm"]`)
	eventually(t, tab, `document.body.textContent.includes('sufficient funds') && document.querySelector('input[name="description"]').value === 'Too much'`, "insufficient funds did not retain draft")
	if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("movement form overflows at 320px")
	}
	reader := fixture.newTab(t, 320, 800, "")
	navigate(t, reader, origin+"/login")
	fill(t, reader, "#email", fixtureMemberEmail)
	fill(t, reader, "#password", fixturePassword)
	click(t, reader, `form:has(#email) button[type="submit"]`)
	eventually(t, reader, `location.pathname !== '/login'`, "reader sign-in failed")
	disableJS(t, reader)
	navigate(t, reader, accountURL)
	eventually(t, reader, `document.body.textContent.includes('Cash sale')`, "reader could not view history")
	if eval[bool](t, reader, `!!document.querySelector('button[name="movementAction"]')`) {
		t.Fatal("reader can record or correct a movement")
	}
}
