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

func TestPendingTransactionClientSearchFailureKeepsDraft(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	openWorkspaceSettings(t, tab, "/transactions?view=record")
	fill(t, tab, "#transactions-description", "Unsaved picker draft")
	fill(t, tab, "#transactions-amount", "125")
	held := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/transactions/client-options?*", RequestStage: fetch.RequestStageRequest}}})
	click(t, tab, `.transaction-advanced > summary`)
	if err := chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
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
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
		}()
	}); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `[data-entry-field]:has(#transactions-client) .entry-picker-trigger`)
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("client search did not start")
	}
	if !eval[bool](t, tab, `document.querySelector('#transactions-description').value === 'Unsaved picker draft' && document.querySelector('#transactions-amount').value === '125' && document.querySelector('[data-entry-field]:has(#transactions-client) .entry-picker-trigger').getAttribute('aria-expanded') === 'true'`) {
		t.Fatal("pending client search lost draft or closed picker")
	}
	release <- struct{}{}
	eventually(t, tab, `(() => { const field = document.querySelector('[data-entry-field]:has(#transactions-client)'); return !field.hasAttribute('data-entry-picker-enhanced') && !field.querySelector('[data-entry-remote-fallback]').hidden && !document.querySelector('#transactions-client').hasAttribute('aria-hidden'); })()`, "failed client search did not restore native picker")
	if !eval[bool](t, tab, `document.querySelector('#transactions-description').value === 'Unsaved picker draft' && document.querySelector('#transactions-amount').value === '125'`) {
		t.Fatal("failed client search lost transaction draft")
	}
	call(t, tab, fetch.Disable, cdp.Empty{})
	fill(t, tab, "#transactions-client-search", "No such client 729104")
	click(t, tab, `button[name="picker_action"][value="search"]`)
	eventually(t, tab, `document.querySelector('#transactions-description')?.value === 'Unsaved picker draft' && document.querySelector('#transactions-amount')?.value === '125' && document.querySelector('#transactions-client-search')?.value === 'No such client 729104'`, "native search lost draft")
}

func TestPendingTransactionTotalsInvalidRangeRecovery(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	openWorkspaceSettings(t, tab, "/transactions/totals")
	selectByLabelID(t, tab, "transactions-totals-period", "custom")
	run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-03-01"), chromedp.SetValue("#transactions-totals-end", "2024-02-29"))
	click(t, tab, `form:has(#transactions-totals-period) button[type=submit]`)
	eventually(t, tab, `document.querySelector('[role=alert]') && document.querySelector('#transactions-totals-start')?.value === '2024-03-01' && document.querySelector('#transactions-totals-end')?.value === '2024-02-29'`, "invalid range did not preserve dates and show an error")
	run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-02-29"))
	click(t, tab, `form:has(#transactions-totals-period) button[type=submit]`)
	eventually(t, tab, `!document.querySelector('[role=alert]') && [...document.querySelectorAll('time[datetime]')].filter(e => e.dateTime === '2024-02-29').length === 2`, "single leap-day range did not recover")
}
