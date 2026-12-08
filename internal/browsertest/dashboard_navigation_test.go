//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

type dashboardResponseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *dashboardResponseRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func TestDashboardPageNavigation(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "dashboard.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Navigation workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := engagement.NewService(db, config.SQLite, auth)
	for i := 1; i <= 21; i++ {
		if _, err := service.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: fmt.Sprintf("Navigation stage %02d", i), Kind: "open"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableEngagement(service)
	var failure atomic.Int32
	var delay atomic.Bool
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	type requestRecord struct {
		path, fragment, boosted, validator string
		status                             int
	}
	requests := make(chan requestRecord, 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded := &dashboardResponseRecorder{ResponseWriter: w, status: http.StatusOK}
		w = recorded
		if r.Header.Get("X-Dashboard-Fragment") == "1" {
			defer func() {
				select {
				case requests <- requestRecord{r.URL.RequestURI(), r.Header.Get("X-Dashboard-Fragment"), r.Header.Get("HX-Request"), r.Header.Get("If-None-Match"), recorded.status}:
				default:
				}
			}()
		}
		if r.URL.Path == "/workspaces/"+owner.WorkspaceID.String() && r.URL.Query().Get("page") == "2" && r.Header.Get("HX-Request") == "true" && delay.Swap(false) {
			started <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		if r.URL.Path == "/workspaces/"+owner.WorkspaceID.String() && r.URL.Query().Get("page") == "2" && failure.Load() != 0 {
			if failure.Load() == http.StatusFound {
				http.Redirect(w, r, "/account", http.StatusFound)
				return
			}
			http.Error(w, "navigation denied", int(failure.Load()))
			return
		}
		handler.Routes().ServeHTTP(w, r)
	}))
	defer server.Close()

	fixture.baseURL = server.URL
	path := "/workspaces/" + owner.WorkspaceID.String()
	hoverNext := func(tab context.Context) {
		t.Helper()
		const selector = `a[data-dashboard-page][rel="next"]`
		run(t, tab, chromedp.ScrollIntoView(selector))
		point := eval[[]float64](t, tab, `(() => { const r = document.querySelector('a[data-dashboard-page][rel="next"]').getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`)
		call(t, tab, input.DispatchMouseEvent, input.DispatchMouseEventParams{Type: input.DispatchMouseEventTypeMouseMoved, X: 1, Y: 1})
		call(t, tab, input.DispatchMouseEvent, input.DispatchMouseEventParams{Type: input.DispatchMouseEventTypeMouseMoved, X: point[0], Y: point[1]})
	}

	t.Run("intent_warms_and_click_revalidates", func(t *testing.T) {
		tab := fixture.newTab(t, 1024, 800, "")
		signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
		navigate(t, tab, path)
		waitVisible(t, tab, `a[data-dashboard-page][rel="next"]`)
		hoverNext(tab)
		select {
		case got := <-requests:
			if got.path != path+"?page=2" || got.fragment != "1" || got.boosted != "" {
				t.Fatalf("unexpected intent request: %+v", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("intent did not warm the next page")
		}
		eventually(t, tab, `performance.getEntriesByType('resource').some(e => e.name.endsWith('?page=2') && e.initiatorType === 'fetch' && e.responseEnd > 0)`, "warm request did not finish")
		if got := eval[string](t, tab, `location.search`); got != "" {
			t.Fatalf("intent navigated to %q", got)
		}
		if _, err := db.ExecContext(ctx, `UPDATE engagement_stages SET name = ? WHERE workspace_id = ? AND name = ?`, "Updated stage 21", owner.WorkspaceID, "Navigation stage 21"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.ExecContext(ctx, `UPDATE engagement_stages SET name = ? WHERE workspace_id = ? AND name = ?`, "Navigation stage 21", owner.WorkspaceID, "Updated stage 21"); err != nil {
				t.Error(err)
			}
		}()
		click(t, tab, `a[data-dashboard-page][rel="next"]`)
		deadline := time.After(5 * time.Second)
		for {
			select {
			case got := <-requests:
				if got.boosted == "true" {
					if got.path != path+"?page=2" || got.validator == "" {
						t.Fatalf("click did not revalidate warmed page: %+v", got)
					}
					goto revalidated
				}
			case <-deadline:
				t.Fatal("click did not reach the server")
			}
		}
	revalidated:
		eventually(t, tab, `new URLSearchParams(location.search).get('page') === '2' && document.querySelector('#main')?.textContent.includes('Updated stage 21') && !document.querySelector('#main')?.textContent.includes('Navigation stage 21')`, "click showed stale page data")
	})

	t.Run("unchanged_preload_revalidates_with_304", func(t *testing.T) {
		tab := fixture.newTab(t, 1024, 800, "")
		signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
		navigate(t, tab, path)
		waitVisible(t, tab, `a[data-dashboard-page][rel="next"]`)
		hoverNext(tab)
		eventually(t, tab, `performance.getEntriesByType('resource').some(e => e.name.endsWith('?page=2') && e.initiatorType === 'fetch' && e.responseEnd > 0)`, "warm request did not finish")
		click(t, tab, `a[data-dashboard-page][rel="next"]`)
		deadline := time.After(5 * time.Second)
		for {
			select {
			case got := <-requests:
				if got.path == path+"?page=2" && got.boosted == "true" {
					if got.validator == "" || got.status != http.StatusNotModified {
						t.Fatalf("unchanged fragment did not revalidate: status=%d validator-present=%t", got.status, got.validator != "")
					}
					eventually(t, tab, `new URLSearchParams(location.search).get('page') === '2' && document.querySelector('#main')?.textContent.includes('Navigation stage 21')`, "validated cached page did not appear")
					return
				}
			case <-deadline:
				t.Fatal("click did not reach the server")
			}
		}
	})

	t.Run("revoked_session_cannot_use_preload", func(t *testing.T) {
		tab := fixture.newTab(t, 1024, 800, "")
		signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
		navigate(t, tab, path)
		waitVisible(t, tab, `a[data-dashboard-page][rel="next"]`)
		hoverNext(tab)
		eventually(t, tab, `performance.getEntriesByType('resource').some(e => e.name.endsWith('?page=2') && e.initiatorType === 'fetch' && e.responseEnd > 0)`, "warm request did not finish")
		if _, err := db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, time.Now().UTC().Format(time.RFC3339), owner.UserID); err != nil {
			t.Fatal(err)
		}
		click(t, tab, `a[data-dashboard-page][rel="next"]`)
		eventually(t, tab, `location.pathname === '/login'`, "revoked session displayed the cached dashboard")
	})

	t.Run("javascript_history_focus_and_errors", func(t *testing.T) {
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		tab := fixture.newTab(t, 1024, 800, "")
		signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
		navigate(t, tab, path)
		waitVisible(t, tab, `a[data-dashboard-page][rel="next"]`)
		title := eval[string](t, tab, `document.title`)
		eval[any](t, tab, `document.querySelector('#app-drawer-content').navigationSentinel = 42`)
		delay.Store(true)
		click(t, tab, `a[data-dashboard-page][rel="next"]`)
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("boosted navigation did not reach the server")
		}
		eventually(t, tab, `getComputedStyle(document.querySelector('#dashboard-page-loading')).visibility === 'visible'`, "navigation loading indicator did not appear")
		close(release)
		eventually(t, tab, `new URLSearchParams(location.search).get('page') === '2' && document.querySelector('#main')?.textContent.includes('Navigation stage 21')`, "next page did not load")
		if got := eval[string](t, tab, `document.title`); got != title {
			t.Fatalf("title changed: %q", got)
		}
		eventually(t, tab, `document.activeElement === document.querySelector('#main h1') && document.querySelector('#app-drawer-content').navigationSentinel === 42`, "navigation lost focus or replaced the shell")
		run(t, tab, chromedp.NavigateBack())
		eventually(t, tab, `location.search === '' && document.querySelector('#main')?.textContent.includes('Navigation stage 01')`, "back did not restore the first page")
		run(t, tab, chromedp.NavigateForward())
		eventually(t, tab, `new URLSearchParams(location.search).get('page') === '2' && document.querySelector('#main')?.textContent.includes('Navigation stage 21')`, "forward did not restore the second page")
		for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
			failure.Store(0)
			navigate(t, tab, path)
			waitVisible(t, tab, `a[data-dashboard-page][rel="next"]`)
			failure.Store(int32(status))
			click(t, tab, `a[data-dashboard-page][rel="next"]`)
			eventually(t, tab, `new URLSearchParams(location.search).get('page') === '2' && document.body.textContent.includes('navigation denied')`, "failed navigation did not show the native error")
		}
		failure.Store(0)
		navigate(t, tab, path)
		waitVisible(t, tab, `a[data-dashboard-page][rel="next"]`)
		failure.Store(http.StatusFound)
		click(t, tab, `a[data-dashboard-page][rel="next"]`)
		eventually(t, tab, `location.pathname === '/account'`, "redirect did not use native navigation")
		failure.Store(0)
	})

	t.Run("without_javascript", func(t *testing.T) {
		tab := fixture.newTab(t, 1024, 800, "")
		signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
		call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
		navigate(t, tab, path)
		click(t, tab, `a[rel="next"]`)
		eventually(t, tab, `new URLSearchParams(location.search).get('page') === '2' && document.querySelector('#main')?.textContent.includes('Navigation stage 21')`, "native next page did not load")
	})
}
