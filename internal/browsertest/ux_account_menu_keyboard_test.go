//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp/kb"
)

func TestUXAccountMenuKeyboard(t *testing.T) {
	fixture := newFixture(t)
	for _, shell := range []string{"workspace", "account"} {
		for _, mode := range []struct {
			name string
			noJS bool
		}{{"javascript", false}, {"no_javascript", true}} {
			t.Run(shell+"/"+mode.name, func(t *testing.T) {
				tab := fixture.newTab(t, 1024, 800, "")
				signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
				workspace := openWorkspaceSettings(t, tab, "/settings/general")
				path := workspace + "/settings/general"
				if shell == "account" {
					path = "/account"
				}
				if mode.noJS {
					call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
				}
				navigate(t, tab, path)
				const menu = `header details.dropdown-end:has(a[href="/account"])`
				const summary = menu + " > summary"
				const accountLink = menu + ` a[href="/account"]`
				const notificationsLink = menu + ` a[href="/notifications"]`
				waitVisible(t, tab, summary)
				eventually(t, tab, `!document.querySelector('header details.dropdown-end:has(a[href="/account"])').open`, "account menu was initially open")
				grantKeyboardActivate(t, tab, summary, kb.Enter)
				eventually(t, tab, `document.querySelector('header details.dropdown-end:has(a[href="/account"])').open && document.activeElement.matches('header details.dropdown-end:has(a[href="/account"]) > summary')`, "Enter did not open account menu and retain focus")

				if mode.noJS {
					press(t, tab, kb.Enter)
					eventually(t, tab, `!document.querySelector('header details.dropdown-end:has(a[href="/account"])').open && document.activeElement.matches('header details.dropdown-end:has(a[href="/account"]) > summary')`, "Enter did not close account menu and retain focus without JavaScript")
				} else {
					press(t, tab, kb.Tab)
					expectFocused(t, tab, accountLink)
					press(t, tab, kb.Escape)
					eventually(t, tab, `!document.querySelector('header details.dropdown-end:has(a[href="/account"])').open && document.activeElement.matches('header details.dropdown-end:has(a[href="/account"]) > summary')`, "Escape did not close account menu and restore focus")
				}

				press(t, tab, kb.Enter)
				eventually(t, tab, `document.querySelector('header details.dropdown-end:has(a[href="/account"])').open`, "account menu did not reopen")
				press(t, tab, kb.Tab)
				expectFocused(t, tab, accountLink)
				press(t, tab, kb.Tab)
				expectFocused(t, tab, notificationsLink)
				press(t, tab, kb.Enter)
				eventually(t, tab, `location.pathname === '/notifications'`, "account menu keyboard navigation did not open notifications")
			})
		}
	}
}
