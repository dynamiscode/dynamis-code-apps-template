//go:build browser

package browsertest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestEngagementSelectionAcrossBoardFilterHistory(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t, 2)
	navigate(t, tab, workspace+"/engagements")

	click(t, tab, `.list-view-table tbody tr:has(a[href*="/engagements/"]):has([data-bulk-row]) input[data-bulk-row]`)
	eventually(t, tab, `document.querySelector('.list-view-table tbody input[data-bulk-row]:checked') !== null && document.querySelector('#client-bulk').classList.contains('is-selecting')`, "selecting an engagement did not expose bulk actions")

	fill(t, tab, "#engagement-search", "Board item 00")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'Board item 00' && document.querySelector('.list-view-table tbody')?.textContent.includes('Board item 00') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Board item 01')`, "search did not filter engagement list")
	click(t, tab, `.list-toolbar details:has(#engagement-stage-filter) > summary`)
	stage := eval[string](t, tab, `[...document.querySelector('#engagement-stage-filter').options].find(option => option.textContent.trim() === 'Open').value`)
	selectByLabelID(t, tab, "engagement-stage-filter", stage)
	click(t, tab, `.list-toolbar details:has(#engagement-stage-filter) button[type="submit"]`)
	eventually(t, tab, fmt.Sprintf(`new URLSearchParams(location.search).get('stage') === %s && document.querySelector('.list-filter-chip') !== null && document.querySelector('.list-view-table tbody')?.textContent.includes('Board item 00')`, jsString(stage)), "stage filter did not retain the matching list item")

	// Selection is scoped to the current list; switching views need not preserve it.
	if !eval[bool](t, tab, `document.querySelector('.list-view-table tbody input[data-bulk-row]').checked`) {
		click(t, tab, `.list-view-table tbody input[data-bulk-row]`)
	}
	eventually(t, tab, `document.querySelector('.list-view-table tbody input[data-bulk-row]:checked') !== null && document.querySelector('#client-bulk').classList.contains('is-selecting')`, "filtered engagement could not be selected")
	click(t, tab, `.list-toolbar details:has([data-engagement-view="board"]) > summary`)
	click(t, tab, `[data-engagement-view="board"]`)

	assertView := func(board bool) {
		t.Helper()
		eventually(t, tab, fmt.Sprintf(`(() => {
			const params = new URLSearchParams(location.search);
			const content = document.querySelector(%s);
			return (params.get('view') === 'board') === %t && params.get('q') === 'Board item 00' && params.get('stage') === %s &&
				document.querySelector('#engagement-search')?.value === 'Board item 00' && document.querySelector('.list-filter-chip') !== null &&
				content?.textContent.includes('Board item 00') && !content.textContent.includes('Board item 01') && !content.textContent.includes('History engagement');
		})()`, jsString(map[bool]string{true: `#engagement-view`, false: `.list-view-table tbody`}[board]), board, jsString(stage)), "view/history lost the filter or displayed incorrect engagements")
	}
	assertView(true)
	eval[any](t, tab, `history.back()`)
	assertView(false)
	eval[any](t, tab, `history.forward()`)
	assertView(true)
	if !eval[bool](t, tab, `document.querySelector('.list-toolbar details:has([data-engagement-view="list"])').open`) {
		click(t, tab, `.list-toolbar details:has([data-engagement-view="list"]) > summary`)
	}
	click(t, tab, `[data-engagement-view="list"]`)
	assertView(false)

	run(t, tab, chromedp.Focus("#engagement-search"), chromedp.KeyEvent(kb.End+strings.Repeat(kb.Backspace, len("Board item 00"))))
	eventually(t, tab, fmt.Sprintf(`(() => {
		const params = new URLSearchParams(location.search);
		const rows = document.querySelector('.list-view-table tbody')?.textContent || '';
		return !params.get('q') && params.get('stage') === %s && rows.includes('Board item 00') && rows.includes('Board item 01') && rows.includes('History engagement');
	})()`, jsString(stage)), "engagements were missing after clearing search")
}
