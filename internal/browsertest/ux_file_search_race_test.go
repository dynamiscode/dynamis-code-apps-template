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

func TestFileSearchRaceKeepsLatestResultsAndUploadSelection(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	for _, name := range []string{"race-first.txt", "race-latest.txt"} {
		run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, name, []byte("uploaded file"))}))
		click(t, tab, `.file-upload-form button[type="submit"]`)
		waitVisible(t, tab, "[data-upload-ack]")
		click(t, tab, "[data-upload-ack]")
		eventuallyWithin(t, tab, visibleDownloadExpr(name), "uploaded file was not listed", 15*time.Second)
	}
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "pending-draft.txt", []byte("unsent draft"))}))
	eval[any](t, tab, `window.__fileSearchAborted = false; document.addEventListener('htmx:finally:request', event => {
		if (event.detail?.ctx?.sourceElement?.matches('.list-search') && event.detail?.ctx?.request?.signal?.aborted) window.__fileSearchAborted = true;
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
			isFirst := err == nil && requestURL.Path == workspace+"/files" && requestURL.Query().Get("q") == "race-first"
			if isFirst {
				held <- struct{}{}
				<-release
			}
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
			if isFirst {
				continued <- struct{}{}
			}
		}()
	}); err != nil {
		t.Fatal(err)
	}

	fill(t, tab, "#list-search", "race-first")
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("first file search response was not held")
	}
	eventually(t, tab, `getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'visible'`, "pending file search did not show loading")
	fill(t, tab, "#list-search", "race-latest")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'race-latest' && `+visibleDownloadExpr("race-latest.txt")+` && !`+visibleDownloadExpr("race-first.txt"), "latest file search did not show its results")
	close(release)
	released = true
	select {
	case <-continued:
	case <-time.After(actionWait):
		t.Fatal("first file search response was not released")
	}
	eventually(t, tab, `window.__fileSearchAborted && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden'`, "superseded file search did not abort and clear loading")
	if !eval[bool](t, tab, `(() => {
		const input = document.querySelector('#file-upload');
		return document.querySelector('#list-search').value === 'race-latest' &&
			new URLSearchParams(location.search).get('q') === 'race-latest' &&
			`+visibleDownloadExpr("race-latest.txt")+` && !`+visibleDownloadExpr("race-first.txt")+` &&
			input.files.length === 1 && input.files[0].name === 'pending-draft.txt' && input.files[0].size === 12 &&
			document.querySelector('.list-search-status').hidden && !document.querySelector('.toasts .alert-error');
	})()`) {
		t.Fatal("stale file search replaced the latest result, lost the upload selection, or showed an error")
	}
}
