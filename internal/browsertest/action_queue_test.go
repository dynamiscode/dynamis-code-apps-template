//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

func TestActionQueueFiltersAndCompletesWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	signIn(t, tab)
	workspace := openWorkspaceSettings(t, tab, "/engagement-stages")
	suffix := fmt.Sprint(time.Now().UnixNano())
	stage := "Queue stage " + suffix
	client := "Queue client " + suffix
	action := "Queue action " + suffix

	click(t, tab, "#stages details > summary")
	fill(t, tab, "#stage-name", stage)
	click(t, tab, `form:has(#stage-name) button[type=submit]`)
	eventually(t, tab, fmt.Sprintf(`document.body.textContent.includes(%s)`, jsString(stage)), "stage was not created")
	navigate(t, tab, workspace+"/clients/new")
	fill(t, tab, "#client-display-name", client)
	click(t, tab, `form:has(#client-display-name) button[type=submit]`)
	eventually(t, tab, `/\/clients\/(?!new$)[^/?]+$/.test(location.pathname)`, "client was not created")
	click(t, tab, `a[href*="/engagements/new?client="]`)
	waitVisible(t, tab, "#engagement-name")
	fill(t, tab, "#engagement-name", "Queue case "+suffix)
	selectEngagementStage(t, tab, stage)
	click(t, tab, `form:has(#engagement-name) .modal-action button[type=submit]`)
	eventually(t, tab, `/\/engagements\/(?!new$)[^/?]+$/.test(location.pathname)`, "engagement was not created")
	click(t, tab, `details:has(#engagement-next-action) > summary`)
	fill(t, tab, "#engagement-next-action", action)
	owner := eval[string](t, tab, fmt.Sprintf(`Array.from(document.querySelector('#engagement-next-action-owner').options).find(option => option.textContent.trim() === %s)?.value || ''`, jsString(fixtureOwnerEmail)))
	if owner == "" {
		t.Fatal("fixture owner unavailable for action")
	}
	selectByLabelID(t, tab, "engagement-next-action-owner", owner)
	click(t, tab, `form:has(#engagement-next-action) button[type=submit]`)
	eventually(t, tab, fmt.Sprintf(`document.querySelector('dd')?.textContent.includes(%s)`, jsString(action)), "action was not saved")

	navigate(t, tab, workspace+"/engagements/due")
	selectByLabelID(t, tab, "queue-filter", "undated")
	selectByLabelID(t, tab, "queue-owner", owner)
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	eventually(t, tab, fmt.Sprintf(`new URLSearchParams(location.search).get('filter') === 'undated' && new URLSearchParams(location.search).get('owner') === %s && [...document.querySelectorAll('section li')].some(row => row.textContent.includes(%s) && row.textContent.includes(%s))`, jsString(owner), jsString(action), jsString(client)), "filtered queue did not show the action and client")
	filteredURL := eval[string](t, tab, `location.pathname + location.search`)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: false})
	navigate(t, tab, filteredURL)
	date := `li:has(button[aria-label=` + jsString("Complete: "+action) + `]) input[type=date]`
	run(t, tab, chromedp.SetValue(date, "2031-02-03"))
	eval[any](t, tab, `document.querySelector(`+jsString(date)+`).dispatchEvent(new Event("input", {bubbles: true}))`)
	eventually(t, tab, `document.querySelector(`+jsString(date)+`).form.dataset.dirty === "true"`, "reschedule draft was not tracked")
	if !eval[bool](t, tab, `(() => { const event = new Event("beforeunload", {cancelable: true}); window.dispatchEvent(event); return event.defaultPrevented; })()`) {
		t.Fatal("leaving a reschedule draft did not warn")
	}
	dialogs := make(chan struct{}, 1)
	_ = chromedp.Listen(tab, func(event any) {
		if _, ok := event.(*page.EventJavascriptDialogOpening); !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: false})
			})
			dialogs <- struct{}{}
		}()
	})
	selectByLabelID(t, tab, "queue-filter", "today")
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	select {
	case <-dialogs:
	case <-time.After(actionWait):
		t.Fatal("queue filter did not warn about the draft")
	}
	if !eval[bool](t, tab, `document.querySelector(`+jsString(date)+`).value === "2031-02-03" && new URLSearchParams(location.search).get("filter") === "undated"`) {
		t.Fatal("canceling the filter lost the reschedule draft")
	}
	run(t, tab, chromedp.SetValue(date, ""))
	eval[any](t, tab, `document.querySelector(`+jsString(date)+`).dispatchEvent(new Event("input", {bubbles: true}))`)
	eventually(t, tab, `document.querySelector(`+jsString(date)+`).form.dataset.dirty !== "true"`, "restored date remains dirty")
	held := make(chan struct{}, 1)
	release := make(chan struct{}, 1)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/engagements/due?*", RequestStage: fetch.RequestStageResponse}}})
	_ = chromedp.Listen(tab, func(event any) {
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
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
		}()
	})
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("queue response was not held")
	}
	run(t, tab, chromedp.SetValue(date, "2031-02-03"))
	eval[any](t, tab, `document.querySelector(`+jsString(date)+`).dispatchEvent(new Event("input", {bubbles: true}))`)
	release <- struct{}{}
	select {
	case <-dialogs:
	case <-time.After(actionWait):
		t.Fatal("late reschedule draft did not prompt before replacement")
	}
	if !eval[bool](t, tab, `document.querySelector(`+jsString(date)+`).value === "2031-02-03" && new URLSearchParams(location.search).get("filter") === "undated"`) {
		t.Fatal("canceling a delayed update lost the reschedule draft")
	}
	eventually(t, tab, `document.querySelector('form:has(#queue-filter)').dataset.submitting !== "true"`, "canceled queue update did not finish")
	call(t, tab, fetch.Disable, cdp.Empty{})
	run(t, tab, chromedp.SetValue(date, ""))
	eval[any](t, tab, `document.querySelector(`+jsString(date)+`).dispatchEvent(new Event("input", {bubbles: true}))`)
	eventually(t, tab, `document.querySelector(`+jsString(date)+`).form.dataset.dirty !== "true"`, "restored date remains dirty after delayed update")
	eval[any](t, tab, `window.__queueNavigationMarker = true`)
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	eventually(t, tab, `window.__queueNavigationMarker === true && new URLSearchParams(location.search).get("filter") === "today" && document.activeElement?.id === "queue-filter"`, "queue filter did not update in place")
	selectByLabelID(t, tab, "queue-filter", "undated")
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	eventually(t, tab, fmt.Sprintf(`window.__queueNavigationMarker === true && new URLSearchParams(location.search).get("filter") === "undated" && document.body.textContent.includes(%s)`, jsString(action)), "queue filter did not restore results")
	navigate(t, tab, filteredURL+"&page=2")
	eval[any](t, tab, `window.__queueNavigationMarker = true`)
	click(t, tab, `#queue-view nav a[href*="page=1"]`)
	eventually(t, tab, fmt.Sprintf(`window.__queueNavigationMarker === true && new URLSearchParams(location.search).get("page") === "1" && document.body.textContent.includes(%s)`, jsString(action)), "queue pagination did not update in place")
	eval[any](t, tab, `history.back()`)
	eventually(t, tab, `new URLSearchParams(location.search).get("page") === "2" && document.querySelector("#queue-view") !== null`, "browser history did not restore the queue page")
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, filteredURL)
	click(t, tab, `button[aria-label=`+jsString("Complete: "+action)+`]`)
	eventually(t, tab, fmt.Sprintf(`new URLSearchParams(location.search).get('filter') === 'undated' && new URLSearchParams(location.search).get('owner') === %s && document.querySelector('#queue-filter').value === 'undated' && document.querySelector('#queue-owner').value === %s && document.body.textContent.includes('Action completed.') && ![...document.querySelectorAll('section li')].some(row => row.textContent.includes(%s))`, jsString(owner), jsString(owner), jsString(action)), "completion did not retain filters or remove the action")

	selectByLabelID(t, tab, "queue-filter", "completed")
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	eventually(t, tab, fmt.Sprintf(`new URLSearchParams(location.search).get('filter') === 'completed' && new URLSearchParams(location.search).get('owner') === %s && [...document.querySelectorAll('section li')].some(row => row.textContent.includes(%s) && row.textContent.includes(%s))`, jsString(owner), jsString(action), jsString(client)), "completed queue did not show the action with its owner filter")
}
