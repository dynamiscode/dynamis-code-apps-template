//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestClientRowDisclosureKeyboardAfterSwapAndWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	navigate(t, tab, workspace+"/clients")
	waitVisible(t, tab, "#client-list")
	ensureClient(t, tab)

	const menu = ".list-view-table tbody .list-actions-cell details"
	const summary = menu + " > summary"
	const sort = `.list-view-table th[data-column="displayName"] > a`

	waitVisible(t, tab, summary)
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('`+menu+`').open && [...document.querySelectorAll('`+menu+` a, `+menu+` button')].some(el => el.getClientRects().length > 0)`, "keyboard did not reveal row actions")
	expectFocused(t, tab, summary)
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('`+menu+`').open`, "Escape did not close row actions")
	expectFocused(t, tab, summary)

	run(t, tab, chromedp.Focus(sort), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('.list-view-table th[data-column="displayName"]')?.getAttribute('aria-sort') === 'ascending'`, "sorting did not update the results")
	waitVisible(t, tab, summary)
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('`+menu+`').open && [...document.querySelectorAll('`+menu+` a, `+menu+` button')].some(el => el.getClientRects().length > 0)`, "keyboard did not reveal row actions after results changed")
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('`+menu+`').open`, "Escape did not close row actions after results changed")
	expectFocused(t, tab, summary)

	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/clients")
	waitVisible(t, tab, summary)
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('`+menu+`').open && [...document.querySelectorAll('`+menu+` a, `+menu+` button')].some(el => el.getClientRects().length > 0)`, "keyboard did not reveal row actions without JavaScript")
	expectFocused(t, tab, summary)
	press(t, tab, " ")
	eventually(t, tab, `!document.querySelector('`+menu+`').open`, "keyboard did not close row actions without JavaScript")
	expectFocused(t, tab, summary)
}
