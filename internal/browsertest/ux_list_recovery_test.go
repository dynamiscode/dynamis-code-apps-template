//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestClientPastEndRecoveryLink(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/clients?all=1&page=2&filter=displayName%3Acontains%3APicker+client+0")
	waitVisible(t, tab, "#client-empty-state a")
	if !eval[bool](t, tab, `(() => {
		const state = document.querySelector('#client-empty-state');
		return state.textContent.includes('This page is empty. 1 rows match in total.') &&
			!state.textContent.includes('No clients match') && state.querySelector('a').textContent.trim() === '1';
	})()`) {
		t.Fatal("past-end page did not show the matching total and page 1 recovery link")
	}
	run(t, tab, chromedp.Focus("#client-empty-state a"), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `(() => {
		const params = new URLSearchParams(location.search);
		return params.get('page') === '1' && params.get('filter') === 'displayName:contains:Picker client 0' &&
			document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0') &&
			!document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1');
	})()`, "recovery link did not return to the filtered first page")
}

func TestEngagementSearchRetainsKeyboardFocusAfterUpdate(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/engagements")
	waitVisible(t, tab, "#engagement-search")
	run(t, tab, chromedp.Click("#engagement-search"), chromedp.KeyEvent("History"))
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'History' && document.querySelector('#engagement-view')?.textContent.includes('History engagement')`, "search results did not update")
	if !eval[bool](t, tab, `document.activeElement === document.querySelector('#engagement-search')`) {
		t.Fatal("search update lost keyboard focus")
	}
	press(t, tab, " engagement")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'History engagement' && document.querySelector('#engagement-search')?.value === 'History engagement' && document.querySelector('#engagement-view')?.textContent.includes('History engagement') && document.activeElement === document.querySelector('#engagement-search')`, "continued typing after search update did not retain focus and update results")
}
