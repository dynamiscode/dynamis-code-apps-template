//go:build browser

package browsertest

import (
	"fmt"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXSettingsShellKeyboard(t *testing.T) {
	fixture := newFixture(t)
	for _, mode := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(mode.name, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
			workspace := openWorkspaceSettings(t, tab, "/settings/general")
			if mode.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
				navigate(t, tab, workspace+"/settings/general")
			}
			waitVisible(t, tab, "#workspace-locale")
			expectNoOverflow(t, tab, 320)
			press(t, tab, kb.Tab)
			expectFocused(t, tab, ".skip-link")
			press(t, tab, kb.Enter)
			eventually(t, tab, `location.hash === '#main'`, "skip link did not reach main content")
			press(t, tab, kb.Tab)
			eventually(t, tab, `document.querySelector('main#main').contains(document.activeElement)`, "Tab after skip did not enter settings content")

			if mode.noJS {
				grantKeyboardActivate(t, tab, "#app-drawer-content > noscript > details > summary", kb.Enter)
				eventually(t, tab, `document.querySelector('#app-drawer-content > noscript > details').open`, "keyboard did not open settings navigation without JavaScript")
				press(t, tab, kb.Enter)
				eventually(t, tab, `!document.querySelector('#app-drawer-content > noscript > details').open && document.activeElement.matches('#app-drawer-content > noscript > details > summary')`, "closing settings navigation did not retain focus")
				press(t, tab, kb.Enter)
			} else {
				grantKeyboardActivate(t, tab, "#app-drawer-button", kb.Enter)
				eventually(t, tab, `document.querySelector('#app-drawer').checked && document.querySelector('#app-drawer-navigation').contains(document.activeElement)`, "settings navigation did not open with keyboard focus")
				press(t, tab, kb.Escape)
				eventually(t, tab, `!document.querySelector('#app-drawer').checked && !document.querySelector('#app-drawer-content').inert && document.activeElement === document.querySelector('#app-drawer-button')`, "Escape did not close settings navigation and return focus")
				press(t, tab, kb.Enter)
				eventually(t, tab, `document.querySelector('#app-drawer').checked && document.querySelector('#app-drawer-navigation').contains(document.activeElement)`, "settings navigation did not reopen")
			}
			selector := fmt.Sprintf(`#app-drawer-navigation a[href=%q]`, workspace+"/settings/email")
			if mode.noJS {
				selector = fmt.Sprintf(`#app-drawer-content > noscript > details a[href=%q]`, workspace+"/settings/email")
			}
			grantKeyboardActivate(t, tab, selector, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`location.pathname === %q`, workspace+"/settings/email"), "keyboard navigation did not open email settings")
			waitVisible(t, tab, "#email-provider")
		})
	}
}

func TestUXPublicLoginShellKeyboard(t *testing.T) {
	fixture := newFixture(t)
	for _, mode := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(mode.name, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			if mode.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, "/login")
			waitVisible(t, tab, "#email")
			expectNoOverflow(t, tab, 320)
			press(t, tab, kb.Tab)
			expectFocused(t, tab, ".skip-link")
			press(t, tab, kb.Enter)
			eventually(t, tab, `location.hash === '#main'`, "login skip link did not reach main content")
			press(t, tab, kb.Tab)
			expectFocused(t, tab, "#email")
			fill(t, tab, "#email", "missing-shell-user@example.invalid")
			press(t, tab, kb.Tab)
			expectFocused(t, tab, "#password")
			run(t, tab, chromedp.KeyEvent(kb.Tab, chromedp.KeyModifiers(chromedp.ModifierShift)))
			expectFocused(t, tab, "#email")
			press(t, tab, kb.Tab)
			fill(t, tab, "#password", "wrong-password")
			press(t, tab, kb.Enter)
			waitVisible(t, tab, `[role="alert"]`)
			expectNoOverflow(t, tab, 320)
			if mode.noJS {
				press(t, tab, kb.Tab)
				expectFocused(t, tab, ".skip-link")
				press(t, tab, kb.Enter)
			} else {
				expectFocused(t, tab, `[role="alert"]`)
			}
			press(t, tab, kb.Tab)
			expectFocused(t, tab, "#email")
			grantKeyboardActivate(t, tab, `a[href="/password-reset"]`, kb.Enter)
			eventually(t, tab, `location.pathname === '/password-reset'`, "keyboard navigation did not open password recovery")
			waitVisible(t, tab, "#reset-email")
		})
	}
}
