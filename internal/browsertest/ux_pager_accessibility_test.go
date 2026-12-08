//go:build browser

package browsertest

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestClientPagerKeyboardAndHistoryRetainFilter(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	filter := "displayName:contains:Picker client"
	query := url.Values{
		"all":    {"1"},
		"filter": {filter},
		"limit":  {"2"},
		"order":  {"asc"},
		"page":   {"1"},
		"sort":   {"displayName"},
	}
	navigate(t, tab, workspace+"/clients?"+query.Encode())

	assertPage := func(page, first, second, absent string) {
		t.Helper()
		eventually(t, tab, fmt.Sprintf(`(() => {
			const params = new URLSearchParams(location.search);
			const nav = document.querySelector('#list-results nav[aria-label]');
			const current = nav?.querySelectorAll('[aria-current="page"]');
			const rows = document.querySelector('.list-view-table tbody')?.textContent || '';
			return params.get('page') === %s && params.get('filter') === %s &&
				params.get('limit') === '2' && document.querySelector('.list-filter-chip') !== null &&
				current?.length === 1 && current[0].textContent.trim() === %s &&
				rows.includes(%s) && rows.includes(%s) && !rows.includes(%s);
		})()`, jsString(page), jsString(filter), jsString(page), jsString(first), jsString(second), jsString(absent)), "pager did not show the expected filtered page and current-page semantics")
	}

	assertPage("1", "Picker client 0", "Picker client 1", "Picker client 2")
	if !eval[bool](t, tab, `!document.querySelector('#list-results nav a[rel="prev"]')`) {
		t.Fatal("first page has a previous link")
	}
	run(t, tab, chromedp.Focus(`#list-results nav a[href*="page=3"]`))
	assertTabFocus(t, tab, `#list-results nav a[rel="next"]`)
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	assertPage("2", "Picker client 2", "Picker client 3", "Picker client 0")

	run(t, tab, chromedp.Focus(`#list-results nav a[rel="prev"]`))
	if !eval[bool](t, tab, `document.activeElement?.matches('#list-results nav a[rel="prev"]')`) {
		t.Fatal("previous link did not receive keyboard focus")
	}
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	assertPage("1", "Picker client 0", "Picker client 1", "Picker client 2")

	eval[any](t, tab, `history.back()`)
	assertPage("2", "Picker client 2", "Picker client 3", "Picker client 0")
	eval[any](t, tab, `history.forward()`)
	assertPage("1", "Picker client 0", "Picker client 1", "Picker client 2")
}
