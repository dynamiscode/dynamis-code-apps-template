//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/web"
)

func TestTotalsPresetMonthRollover(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "totals.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Totals rollover"}, identity.AuditContext{})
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
	now := time.Date(2024, time.February, 29, 10, 30, 0, 0, time.UTC)
	service := transactions.NewServiceWithClock(db, auth, func() time.Time { return now })
	for _, entry := range []transactions.Input{
		{Description: "January end", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-31"},
		{Description: "February start", Direction: "in", AmountMinor: 200, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-02-01"},
		{Description: "Leap day", Direction: "in", AmountMinor: 400, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-02-29"},
		{Description: "March start", Direction: "in", AmountMinor: 800, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-03-01"},
		{Description: "March end", Direction: "in", AmountMinor: 1600, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-03-31"},
		{Description: "April start", Direction: "in", AmountMinor: 3200, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-04-01"},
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
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/transactions/totals")
	eventually(t, tab, `(() => { const dates = [...document.querySelectorAll('time[datetime]')].map(e => e.getAttribute('datetime')); const total = document.querySelector('section[aria-label="USD"] > dl dd'); return dates.join(',') === '2024-03-01,2024-03-31' && total?.textContent.trim() === 'USD 24.00'; })()`, "this-month preset did not show March dates and entries in the workspace timezone")
	selectByLabelID(t, tab, "transactions-totals-period", "last_month")
	click(t, tab, `form[action$="/transactions/totals"] button[type="submit"]`)
	eventually(t, tab, `(() => { const dates = [...document.querySelectorAll('time[datetime]')].map(e => e.getAttribute('datetime')); const total = document.querySelector('section[aria-label="USD"] > dl dd'); return dates.join(',') === '2024-02-01,2024-02-29' && total?.textContent.trim() === 'USD 6.00'; })()`, "last-month preset did not show leap-year February dates and entries")
}
