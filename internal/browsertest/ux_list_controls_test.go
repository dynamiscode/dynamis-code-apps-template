//go:build browser

package browsertest

import (
	"context"
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestClientViewsMenuKeyboardDismissal(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/clients")
	waitVisible(t, tab, "#list-view-menu > summary")
	run(t, tab, chromedp.Focus("#list-view-menu > summary"), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('#list-view-menu').open`, "keyboard did not open views menu")
	run(t, tab, chromedp.KeyEvent(kb.Tab))
	if !eval[bool](t, tab, `document.activeElement.matches('#list-view-menu .list-view-option')`) {
		t.Fatal("Tab did not reach the saved-view option")
	}
	run(t, tab, chromedp.KeyEvent(kb.Escape))
	eventually(t, tab, `!document.querySelector('#list-view-menu').open`, "Escape did not close views menu")
}

func TestClientFailedSearchRetainsDirtyViewDraft(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/clients")
	click(t, tab, "#list-view-menu > summary")
	if !eval[bool](t, tab, `document.querySelector('.list-views-save').open`) {
		click(t, tab, ".list-views-save > summary")
	}
	fill(t, tab, "#list-view-save-name", "Unfinished view")
	eval[any](t, tab, `window.__draftPrompted = false; window.confirm = () => { window.__draftPrompted = true; return false; }`)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*part=results*", RequestStage: fetch.RequestStageRequest}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
		}()
	})
	fill(t, tab, "#list-search", "no matching client")
	eventually(t, tab, `!document.querySelector('.list-search-status').hidden`, "failed search did not show an error")
	if !eval[bool](t, tab, `document.querySelector('#list-view-save-name')?.value === 'Unfinished view' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`) {
		t.Fatal("failed search lost the view draft or previous results")
	}
	call(t, tab, fetch.Disable, cdp.Empty{})
	run(t, tab, chromedp.Focus("#list-search"), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `window.__draftPrompted`, "retry did not warn about the retained draft")
	if !eval[bool](t, tab, `document.querySelector('#list-view-save-name')?.value === 'Unfinished view' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`) {
		t.Fatal("canceling retry lost the draft or previous results")
	}
}

func TestClientReaderListHidesWriteControls(t *testing.T) {
	owner, workspace := pendingEngagementFixture(t, 0)
	fixture := owner.Value(fixtureContextKey{}).(*browserFixture)
	navigate(t, owner, workspace+"/clients")
	waitVisible(t, owner, ".list-view-table tbody tr")
	if !eval[bool](t, owner, `!!document.querySelector('[data-client-create]') && !!document.querySelector('.list-view-table tbody .list-actions-cell details')`) {
		t.Fatal("owner client create or row actions missing")
	}
	reader := fixture.newTab(t, 1280, 900, "")
	signInAs(t, reader, "board-reader@example.com", fixturePassword)
	navigate(t, reader, workspace+"/clients")
	eventually(t, reader, `document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`, "reader could not see clients")
	if eval[bool](t, reader, `!!document.querySelector('[data-client-create], .list-view-table tbody .list-actions-cell form')`) {
		t.Fatal("reader received client create or row write controls")
	}
	if !eval[bool](t, reader, `!!document.querySelector('#list-search') && !!document.querySelector('#list-view-menu > summary') && !!document.querySelector('.list-view-table tbody .list-actions-cell a')`) {
		t.Fatal("reader lost list search, views, or the open action")
	}
}
