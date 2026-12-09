//go:build browser

package browsertest

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

func TestUXListLoadingPreservesLayoutReducedMotion(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/clients")
	waitVisible(t, tab, ".list-view-table tbody tr")
	if !eval[bool](t, tab, `matchMedia('(prefers-reduced-motion: reduce)').matches && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden'`) {
		t.Fatal("reduced motion or idle loading indicator not set")
	}

	// Compare the reserved indicator and surrounding controls, not the height of changing results.
	type geometry struct {
		Input     [4]float64 `json:"input"`
		Indicator [4]float64 `json:"indicator"`
		ResultsY  float64    `json:"resultsY"`
	}
	measure := func() geometry {
		return eval[geometry](t, tab, `(() => {
			const rect = selector => { const r = document.querySelector(selector).getBoundingClientRect(); return [r.x, r.y, r.width, r.height]; };
			return {input: rect('#list-search'), indicator: rect('#list-search-loading'), resultsY: document.querySelector('#list-results').getBoundingClientRect().y};
		})()`)
	}
	idle := measure()
	if idle.Indicator[2] <= 0 || idle.Indicator[3] <= 0 {
		t.Fatal("idle indicator does not reserve space")
	}

	held := make(chan struct{}, 1)
	release := make(chan struct{})
	continued := make(chan error, 1)
	defer close(release)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*part=results*", RequestStage: fetch.RequestStageRequest}}})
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
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
			continued <- err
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
	eventually(t, tab, `(() => { const e = document.querySelector('#list-search-loading'); return getComputedStyle(e).visibility === 'visible' && e.getClientRects().length > 0 && e.textContent.trim() && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1'); })()`, "pending search did not show loading with previous results")
	pending := measure()
	release <- struct{}{}
	select {
	case err := <-continued:
		if err != nil {
			t.Fatalf("continue search request: %v", err)
		}
	case <-time.After(actionWait):
		t.Fatal("search request did not continue")
	}
	eventually(t, tab, `document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1') && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden'`, "search did not show filtered results and stop loading")
	loaded := measure()

	for _, state := range []struct {
		name string
		got  geometry
	}{{"pending", pending}, {"loaded", loaded}} {
		for i := range idle.Input {
			if math.Abs(state.got.Input[i]-idle.Input[i]) > 0.5 || math.Abs(state.got.Indicator[i]-idle.Indicator[i]) > 0.5 {
				t.Errorf("%s search controls shifted: idle=%+v got=%+v", state.name, idle, state.got)
				break
			}
		}
		if math.Abs(state.got.ResultsY-idle.ResultsY) > 0.5 {
			t.Errorf("%s results top shifted: idle=%v got=%v", state.name, idle.ResultsY, state.got.ResultsY)
		}
	}
}
