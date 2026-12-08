//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp/kb"
)

func TestLanguageMenuKeyboardPersistenceAndNoJavaScript(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	fixture.openIsolatedFiles(t, tab)
	navigate(t, tab, "/account")

	const menu = `header details:has(form[action="/settings/language"])`
	const summary = menu + ` > summary`
	for i := 0; i < 80 && !eval[bool](t, tab, `document.activeElement.matches(`+jsString(summary)+`)`); i++ {
		press(t, tab, kb.Tab)
	}
	expectFocused(t, tab, summary)
	press(t, tab, kb.Enter)
	press(t, tab, kb.Tab)
	expectFocused(t, tab, menu+` button[value="en"]`)
	press(t, tab, kb.Tab)
	expectFocused(t, tab, menu+` button[value="es"]`)
	press(t, tab, kb.Enter)
	eventually(t, tab, `location.pathname === "/account" && document.documentElement.lang === "es" && document.querySelector("h1")?.textContent.trim() === "Cuenta"`, "keyboard language selection did not return to the translated account page")

	click(t, tab, `.account-shortcuts a[href="/security"]`)
	waitVisible(t, tab, `h1`)
	eventually(t, tab, `document.documentElement.lang === "es" && document.querySelector("h1")?.textContent.trim() === "Seguridad"`, "Spanish did not persist on the security page")
	click(t, tab, `#app-drawer-navigation a[href="/account"]`)
	waitVisible(t, tab, `.account-shortcuts`)
	expectAttribute(t, tab, "html", "lang", "es")

	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, "/account")
	expectAttribute(t, tab, "html", "lang", "es")
	click(t, tab, summary)
	click(t, tab, menu+` button[value="en"]`)
	eventually(t, tab, `location.pathname === "/account" && document.documentElement.lang === "en" && document.querySelector("h1")?.textContent.trim() === "Account"`, "language selection without JavaScript did not return to the translated account page")
	click(t, tab, `.account-shortcuts a[href="/security"]`)
	waitVisible(t, tab, `h1`)
	expectAttribute(t, tab, "html", "lang", "en")
}
