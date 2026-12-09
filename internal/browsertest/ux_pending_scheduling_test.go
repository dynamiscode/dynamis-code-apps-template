//go:build browser

package browsertest

import (
	"context"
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
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

func TestPendingSchedulingBookingConflictRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "booking-conflict.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Booking conflict"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	service := scheduling.NewService(db, auth)
	resource, err := service.Create(ctx, actor, owner.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetWorkingHours(ctx, actor, owner.WorkspaceID, resource.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	catalogService := catalog.NewService(db, auth, nil)
	duration := 60
	entry, err := catalogService.Create(ctx, actor, owner.WorkspaceID, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Book(ctx, actor, owner.WorkspaceID, resource.ID, entry.ID, time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)); err != nil {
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
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/scheduling")
	form := `form[action$="/` + resource.ID.String() + `/bookings"]`
	click(t, tab, `details:has(`+form+`) > summary`)
	run(t, tab, chromedp.SetValue(form+` input[name="start"]`, "2026-11-23T09:30"))
	held := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/scheduling/*/bookings", RequestStage: fetch.RequestStageResponse}}})
	if err := chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			held <- struct{}{}
			select {
			case <-release:
			case <-tab.Done():
				return
			}
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
		}()
	}); err != nil {
		t.Fatal(err)
	}
	run(t, tab, chromedp.Click(form+` button[type="submit"]`))
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("booking response was not held")
	}
	release <- struct{}{}
	eventually(t, tab, `document.querySelector('[role=alert]') && document.querySelector(`+jsString(form+` input[name="start"]`)+`)?.value === '2026-11-23T09:30'`, "overlap did not retain the rejected booking")
	call(t, tab, fetch.Disable, cdp.Empty{})
	run(t, tab, chromedp.SetValue(form+` input[name="start"]`, "2026-11-23T10:00"))
	click(t, tab, form+` button[type="submit"]`)
	eventually(t, tab, `!document.querySelector('[role=alert]') && document.body.textContent.includes('2026-11-23 09:00') && document.body.textContent.includes('2026-11-23 10:00')`, "adjacent booking did not save after conflict")
}
