//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
)

func pendingTransactionBoundaryFixture(t *testing.T) (context.Context, string) {
	fixture := newFixture(t, fixtureNone)
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "transactions.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Transactions"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if err := scheduling.NewService(db, auth).SetTimeZone(ctx, actor, owner.WorkspaceID, "Pacific/Kiritimati"); err != nil {
		t.Fatal(err)
	}
	service := transactions.NewService(db, auth)
	for _, entry := range []transactions.Input{
		{Description: "Before boundary", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-02-28"},
		{Description: "Leap day", Direction: "in", AmountMinor: 200, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-02-29"},
		{Description: "After boundary", Direction: "in", AmountMinor: 400, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-03-01"},
	} {
		if _, err := service.Create(ctx, actor, owner.WorkspaceID, entry); err != nil {
			t.Fatal(err)
		}
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(clients.NewService(db, config.SQLite, auth, 50), nil)
	handler.EnableTransactions(service)
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	return tab, "/workspaces/" + owner.WorkspaceID.String()
}

func TestPendingTotalsTimezoneDateBoundaries(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/transactions/totals?period=custom&start=2024-02-29&end=2024-02-29")
	eventually(t, tab, `(() => { const section = document.querySelector('section[aria-label="USD"]'); return section && section.textContent.includes('USD 2.00') && !section.textContent.includes('USD 1.00') && !section.textContent.includes('USD 4.00') && [...document.querySelectorAll('time[datetime="2024-02-29"]')].length === 2; })()`, "leap-day totals included an adjacent local date")
}

func TestPendingTransactionVoidWithoutJavaScript(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/transactions")
	row := `.list-view-table tbody tr:first-child`
	click(t, tab, row+` .list-row-menu-button`)
	click(t, tab, row+` a[href*="action=void"]`)
	waitVisible(t, tab, `#transactions-entry-details input[name="confirm_void"]`)
	click(t, tab, `#transactions-entry-details input[name="confirm_void"]`)
	click(t, tab, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
	eventually(t, tab, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Voided')`, "confirmed native void did not persist")
}

func TestPendingTransactionRefundAndReplacementWithoutJavaScript(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	path := workspace + "/transactions"
	navigate(t, tab, path)
	target := eval[string](t, tab, `([...document.querySelectorAll('.list-view-table tbody tr')].find(r => r.textContent.includes('Leap day'))?.querySelector('button[name=correction_action][value^="refund:"]')?.value || '').split(':')[1] || ''`)
	if target == "" {
		t.Fatal("refund source not found")
	}
	row := `.list-view-table tbody tr:has(button[value="refund:` + target + `"])`
	click(t, tab, row+` .list-row-menu-button`)
	click(t, tab, row+` button[value="refund:`+target+`"]`)
	eventually(t, tab, `document.querySelector('input[name="refund_of_entry_id"]')?.value === `+jsString(target)+` && document.querySelector('#transactions-direction')?.value === 'out'`, "native refund did not retain its source")
	fill(t, tab, "#transactions-description", "Native refund")
	fill(t, tab, "#transactions-amount", "1.00")
	click(t, tab, `[data-transactions-submit]`)
	eventually(t, tab, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Native refund')`, "native refund was not saved")
	navigate(t, tab, path)
	target = eval[string](t, tab, `([...document.querySelectorAll('.list-view-table tbody tr')].find(r => r.textContent.includes('Before boundary'))?.querySelector('button[name=correction_action][value^="refund:"]')?.value || '').split(':')[1] || ''`)
	if target == "" {
		t.Fatal("replacement source not found")
	}
	row = `.list-view-table tbody tr:has(button[value="refund:` + target + `"])`
	click(t, tab, row+` .list-row-menu-button`)
	click(t, tab, row+` a[href*="action=void"]`)
	click(t, tab, `#transactions-entry-details input[name="confirm_void"]`)
	click(t, tab, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
	eventually(t, tab, `!!document.querySelector('button[name="correction_action"][value=`+jsString("replace:"+target)+`]')`, "voided source did not offer replacement")
	row = `.list-view-table tbody tr:has(button[value="replace:` + target + `"])`
	click(t, tab, row+` .list-row-menu-button`)
	click(t, tab, row+` button[value="replace:`+target+`"]`)
	eventually(t, tab, `document.querySelector('input[name="replaces_entry_id"]')?.value === `+jsString(target)+` && document.querySelector('#transactions-direction')?.value === 'in'`, "native replacement did not retain its source")
	fill(t, tab, "#transactions-description", "Native replacement")
	fill(t, tab, "#transactions-amount", "1.00")
	click(t, tab, `[data-transactions-submit]`)
	eventually(t, tab, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Native replacement')`, "native replacement was not saved")
}
