//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRPayablesNativeJourney(t *testing.T) {
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) {
			fixture := newFixture(t, fixtureNone)
			_, caFile := workspaceSMTP(t)
			origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)

			db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			must(t, err)
			var categoryID int64
			must(t, db.QueryRow(`INSERT INTO transactions_expense_categories(workspace_id,name) VALUES (?,'Materials') RETURNING id`, workspace).Scan(&categoryID))
			must(t, db.Close())

			tab := fixture.newTab(t, 375, 812, "")
			disableJS(t, tab)
			must(t, tab.Route("**/*", func(route playwright.Route) {
				if strings.HasPrefix(route.Request().URL(), origin+"/") {
					_ = route.Continue()
					return
				}
				_ = route.Abort()
			}))
			navigate(t, tab, origin+"/login")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			click(t, tab, `form:has(#email) button[type="submit"]`)
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")

			base := fmt.Sprintf("%s/workspaces/%d/finance", origin, workspace)
			navigate(t, tab, base+"/suppliers/new")
			fill(t, tab, "#supplier-name", "Timber supplier")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Supplier saved.')`, "supplier creation failed")

			navigate(t, tab, base+"/accounts/new")
			fill(t, tab, "#account-name", "Payable till")
			_, err = tab.SelectOption("#account-currency", playwright.SelectOptionValues{Values: &[]string{"USD"}})
			must(t, err)
			fill(t, tab, "#account-amount", "100.00")
			fill(t, tab, "#account-date", "2020-01-01")
			fill(t, tab, "#account-reference", "Opening evidence")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Account saved.')`, "account creation failed")
			parsedAccount, err := url.Parse(strings.Split(tab.URL(), "?")[0])
			must(t, err)
			accountID := path.Base(parsedAccount.Path)

			navigate(t, tab, base+"/payables/new")
			_, err = tab.SelectOption(`select[name="supplierId"]`, playwright.SelectOptionValues{Labels: &[]string{"Timber supplier"}})
			must(t, err)
			fill(t, tab, `input[name="amount"]`, "50.00")
			_, err = tab.SelectOption(`select[name="currency"]`, playwright.SelectOptionValues{Values: &[]string{"USD"}})
			must(t, err)
			_, err = tab.SelectOption(`select[name="categoryId"]`, playwright.SelectOptionValues{Labels: &[]string{"Materials"}})
			must(t, err)
			fill(t, tab, `input[name="effectiveOn"]`, "2020-01-01")
			fill(t, tab, `input[name="dueOn"]`, "2020-01-02")
			fill(t, tab, `input[name="reason"]`, "Historical supplier bill")
			click(t, tab, `button:has-text("Save bill")`)
			eventually(t, tab, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('Supplier bill') && document.body.textContent.toLowerCase().includes('overdue') && document.body.textContent.includes('50.00 USD')`, "bill detail did not show overdue balance")
			if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
				t.Fatal("payable detail overflowed at 375px")
			}
			billURL := strings.Split(tab.URL(), "?")[0]

			db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			must(t, err)
			var entryCount int
			must(t, db.QueryRow(`SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=?`, workspace).Scan(&entryCount))
			if entryCount != 0 {
				t.Fatalf("a bill alone created %d transaction entries", entryCount)
			}
			must(t, db.Close())

			pay := func(amount, effectiveOn, reason string) {
				t.Helper()
				_, err := tab.SelectOption(`select[name="accountId"]`, playwright.SelectOptionValues{Values: &[]string{accountID}})
				must(t, err)
				fill(t, tab, `section:has-text("Record payment") input[name="amount"]`, amount)
				fill(t, tab, `section:has-text("Record payment") input[name="effectiveOn"]`, effectiveOn)
				_, err = tab.SelectOption(`select[name="methodId"]`, playwright.SelectOptionValues{Values: &[]string{"cash"}})
				must(t, err)
				fill(t, tab, `section:has-text("Record payment") input[name="reason"]`, reason)
				must(t, tab.Locator(`button:has-text("Review payment")`).Focus())
				must(t, tab.Keyboard().Press("Enter"))
				eventually(t, tab, `document.body.textContent.includes('Review before confirming')`, "payment review missing")
			}

			pay("20.00", "2020-01-03", "Historical partial payment")
			eventually(t, tab, `document.body.textContent.includes('Payable till')`, "payment review did not identify account")
			click(t, tab, `button:has-text("Confirm")`)
			eventually(t, tab, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('30.00 USD') && document.body.textContent.includes('20.00 USD')`, "partial payment balance or history missing")

			pay("40.00", "2020-01-04", "Historical overpayment")
			click(t, tab, `button:has-text("Confirm")`)
			eventually(t, tab, `document.body.textContent.includes('Review your draft') && document.querySelector('input[name="amount"]')?.value === '40.00'`, "overpayment error did not preserve draft")

			navigate(t, tab, billURL)
			waitVisible(t, tab, `select[name="methodId"]`)
			pay("30.00", "2020-01-05", "Final historical payment")
			click(t, tab, `button:has-text("Confirm")`)
			eventually(t, tab, `document.body.textContent.includes('Saved.') && document.body.textContent.includes('0.00 USD') && document.body.textContent.includes('paid') && document.body.textContent.includes('30.00 USD')`, "full payment did not mark bill paid")

			db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			must(t, err)
			must(t, db.QueryRow(`SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=?`, workspace).Scan(&entryCount))
			if entryCount != 2 {
				t.Fatalf("expected two payment transactions, got %d", entryCount)
			}
			must(t, db.Close())
		})
	}
}
