//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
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

func TestSchedulingWorkingHoursDraftRecovery(t *testing.T) {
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

			name := fmt.Sprintf("Browser scheduling %s %d", tc.name, time.Now().UnixNano())
			fill(t, tab, "#scheduling-create-name", name)
			click(t, tab, `form:has(#scheduling-create-name) button[type="submit"]`)
			eventually(t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('li > strong')).some(e => e.textContent.trim() === %s)`, jsString(name)), "resource was not created")

			hoursAction := eval[string](t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('li > strong')).find(e => e.textContent.trim() === %s)?.parentElement.querySelector('form[action$="/working-hours"]')?.getAttribute('action') || ''`, jsString(name)))
			if hoursAction == "" {
				t.Fatal("working hours form not available for created resource")
			}
			form := `form[action=` + jsString(hoursAction) + `]`
			click(t, tab, `details:has(`+form+`) > summary`)
			run(t, tab, chromedp.SetValue(form+` input[name="start"]`, "17:00"), chromedp.SetValue(form+` input[name="end"]`, "09:00"))
			click(t, tab, form+` button[type="submit"]`)
			eventually(t, tab, fmt.Sprintf(`(() => { const f = document.querySelector(%s); return document.querySelector('[role="alert"]')?.textContent.includes('non-overlapping') && f?.closest('details')?.open && f.querySelector('input[name="start"]').value === '17:00' && f.querySelector('input[name="end"]').value === '09:00'; })()`, jsString(form)), "invalid working hours did not retain the open form and draft")
			run(t, tab, chromedp.SetValue(form+` input[name="start"]`, "09:00"), chromedp.SetValue(form+` input[name="end"]`, "17:00"))
			click(t, tab, form+` button[type="submit"]`)
			eventually(t, tab, fmt.Sprintf(`(() => { const f = document.querySelector(%s); const row = f?.closest('li'); return !!row && row.textContent.includes('Sunday') && row.textContent.includes('09:00') && row.textContent.includes('17:00') && !document.querySelector('[role="alert"]'); })()`, jsString(form)), "corrected working hours were not saved")
			navigate(t, tab, workspace+"/scheduling")
			eventually(t, tab, fmt.Sprintf(`(() => { const row = document.querySelector(%s)?.closest('li'); return !!row && row.textContent.includes('Sunday') && row.textContent.includes('09:00') && row.textContent.includes('17:00'); })()`, jsString(form)), "working hours did not persist after reload")
		})
	}
}

func TestSchedulingNarrowBookingRecovery(t *testing.T) {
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
			cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "scheduling.db")
			cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
			cfg.HTTP.Secure = false
			db, err := database.Open(ctx, cfg.Database)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
				t.Fatal(err)
			}
			auth, err := identity.NewService(db, cfg.Database.Driver)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
			if err != nil {
				t.Fatal(err)
			}
			service := scheduling.NewService(db, auth)
			first, err := service.Create(ctx, actor, owner.WorkspaceID, strings.Repeat("LongResource", 7), nil)
			if err != nil {
				t.Fatal(err)
			}
			second, err := service.Create(ctx, actor, owner.WorkspaceID, "Second resource", nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := service.SetWorkingHours(ctx, actor, owner.WorkspaceID, first.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
				t.Fatal(err)
			}
			catalogService := catalog.NewService(db, auth, nil)
			duration := 60
			entry, err := catalogService.Create(ctx, actor, owner.WorkspaceID, strings.Repeat("LongVisit", 8), &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
			if err != nil {
				t.Fatal(err)
			}
			start := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
			booking, err := service.Book(ctx, actor, owner.WorkspaceID, first.ID, entry.ID, start)
			if err != nil {
				t.Fatal(err)
			}
			if err := service.MoveBooking(ctx, actor, owner.WorkspaceID, first.ID, booking.ID, start.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			handler, err := web.NewHandler(auth, cfg.HTTP, "")
			if err != nil {
				t.Fatal(err)
			}
			handler.EnableScheduling(service)
			handler.EnableCatalog(catalogService)
			server := httptest.NewServer(handler.Routes())
			defer server.Close()

			fixture.baseURL = server.URL
			tab := fixture.newTab(t, 320, 800, "")
			signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			path := "/workspaces/" + owner.WorkspaceID.String() + "/scheduling"
			navigate(t, tab, path)
			firstForm := `form[action$="/` + first.ID.String() + `/bookings"]`
			secondStart := `#booking-new-start-` + second.ID.String()
			grantKeyboardActivate(t, tab, `details:has(`+firstForm+`) > summary`, kb.Enter)
			run(t, tab, chromedp.SetValue(firstForm+` input[name="start"]`, "2026-11-23T08:00"))
			grantKeyboardActivate(t, tab, firstForm+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`document.querySelector('[role="alert"]')?.textContent.includes('outside working hours') && document.querySelector(%s)?.value === '2026-11-23T08:00' && document.querySelector(%s)?.value === ''`, jsString(firstForm+` input[name="start"]`), jsString(secondStart)), "booking error lost or copied the draft")
			expectNoOverflow(t, tab, 320)
			run(t, tab, chromedp.SetValue(firstForm+` input[name="start"]`, "2026-11-23T11:00"))
			grantKeyboardActivate(t, tab, firstForm+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, `document.body.textContent.includes('2026-11-23 11:00')`, "corrected booking was not saved")
			history := `li:has(form[action$="/` + booking.ID.String() + `/status"]) details:has(> summary.btn-outline) > summary`
			grantKeyboardActivate(t, tab, history, kb.Enter)
			eventually(t, tab, `document.querySelector('details[open] > ul')?.textContent.includes('2026-11-23 09:00')`, "keyboard did not open booking history")
			expectNoOverflow(t, tab, 320)
			status := `form[action$="/` + booking.ID.String() + `/status"] button[value="done"]`
			grantKeyboardActivate(t, tab, status, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`!document.querySelector(%s) && document.body.textContent.includes('(done)')`, jsString(status)), "keyboard status action did not save")
		})
	}
}
