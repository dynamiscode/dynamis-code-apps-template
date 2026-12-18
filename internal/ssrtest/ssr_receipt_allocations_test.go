//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRReceivableReceiptJourney(t *testing.T) {
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) {
			fixture := newFixture(t, fixtureNone)
			_, caFile := workspaceSMTP(t)
			origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)
			db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			var client int64
			if err = db.QueryRow(`INSERT INTO clients(workspace_id,display_name,version,created_at,updated_at) VALUES(?,'Receipt client',1,?,?) RETURNING id`, workspace, now, now).Scan(&client); err != nil {
				t.Fatal(err)
			}
			db.Close()
			tab := fixture.newTab(t, 320, 800, "")
			navigate(t, tab, origin+"/login")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			click(t, tab, `form:has(#email) button[type="submit"]`)
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
			disableJS(t, tab)
			navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/finance/accounts/new", origin, workspace))
			fill(t, tab, "#account-name", "Receipt till")
			_, err = tab.SelectOption("#account-currency", playwright.SelectOptionValues{Values: &[]string{"USD"}})
			must(t, err)
			fill(t, tab, "#account-amount", "100.00")
			fill(t, tab, "#account-date", "2020-01-01")
			fill(t, tab, "#account-reference", "Opening evidence")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Account saved.')`, "account not created")
			navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/finance/receivables/new?clientId=%d", origin, workspace, client))
			fill(t, tab, "#amount", "100.00")
			fill(t, tab, "#currency", "USD")
			fill(t, tab, "#issue", "2020-01-01")
			fill(t, tab, "#reason", "Historical obligation")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Receivable saved.')`, "receivable not created")
			record := func(amount, reference string) {
				t.Helper()
				must(t, tab.Locator(`a:has-text("Record receipt")`).Focus())
				must(t, tab.Keyboard().Press("Enter"))
				eventually(t, tab, `document.body.textContent.includes('Select a cash account')`, "account selection did not load")
				click(t, tab, `a:has-text("Receipt till")`)
				eventually(t, tab, `location.search.includes('receipt=record') && !!document.querySelector('input[name="amount"]')`, "receipt form did not load")
				fill(t, tab, `input[name="amount"]`, amount)
				fill(t, tab, `input[name="effectiveOn"]`, "2021-01-01")
				fill(t, tab, `input[name="reference"]`, reference)
				fill(t, tab, `input[name="reason"]`, "Historical receipt")
				_, err = tab.SelectOption(`select[name="paymentMethod"]`, playwright.SelectOptionValues{Values: &[]string{"cash"}})
				must(t, err)
				click(t, tab, `button:has-text("Review receipt")`)
				eventually(t, tab, `document.body.textContent.includes('Outstanding after this action')`, "receipt review missing")
				click(t, tab, `button:has-text("Confirm receipt")`)
				eventually(t, tab, `document.body.textContent.includes('Receipt recorded.')`, "receipt not recorded")
			}
			record("40.00", "partial-1")
			eventually(t, tab, `document.body.textContent.includes('60.00') && document.body.textContent.includes('Partially paid')`, "partial balance missing")
			record("60.00", "partial-2")
			eventually(t, tab, `document.body.textContent.includes('Paid') && document.body.textContent.includes('0.00')`, "paid balance missing")
			fill(t, tab, `li:has-text("partial-1") input[name="effectiveOn"]`, "2022-01-01")
			fill(t, tab, `li:has-text("partial-1") input[name="reason"]`, "Recorded twice")
			click(t, tab, `li:has-text("partial-1") button:has-text("Review correction")`)
			eventually(t, tab, `document.body.textContent.includes('Review receipt correction')`, "correction review missing")
			click(t, tab, `button:has-text("Confirm correction")`)
			eventually(t, tab, `document.body.textContent.includes('Receipt corrected.') && document.body.textContent.includes('40.00')`, "correction did not reopen")
			eventually(t, tab, `document.readyState === 'complete'`, "receipt styles not ready")
			if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
				t.Fatal("receipt journey overflows at 320px")
			}
			navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/finance/receivables/new?clientId=%d", origin, workspace, client))
			fill(t, tab, "#amount", "90071992547409.93")
			fill(t, tab, "#currency", "USD")
			fill(t, tab, "#issue", "2020-01-01")
			fill(t, tab, "#reason", "Large historical obligation")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Receivable saved.')`, "large receivable not created")
			record("90071992547409.93", "large-exact")
			db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			var entryID transactions.EntryID
			err = db.QueryRow(`SELECT d.transaction_id FROM finance_direct_movements d WHERE d.workspace_id=? AND d.support_reference='large-exact'`, workspace).Scan(&entryID)
			if err != nil {
				t.Fatal(err)
			}
			db.Close()
			navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/transactions?details=%s", origin, workspace, entryID.String()))
			exact := transactions.FormatAmount(9007199254740993, "USD", "en")
			eventually(t, tab, fmt.Sprintf(`document.body.textContent.includes(%q)`, exact), "large transaction amount rounded or missing")
			if app == "root" {
				summary := transactions.FormatAmount(9007199254746993, "USD", "en")
				eventually(t, tab, fmt.Sprintf(`document.body.textContent.includes(%q)`, summary), "large summary rounded or missing")
			}
			db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			auth, err := identity.NewService(db, config.SQLite)
			if err != nil {
				t.Fatal(err)
			}
			var owner identity.UserID
			if err = db.QueryRow(`SELECT user_id FROM workspace_members WHERE workspace_id=? AND role='owner'`, workspace).Scan(&owner); err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(context.Background(), owner, identity.WorkspaceID(workspace), identity.ResourcesWrite)
			if err != nil {
				t.Fatal(err)
			}
			service := transactions.NewService(db, auth)
			original, err := service.Create(context.Background(), actor, identity.WorkspaceID(workspace), transactions.Input{Description: "Large replacement source", Direction: "in", AmountMinor: 9007199254740993, Currency: "USD", PaymentMethod: "cash"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = service.Void(context.Background(), actor, identity.WorkspaceID(workspace), original.ID, "Incorrect entry", "non_refund"); err != nil {
				t.Fatal(err)
			}
			db.Close()
			navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/transactions?details=%s", origin, workspace, original.ID.String()))
			click(t, tab, `button:has-text("Replace this entry")`)
			eventually(t, tab, `document.querySelector('input[name="amount"]')?.value === '9007199254740993'`, "replacement prefill rounded")
		})
	}
}
