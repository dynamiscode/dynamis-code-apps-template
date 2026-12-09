//go:build browser

package browsertest

import (
	"context"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func TestClientSearchLoadingFailureAndRecovery(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/clients")
	waitVisible(t, tab, ".list-view-table tbody tr")
	click(t, tab, "#list-view-menu > summary")
	if !eval[bool](t, tab, `document.querySelector('.list-views-save').open`) {
		click(t, tab, ".list-views-save > summary")
	}
	fill(t, tab, "#list-view-save-name", "Unfinished view")

	held := make(chan struct{}, 1)
	release := make(chan struct{})
	failed := make(chan error, 1)
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*part=results*", RequestStage: fetch.RequestStageRequest}}})
	if err := chromedp.Listen(tab, func(event any) {
		paused, ok := event.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			held <- struct{}{}
			<-release
			_, err := chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
			failed <- err
		}()
	}); err != nil {
		t.Fatal(err)
	}

	fill(t, tab, "#list-search", "Picker client 0")
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("search request was not held")
	}
	eventually(t, tab, `getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'visible'`, "pending search did not show loading")
	if !eval[bool](t, tab, `document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1') && document.querySelector('#list-view-save-name')?.value === 'Unfinished view'`) {
		t.Fatal("pending search lost previous results or the view draft")
	}
	close(release)
	released = true
	select {
	case err := <-failed:
		if err != nil {
			t.Fatalf("fail search request: %v", err)
		}
	case <-time.After(actionWait):
		t.Fatal("held search request did not fail")
	}
	eventually(t, tab, `(() => { const status = document.querySelector('.list-search-status'); return !status.hidden && status.textContent.trim().length > 0 && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden'; })()`, "failed search did not show an error and stop loading")
	if !eval[bool](t, tab, `document.querySelector('#list-search').value === 'Picker client 0' && document.querySelector('#list-view-save-name')?.value === 'Unfinished view' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1')`) {
		t.Fatal("failed search lost its query, view draft, or previous results")
	}

	call(t, tab, fetch.Disable, cdp.Empty{})
	eval[any](t, tab, `window.__listDraftPrompted = false; window.confirm = () => { window.__listDraftPrompted = true; return true; }`)
	run(t, tab, chromedp.Focus("#list-search"), chromedp.KeyEvent("\r"))
	eventually(t, tab, `window.__listDraftPrompted && document.querySelector('.list-search-status').hidden && document.querySelector('#list-search').value === 'Picker client 0' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1') && new URLSearchParams(location.search).get('q') === 'Picker client 0'`, "retry did not confirm the draft and show successful filtered results")
}
