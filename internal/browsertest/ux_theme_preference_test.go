//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp/kb"
)

func TestThemeMenuKeyboardPersistenceAndNoJavaScript(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "dark")
	fixture.openIsolatedFiles(t, tab)
	navigate(t, tab, "/account")

	const menu = `header details:has(form[action="/account/theme"])`
	const summary = menu + ` > summary`
	for i := 0; i < 80 && !eval[bool](t, tab, `document.activeElement.matches(`+jsString(summary)+`)`); i++ {
		press(t, tab, kb.Tab)
	}
	expectFocused(t, tab, summary)
	press(t, tab, kb.Enter)
	press(t, tab, kb.Tab)
	expectFocused(t, tab, menu+` button[value="system"]`)
	press(t, tab, kb.Tab)
	expectFocused(t, tab, menu+` button[value="light"]`)
	press(t, tab, kb.Enter)
	eventually(t, tab, `location.pathname === "/account" && document.documentElement.getAttribute("data-theme") === "light"`, "keyboard theme selection did not return to the light account page")

	click(t, tab, `.account-shortcuts a[href="/security"]`)
	waitVisible(t, tab, `h1`)
	expectTheme(t, tab, "light")
	click(t, tab, `#app-drawer-navigation a[href="/account"]`)
	waitVisible(t, tab, `.account-shortcuts`)
	expectTheme(t, tab, "light")

	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, "/account")
	expectTheme(t, tab, "light")
	click(t, tab, summary)
	click(t, tab, menu+` button[value="system"]`)
	eventually(t, tab, `location.pathname === "/account" && !document.documentElement.hasAttribute("data-theme")`, "theme selection without JavaScript did not return to the system-themed account page")
	click(t, tab, `.account-shortcuts a[href="/security"]`)
	waitVisible(t, tab, `h1`)
	expectTheme(t, tab, "system")
}
