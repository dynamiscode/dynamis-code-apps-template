//go:build browser

package browsertest

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

func TestClientSearchAbortKeepsLatestResultsAndRecovers(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/clients")
	waitVisible(t, tab, ".list-view-table tbody tr")
	eval[any](t, tab, `window.__searchAborted = false; document.addEventListener('htmx:finally:request', event => {
		if (event.detail?.ctx?.sourceElement?.matches('.list-search') && event.detail?.ctx?.request?.signal?.aborted) window.__searchAborted = true;
	})`)

	held := make(chan struct{}, 1)
	release := make(chan struct{})
	continued := make(chan struct{}, 1)
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*part=results*", RequestStage: fetch.RequestStageResponse}}})
	if err := chromedp.Listen(tab, func(event any) {
		paused, ok := event.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			requestURL, err := url.Parse(paused.Request.URL)
			isOldSearch := err == nil && requestURL.Query().Get("q") == "Picker client 0"
			if isOldSearch {
				held <- struct{}{}
				<-release
			}
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
			if isOldSearch {
				continued <- struct{}{}
			}
		}()
	}); err != nil {
		t.Fatal(err)
	}

	fill(t, tab, "#list-search", "Picker client 0")
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("first search response was not held")
	}
	eventually(t, tab, `getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'visible'`, "pending search did not show loading")
	fill(t, tab, "#list-search", "Picker client 1")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'Picker client 1' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`, "newer search did not show its results")
	close(release)
	released = true
	select {
	case <-continued:
	case <-time.After(actionWait):
		t.Fatal("first search response was not released")
	}
	eventually(t, tab, `window.__searchAborted && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden'`, "superseded search did not abort and clear loading")
	if !eval[bool](t, tab, `document.querySelector('#list-search').value === 'Picker client 1' && new URLSearchParams(location.search).get('q') === 'Picker client 1' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0') && document.querySelector('.list-search-status').hidden && !document.querySelector('.toasts .alert-error')`) {
		t.Fatal("canceled search replaced newer results or showed an error")
	}

	fill(t, tab, "#list-search", "Picker client 2")
	eventually(t, tab, `document.querySelector('#list-search').value === 'Picker client 2' && new URLSearchParams(location.search).get('q') === 'Picker client 2' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 2') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1') && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden' && document.querySelector('.list-search-status').hidden`, "search did not recover after cancellation")
}
