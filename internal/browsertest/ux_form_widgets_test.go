//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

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
