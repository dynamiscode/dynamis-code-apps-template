//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXFormWidgetsDateRangeRecovery(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, workspace := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/transactions/totals")
			selectByLabelID(t, tab, "transactions-totals-period", "custom")
			run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-02-29"))
			click(t, tab, `label[for="transactions-totals-start"]`)
			if !eval[bool](t, tab, `document.activeElement === document.querySelector('#transactions-totals-start') && document.activeElement.type === 'date'`) {
				t.Fatal("date label did not focus the native date input")
			}
			click(t, tab, `label[for="transactions-totals-end"]`)
			if !eval[bool](t, tab, `document.activeElement === document.querySelector('#transactions-totals-end') && document.activeElement.type === 'date'`) {
				t.Fatal("end date label did not focus the native date input")
			}
			run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-03-01"), chromedp.SetValue("#transactions-totals-end", "2024-02-28"))
			run(t, tab, chromedp.Focus(`form:has(#transactions-totals-start) button[type="submit"]`), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `document.querySelector('[role="alert"]') && document.querySelector('#transactions-totals-period').value === 'custom' && document.querySelector('#transactions-totals-start').value === '2024-03-01' && document.querySelector('#transactions-totals-end').value === '2024-02-28'`, "invalid date range did not retain the draft")
			run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-02-29"), chromedp.SetValue("#transactions-totals-end", "2024-02-29"))
			run(t, tab, chromedp.Focus(`form:has(#transactions-totals-start) button[type="submit"]`), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `(() => { const section = document.querySelector('section[aria-label="USD"]'); return !document.querySelector('[role="alert"]') && section && section.textContent.includes('USD 2.00') && !section.textContent.includes('USD 1.00') && !section.textContent.includes('USD 4.00'); })()`, "corrected date range did not show leap-day totals")
		})
	}
}

func TestUXFormWidgetsTimeRangeRecovery(t *testing.T) {
	fixture := newFixture(t)
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab := fixture.newTab(t, 1280, 900, "")
			signIn(t, tab)
			workspace := openWorkspaceSettings(t, tab, "/scheduling")
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
				navigate(t, tab, workspace+"/scheduling")
			}
			name := fmt.Sprintf("Widget hours %s %d", tc.name, time.Now().UnixNano())
			fill(t, tab, "#scheduling-create-name", name)
			click(t, tab, `form:has(#scheduling-create-name) button[type="submit"]`)
			eventually(t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('li > strong')).some(e => e.textContent.trim() === %s)`, jsString(name)), "resource was not created")
			action := eval[string](t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('li > strong')).find(e => e.textContent.trim() === %s)?.parentElement.querySelector('form[action$="/working-hours"]')?.getAttribute('action') || ''`, jsString(name)))
			if action == "" {
				t.Fatal("working hours form missing")
			}
			form := `form[action=` + jsString(action) + `]`
			grantKeyboardActivate(t, tab, `details:has(`+form+`) > summary`, kb.Enter)
			start := form + ` input[name="start"]`
			end := form + ` input[name="end"]`
			id := eval[string](t, tab, `document.querySelector(`+jsString(start)+`).id`)
			run(t, tab, chromedp.SetValue(start, "09:00"))
			click(t, tab, `label[for=`+jsString(id)+`]`)
			if !eval[bool](t, tab, `document.activeElement === document.querySelector(`+jsString(start)+`) && document.activeElement.type === 'time'`) {
				t.Fatal("time label did not focus the native time input")
			}
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			if !eval[bool](t, tab, `document.querySelector(`+jsString(start)+`).value !== '09:00' && document.querySelector(`+jsString(start)+`).value !== ''`) {
				t.Fatal("ArrowUp did not change the focused time")
			}
			endID := eval[string](t, tab, `document.querySelector(`+jsString(end)+`).id`)
			run(t, tab, chromedp.SetValue(end, "17:00"))
			click(t, tab, `label[for=`+jsString(endID)+`]`)
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			if !eval[bool](t, tab, `document.activeElement === document.querySelector(`+jsString(end)+`) && document.activeElement.value !== '17:00' && document.activeElement.value !== ''`) {
				t.Fatal("end time label or keyboard interaction failed")
			}
			run(t, tab, chromedp.SetValue(start, "17:00"), chromedp.SetValue(end, "09:00"))
			grantKeyboardActivate(t, tab, form+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`(() => { const f = document.querySelector(%s); return document.querySelector('[role="alert"]') && f?.closest('details')?.open && f.querySelector('input[name="start"]').value === '17:00' && f.querySelector('input[name="end"]').value === '09:00'; })()`, jsString(form)), "invalid time range did not retain the draft")
			run(t, tab, chromedp.SetValue(start, "09:00"), chromedp.SetValue(end, "17:00"))
			grantKeyboardActivate(t, tab, form+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`(() => { const row = document.querySelector(%s)?.closest('li'); return !document.querySelector('[role="alert"]') && row && row.textContent.includes('09:00') && row.textContent.includes('17:00'); })()`, jsString(form)), "corrected time range was not saved")
		})
	}
}

func TestUXFormWidgetsCheckboxLabelAndKeyboard(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, workspace := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/transactions")
			row := `.list-view-table tbody tr:first-child`
			click(t, tab, row+` .list-row-menu-button`)
			click(t, tab, row+` a[href*="action=void"]`)
			checkbox := `#transactions-entry-details input[name="confirm_void"]`
			waitVisible(t, tab, checkbox)
			click(t, tab, `#transactions-entry-details label:has(input[name="confirm_void"]) span`)
			if !eval[bool](t, tab, `document.querySelector('#transactions-entry-details input[name="confirm_void"]').checked`) {
				t.Fatal("checkbox label did not check confirmation")
			}
			run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
			if !eval[bool](t, tab, `!document.querySelector('#transactions-entry-details input[name="confirm_void"]').checked`) {
				t.Fatal("Space did not uncheck confirmation")
			}
			click(t, tab, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
			if !eval[bool](t, tab, `!!document.querySelector('#transactions-entry-details input[name="confirm_void"]:invalid')`) {
				t.Fatal("unchecked confirmation did not block submission")
			}
			run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
			click(t, tab, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
			eventually(t, tab, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Voided')`, "keyboard-confirmed void was not saved")
		})
	}
}

func TestUXFormWidgetsBookingDateTimeRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
			if err != nil {
				t.Fatal(err)
			}
			cfg.Database.Driver = config.SQLite
			cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "widgets.db")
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
			owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Widget booking"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
			if err != nil {
				t.Fatal(err)
			}
			service := scheduling.NewService(db, auth)
			resource, err := service.Create(ctx, actor, owner.WorkspaceID, "Widget room", nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := service.SetWorkingHours(ctx, actor, owner.WorkspaceID, resource.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
				t.Fatal(err)
			}
			catalogService := catalog.NewService(db, auth, nil)
			duration := 60
			entry, err := catalogService.Create(ctx, actor, owner.WorkspaceID, "Widget visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
			if err != nil {
				t.Fatal(err)
			}
			handler, err := web.NewHandler(auth, cfg.HTTP, "")
			if err != nil {
				t.Fatal(err)
			}
			handler.EnableScheduling(service)
			handler.EnableCatalog(catalogService)
			server := httptest.NewServer(handler.Routes())
			t.Cleanup(server.Close)

			fixture.baseURL = server.URL
			tab := fixture.newTab(t, 1280, 900, "")
			signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/scheduling")
			form := `form[action$="/` + resource.ID.String() + `/bookings"]`
			start := `#booking-new-start-` + resource.ID.String()
			grantKeyboardActivate(t, tab, `details:has(`+form+`) > summary`, kb.Enter)
			run(t, tab, chromedp.SetValue(start, "2026-11-23T08:00"))
			click(t, tab, `label[for=`+jsString("booking-new-start-"+resource.ID.String())+`]`)
			if !eval[bool](t, tab, `document.activeElement === document.querySelector(`+jsString(start)+`) && document.activeElement.type === 'datetime-local'`) {
				t.Fatal("booking label did not focus the native date-time input")
			}
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			if !eval[bool](t, tab, `document.querySelector(`+jsString(start)+`).value !== '2026-11-23T08:00' && document.querySelector(`+jsString(start)+`).value !== ''`) {
				t.Fatal("ArrowUp did not change the focused booking date-time")
			}
			run(t, tab, chromedp.SetValue(start, "2026-11-23T08:00"))
			grantKeyboardActivate(t, tab, form+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`document.querySelector('[role="alert"]') && document.querySelector(%s)?.value === '2026-11-23T08:00' && document.querySelector(%s)?.value === %s && document.querySelector(%s)?.closest('details')?.open`, jsString(start), jsString(form+` select[name="entry_id"]`), jsString(entry.ID.String()), jsString(form)), "rejected booking lost its date-time or selected service")
			run(t, tab, chromedp.SetValue(start, "2026-11-23T10:00"))
			grantKeyboardActivate(t, tab, form+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, `!document.querySelector('[role="alert"]') && document.body.textContent.includes('2026-11-23 10:00')`, "corrected booking was not saved")
		})
	}
}
