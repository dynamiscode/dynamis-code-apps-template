//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestEngagementFilterHistoryAndShareableURL(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t, 1)
	navigate(t, tab, workspace+"/engagements")
	fill(t, tab, "#engagement-search", "History")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'History' && document.querySelector('.list-view-table tbody')?.textContent.includes('History engagement') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Board item 00')`, "search did not filter engagement rows")

	click(t, tab, `.list-toolbar details:has(#engagement-stage-filter) > summary`)
	stage := eval[string](t, tab, `[...document.querySelector('#engagement-stage-filter').options].find(option => option.textContent.trim() === 'Open').value`)
	selectByLabelID(t, tab, "engagement-stage-filter", stage)
	selectByLabelID(t, tab, "engagement-assignee-filter", "unassigned")
	click(t, tab, `.list-toolbar details:has(#engagement-stage-filter) button[type="submit"]`)
	assertFiltered := func(filtered bool) {
		t.Helper()
		eventually(t, tab, fmt.Sprintf(`(() => {
			const params = new URLSearchParams(location.search);
			const rows = document.querySelector('.list-view-table tbody')?.textContent || '';
			return params.get('q') === 'History' &&
				(%t ? params.get('stage') === %s && params.get('assignee') === 'unassigned' : !params.get('stage') && !params.get('assignee')) &&
				document.querySelector('#engagement-search')?.value === 'History' &&
				rows.includes('History engagement') && !rows.includes('Board item 00') &&
				(document.querySelectorAll('.list-filter-chip').length === 2) === %t;
		})()`, filtered, jsString(stage), filtered), "history did not restore engagement filters, search, and results")
	}
	assertFiltered(true)
	shareURL := eval[string](t, tab, `location.pathname + location.search`)
	eval[any](t, tab, `history.back()`)
	assertFiltered(false)
	eval[any](t, tab, `history.forward()`)
	assertFiltered(true)

	peer := newPeer(t, tab)
	navigate(t, peer, shareURL)
	eventually(t, peer, fmt.Sprintf(`(() => {
		const params = new URLSearchParams(location.search);
		const rows = document.querySelector('.list-view-table tbody')?.textContent || '';
		return params.get('q') === 'History' && params.get('stage') === %s && params.get('assignee') === 'unassigned' &&
			document.querySelector('#engagement-search')?.value === 'History' &&
			document.querySelectorAll('.list-filter-chip').length === 2 &&
			rows.includes('History engagement') && !rows.includes('Board item 00');
	})()`, jsString(stage)), "shared URL did not restore engagement filters and results")
}

func TestEngagementSearchKeepsNewerDraftWhileRequestPending(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t, 1)
	navigate(t, tab, workspace+"/engagements")
	eval[any](t, tab, `window.__engagementSearchEvents = [];
		for (const name of ['htmx:before:request', 'htmx:before:swap', 'htmx:after:swap']) {
			document.addEventListener(name, () => {
				window.__engagementSearchEvents.push({
					event: name,
					query: new URLSearchParams(location.search).get('q'),
					draft: document.querySelector('#engagement-search')?.value
				});
			});
		}`)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("search events: %s", eval[string](t, tab, `JSON.stringify(window.__engagementSearchEvents)`))
		}
	})
	held := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/engagements?*", RequestStage: fetch.RequestStageResponse}}})
	if err := chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			requestURL, err := url.Parse(paused.Request.URL)
			if err == nil && requestURL.Query().Get("q") == "History" {
				held <- struct{}{}
				select {
				case <-release:
				case <-tab.Done():
					return
				}
			}
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
		}()
	}); err != nil {
		t.Fatal(err)
	}
	fill(t, tab, "#engagement-search", "History")
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("search response was not held")
	}
	run(t, tab, chromedp.Focus("#engagement-search"), chromedp.KeyEvent(kb.End), chromedp.KeyEvent(" engagement"))
	if !eval[bool](t, tab, `document.querySelector('#engagement-search')?.value === 'History engagement'`) {
		t.Fatal("new search draft was not entered")
	}
	release <- struct{}{}
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'History engagement' && document.querySelector('#engagement-search')?.value === 'History engagement' && document.querySelector('.list-view-table tbody')?.textContent.includes('History engagement') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Board item 00')`, "pending search replaced the newer draft or its results")
	call(t, tab, fetch.Disable, cdp.Empty{})
	run(t, tab, chromedp.Focus("#engagement-search"), chromedp.KeyEvent(kb.End+strings.Repeat(kb.Backspace, len("History engagement"))))
	eventually(t, tab, `(() => {
		const rows = document.querySelector('.list-view-table tbody')?.textContent || '';
		return !new URLSearchParams(location.search).get('q') &&
			document.querySelector('#engagement-search')?.value === '' &&
			rows.includes('History engagement') && rows.includes('Board item 00');
	})()`, "clearing search did not restore all engagement rows")
}
