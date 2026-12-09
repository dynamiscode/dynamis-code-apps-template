//go:build browser

package browsertest

import (
	"context"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXEngagementCreateMoveAndQueue(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/engagements")
	run(t, tab, chromedp.Focus("[data-engagement-create]"), chromedp.KeyEvent("\r"))
	waitVisible(t, tab, "[data-engagement-dialog]:modal")
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[data-engagement-dialog]').open && document.activeElement === document.querySelector('[data-engagement-create]')`, "Escape did not cancel creation and restore focus")

	navigate(t, tab, workspace+"/engagements/new")
	fill(t, tab, "#engagement-name", "Queue workflow engagement")
	click(t, tab, "#engagement-client-picker")
	click(t, tab, `#engagement-client-results [data-client-option]`)
	eventually(t, tab, `document.querySelector('[data-selected-client]').value !== '0' && document.querySelector('[data-selected-client]').value !== ''`, "client selection was not retained")
	selectEngagementStage(t, tab, "Open")
	click(t, tab, `form:has(#engagement-name) .modal-action button[type=submit]`)
	eventually(t, tab, `/\/engagements\/(?!new$)[^/?]+$/.test(location.pathname) && document.querySelector('h1')?.textContent.includes('Queue workflow engagement')`, "engagement was not created")
	detail := eval[string](t, tab, `location.pathname`)

	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, detail)
	selectFallbackEngagementStage(t, tab, "Second")
	loaded := make(chan struct{}, 1)
	listener, stop := context.WithCancel(tab)
	defer stop()
	if err := chromedp.Listen(listener, func(event any) {
		if _, ok := event.(*page.EventLoadEventFired); ok {
			select {
			case loaded <- struct{}{}:
			default:
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `form:has(#engagement-stage) [data-confirm-select-fallback] button[type=submit]`)
	select {
	case <-loaded:
	case <-time.After(actionWait):
		t.Fatal("stage move navigation did not finish")
	}
	stop()
	navigate(t, tab, detail)
	eventually(t, tab, `document.querySelector('#engagement-stage')?.selectedOptions[0].textContent.trim() === 'Second'`, "stage move did not persist")

	click(t, tab, `details:has(#engagement-next-action) > summary`)
	fill(t, tab, "#engagement-next-action", "Call about queue workflow")
	owner := eval[string](t, tab, `Array.from(document.querySelector('#engagement-next-action-owner').options).find(option => option.textContent.trim() === `+jsString(fixtureOwnerEmail)+`)?.value || ''`)
	if owner == "" {
		t.Fatal("fixture owner unavailable for action")
	}
	selectByLabelID(t, tab, "engagement-next-action-owner", owner)
	click(t, tab, `form:has(#engagement-next-action) button[type=submit]`)
	eventually(t, tab, `document.querySelector('dd')?.textContent.includes('Call about queue workflow')`, "action was not saved")
	navigate(t, tab, workspace+"/engagements/due")
	selectByLabelID(t, tab, "queue-filter", "undated")
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	eventually(t, tab, `document.querySelector('button[aria-label="Complete: Call about queue workflow"]') !== null`, "action was missing from the queue")
	click(t, tab, `button[aria-label="Complete: Call about queue workflow"]`)
	eventually(t, tab, `document.body.textContent.includes('Action completed.') && !document.querySelector('button[aria-label="Complete: Call about queue workflow"]')`, "queue completion did not remove the action")
	selectByLabelID(t, tab, "queue-filter", "completed")
	click(t, tab, `form:has(#queue-filter) button[type=submit]`)
	eventually(t, tab, `document.querySelector('#queue-view')?.textContent.includes('Call about queue workflow')`, "completed action was not retained")
}
