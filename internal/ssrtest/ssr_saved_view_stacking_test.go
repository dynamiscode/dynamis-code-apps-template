//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

func TestSSRSavedViewFitsNarrowViewport(t *testing.T) {
	for _, app := range []string{"root", "generated-full"} {
		t.Run(app, func(t *testing.T) {
			_, caFile := workspaceSMTP(t)
			origin, workspace := startSSRWorkspaceApp(t, app, caFile)
			tab := newFixture(t, fixtureNone).newTab(t, 320, 800, "")
			run(t, tab, chromedp.Navigate(origin+"/login"))
			waitVisible(t, tab, "#email")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			run(t, tab, chromedp.Click(`form:has(#email) button[type="submit"]`))
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
			clientURL := origin + fmt.Sprintf("/workspaces/%d/clients", workspace)
			if app == "root" {
				releaseScripts := make(chan struct{})
				var releaseOnce sync.Once
				release := func() { releaseOnce.Do(func() { close(releaseScripts) }) }
				defer release()
				scriptPaused := make(chan struct{}, 1)
				_ = chromedp.Listen(tab, func(event any) {
					paused, ok := event.(*fetch.EventRequestPaused)
					if !ok {
						return
					}
					select {
					case scriptPaused <- struct{}{}:
					default:
					}
					go func() {
						<-releaseScripts
						_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
							return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
						})
					}()
				})
				call(t, tab, network.SetCacheDisabled, network.SetCacheDisabledParams{CacheDisabled: true})
				call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: origin + "/*", ResourceType: network.ResourceTypeScript}}})
				call(t, tab, page.Navigate, page.NavigateParams{URL: clientURL})
				waitVisible(t, tab, `.saved-views-enhanced > button`)
				select {
				case <-scriptPaused:
				case <-time.After(actionWait):
					t.Fatal("frontend script did not pause")
				}
				if !eval[bool](t, tab, `document.querySelector('.saved-views-enhanced > button').disabled`) {
					t.Fatal("saved views is available before hydration")
				}
				release()
				eventuallyWithin(t, tab, `!document.querySelector('.saved-views-enhanced > button').disabled`, "saved views did not become available", navigationWait)
				call(t, tab, fetch.Disable, cdp.Empty{})
			} else {
				navigation, cancel := context.WithTimeout(tab, 60*time.Second)
				defer cancel()
				if err := chromedp.Do(navigation, chromedp.Navigate(clientURL)); err != nil {
					t.Fatalf("navigate to clients: %v", err)
				}
			}

			trigger := `.saved-views-enhanced > button`
			panel := `#list-view-panel`
			columns := `button[aria-controls="list-view-columns"]`
			columnRows := `#list-view-columns li`
			if app == "generated-full" {
				trigger = `.saved-views-enhanced > summary`
				panel = `.saved-views-enhanced > div`
				columns = `.saved-views-enhanced details > summary`
				columnRows = `.saved-views-enhanced details ul > li`
			}
			waitVisible(t, tab, trigger)
			eventually(t, tab, fmt.Sprintf(`document.querySelector(%s).getAttribute('aria-label') === 'Saved views'`, jsString(trigger)), "saved views trigger not ready")
			eval[any](t, tab, fmt.Sprintf(`document.querySelector(%s).scrollIntoView({block: 'center'})`, jsString(trigger)))
			if app == "root" {
				eventuallyWithin(t, tab, fmt.Sprintf(`!document.querySelector(%s).disabled`, jsString(trigger)), "saved views did not become available", navigationWait)
			}
			click(t, tab, trigger)
			waitVisible(t, tab, panel)
			if !eval[bool](t, tab, fmt.Sprintf(`(() => {
				const r = document.querySelector(%s).getBoundingClientRect();
				return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight;
			})()`, jsString(panel))) {
				t.Fatal("saved views panel extends outside the 320px viewport")
			}
			click(t, tab, columns)
			waitVisible(t, tab, columnRows)
			index := eval[int](t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll(%s)).findIndex(row => row.querySelector('input[type="checkbox"]')?.checked) + 1`, jsString(columnRows)))
			if index == 0 {
				t.Fatal("no columns initially visible")
			}
			checkbox := fmt.Sprintf(`%s:nth-child(%d) input[type="checkbox"]`, columnRows, index)
			if !eval[bool](t, tab, fmt.Sprintf(`(() => {
				const input = document.querySelector(%s);
				input.scrollIntoView({block: 'nearest'});
				const r = input.getBoundingClientRect();
				return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight &&
					document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2) === input;
			})()`, jsString(checkbox))) {
				t.Fatal("column checkbox is outside the viewport or obscured")
			}
			click(t, tab, checkbox)
			eventually(t, tab, fmt.Sprintf(`!document.querySelector(%s).checked`, jsString(checkbox)), "column visibility did not change")
			run(t, tab, chromedp.Reload())
			waitVisible(t, tab, trigger)
			if app == "root" {
				eventuallyWithin(t, tab, fmt.Sprintf(`!document.querySelector(%s).disabled`, jsString(trigger)), "saved views did not become available", navigationWait)
			}
			click(t, tab, trigger)
			waitVisible(t, tab, panel)
			click(t, tab, columns)
			waitVisible(t, tab, checkbox)
			eventually(t, tab, fmt.Sprintf(`!document.querySelector(%s).checked`, jsString(checkbox)), "column visibility did not persist")
		})
	}
}

func TestSSRSavedViewAboveStickyHeader(t *testing.T) {
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, name := range []string{"Page one", "Other"} {
		if _, err := db.Exec(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`, workspace, name, now, now); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	tab := newFixture(t, fixtureNone).newTab(t, 1280, 800, "")
	run(t, tab, chromedp.Navigate(origin+"/login"))
	waitVisible(t, tab, "#email")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	run(t, tab, chromedp.Click(`form:has(#email) button[type="submit"]`))
	eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
	path := fmt.Sprintf("/workspaces/%d/clients", workspace)
	params := url.Values{"sort": {"displayName"}, "order": {"asc"}, "filter": {`["displayName:contains:Page"]`}}
	navigation, cancel := context.WithTimeout(tab, 45*time.Second)
	defer cancel()
	if err := chromedp.Do(navigation, chromedp.Navigate(origin+path+"?"+params.Encode())); err != nil {
		t.Fatalf("navigate to clients: %v", err)
	}
	waitVisible(t, tab, `button[aria-label="Saved views"]`)
	eventuallyWithin(t, tab, `!document.querySelector('button[aria-label="Saved views"]').disabled`, "saved views did not become available", navigationWait)
	click(t, tab, `button[aria-label="Saved views"]`)
	waitVisible(t, tab, `#list-view-panel input[name="view_name"]`)
	for _, name := range []string{"First view", "Filtered view"} {
		fill(t, tab, `#list-view-panel input[name="view_name"]`, name)
		click(t, tab, `#list-view-panel form:has(input[name="view_name"]) button[type="submit"]`)
		eventually(t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('#list-view-panel button')).some(b => b.textContent.includes(%s))`, jsString(name)), "view was not saved")
	}
	run(t, tab, chromedp.Navigate(origin+path+"?all=1"))
	waitVisible(t, tab, `button[aria-label="Saved views"]`)
	eventuallyWithin(t, tab, `!document.querySelector('button[aria-label="Saved views"]').disabled`, "saved views did not become available", navigationWait)
	click(t, tab, `button[aria-label="Saved views"]`)
	eventually(t, tab, `Array.from(document.querySelectorAll('#list-view-panel button')).some(b => b.textContent.trim() === 'Filtered view')`, "saved view not shown")
	point := eval[struct{ X, Y float64 }](t, tab, `(() => {
		const button = Array.from(document.querySelectorAll('#list-view-panel button')).find(b => b.textContent.trim() === 'Filtered view');
		button.scrollIntoView({block: 'nearest'});
		const r = button.getBoundingClientRect();
		return {X: r.x + r.width / 2, Y: r.y + r.height / 2};
	})()`)
	if !eval[bool](t, tab, fmt.Sprintf(`(() => { const el = document.elementFromPoint(%f, %f); return !!el && !!el.closest('button') && el.closest('button').textContent.trim() === 'Filtered view'; })()`, point.X, point.Y)) {
		t.Fatal("saved view button is obscured")
	}
	run(t, tab, chromedp.MouseClickXY(point.X, point.Y))
	eventually(t, tab, `(() => { const p = new URLSearchParams(location.search); return p.get('sort') === 'displayName' && p.get('order') === 'asc' && p.get('filter') === '["displayName:contains:Page"]'; })()`, "saved filter and sort were not restored")
	eventually(t, tab, `document.body.textContent.includes('Page one') && !document.body.textContent.includes('Other')`, "saved filter did not restore matching results")
}
