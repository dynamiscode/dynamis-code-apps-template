//go:build browser

package browsertest

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func lazyHistoryFixture(t *testing.T, tab context.Context) string {
	fixture := tab.Value(fixtureContextKey{}).(*browserFixture)
	t.Helper()
	workspace := fixture.openIsolatedFiles(t, tab)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: fixture.appDBFile, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	workspaceID, err := identity.ParseWorkspaceID(strings.TrimPrefix(workspace, "/workspaces/"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := db.Exec(`INSERT INTO audit_events (event_type, actor_user_id, auth_method, workspace_id, target_type, action, outcome, metadata, created_at) SELECT ?, user_id, ?, workspace_id, ?, ?, ?, ?, ? FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, "history.fixture.updated", "local", "history-fixture-target", "update", "success", "{}", time.Now().UTC().Format(time.RFC3339Nano), workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		t.Fatalf("seed audit event: inserted %d rows: %v", count, err)
	}
	return workspace
}

func TestLazyHistoryFailureAndRetryPreserveContent(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := lazyHistoryFixture(t, tab)
	held := make(chan struct{}, 1)
	release := make(chan struct{})
	failed := make(chan error, 1)
	defer close(release)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/settings/audit?part=table", RequestStage: fetch.RequestStageRequest}}})
	if err := chromedp.Listen(tab, func(event any) {
		paused, ok := event.(*fetch.EventRequestPaused)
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
			_, err := chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
			failed <- err
		}()
	}); err != nil {
		t.Fatal(err)
	}
	navigate(t, tab, workspace+"/settings/audit")
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("audit request was not held")
	}
	eventually(t, tab, `(() => { const box = document.querySelector('#audit-table'), status = box?.querySelector('[role="status"]'), fallback = box?.querySelector('a[href*="all=1"]'); return !!(box?.getAttribute('aria-busy') === 'true' && status?.getClientRects().length > 0 && status.textContent.trim() && fallback?.getClientRects().length > 0 && document.querySelector('h1')?.innerText.trim() && document.querySelector('.settings-intro')?.innerText.trim()); })()`, "pending audit lost its status, page context, or fallback")
	loading := eval[string](t, tab, `document.querySelector('#audit-table [role="status"]').innerText.trim()`)
	release <- struct{}{}
	select {
	case err := <-failed:
		if err != nil {
			t.Fatalf("fail audit request: %v", err)
		}
	case <-time.After(actionWait):
		t.Fatal("audit request did not fail")
	}
	eventually(t, tab, `(() => { const box = document.querySelector('#audit-table'), status = box?.querySelector('[role="status"]'), retry = box?.querySelector('button.lazy-retry'), fallback = box?.querySelector('a[href*="all=1"]'); return !!(box && box.getAttribute('aria-busy') !== 'true' && status?.getClientRects().length > 0 && status.innerText.trim() && retry?.getClientRects().length > 0 && fallback?.getClientRects().length > 0 && document.querySelector('h1')?.innerText.trim() && document.querySelector('.settings-intro')?.innerText.trim()); })()`, "failed audit lost its accessible status, retry, fallback, or page context")
	if eval[string](t, tab, `document.querySelector('#audit-table [role="status"]').innerText.trim()`) == loading {
		t.Fatal("failed audit still announces loading")
	}
	call(t, tab, fetch.Disable, cdp.Empty{})
	click(t, tab, "#audit-table .lazy-retry")
	eventually(t, tab, `(() => { const box = document.querySelector('#audit-table'), row = [...(box?.querySelectorAll('tbody tr') || [])].find(r => r.innerText.includes('history.fixture.updated')); return !!(row?.innerText.includes('history-fixture-target') && !box.querySelector('.lazy-retry') && box.getAttribute('aria-busy') !== 'true' && document.querySelector('h1')?.innerText.trim()); })()`, "audit retry did not restore the real history row")
}

func TestLazyHistoryFallbackWithoutJavaScriptShowsHistory(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := lazyHistoryFixture(t, tab)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/settings/audit")
	if !eval[bool](t, tab, `(() => { const box = document.querySelector('#audit-table'), status = box?.querySelector('[role="status"]'), fallback = box?.querySelector('a[href*="all=1"]'); return !!(fallback?.getClientRects().length > 0 && (!status || status.getClientRects().length === 0) && document.querySelector('h1')?.innerText.trim() && document.querySelector('.settings-intro')?.innerText.trim()); })()`) {
		t.Fatal("no-JavaScript audit lost its fallback or page context, or showed a permanent loading status")
	}
	click(t, tab, `#audit-table a[href*="all=1"]`)
	eventually(t, tab, `(() => { const box = document.querySelector('#audit-table'), row = [...(box?.querySelectorAll('tbody tr') || [])].find(r => r.innerText.includes('history.fixture.updated')); return !!(new URLSearchParams(location.search).get('all') === '1' && row?.innerText.includes('history-fixture-target') && document.querySelector('h1')?.innerText.trim()); })()`, "no-JavaScript fallback did not show the real history row")
}
