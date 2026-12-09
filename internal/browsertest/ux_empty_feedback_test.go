//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestClientSearchEmptyFeedbackAndRecovery(t *testing.T) {
	for _, noJS := range []bool{false, true} {
		name := "live"
		if noJS {
			name = "no-js"
		}
		t.Run(name, func(t *testing.T) {
			tab, workspace := pendingEngagementFixture(t)
			if noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/clients")
			eventually(t, tab, `document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`, "fixture client was not listed")
			run(t, tab, chromedp.Focus("#list-search"), chromedp.KeyEvent("no such client xyz"))
			if noJS {
				run(t, tab, chromedp.KeyEvent(kb.Enter))
			}
			eventually(t, tab, `(() => {
				const state = document.querySelector('#client-empty-state');
				return state?.getClientRects().length > 0 && state.textContent.includes('No clients match') &&
					!document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0') &&
					document.querySelector('#list-search')?.value === 'no such client xyz';
			})()`, "search did not show the no-matches state")
			if !noJS {
				eventually(t, tab, `(() => {
					const status = document.querySelector('[data-list-announce]');
					return status?.getAttribute('role') === 'status' && status.getAttribute('aria-live') === 'polite' &&
						status.textContent.trim() === 'Showing 0 of 0 rows';
				})()`, "live search did not announce zero matching rows")
			}
			run(t, tab, chromedp.Focus("#client-empty-state a"), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `document.querySelector('#list-search')?.value === '' &&
				!document.querySelector('#client-empty-state') &&
				document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`, "keyboard clear did not restore the client list")
		})
	}
}
