//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXAccountWidgetsProfileAndCredential(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, workspace := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}

			navigate(t, tab, "/account")
			if !eval[bool](t, tab, `document.querySelector('label[for="account-theme"]').control === document.querySelector('#account-theme')`) {
				t.Fatal("theme label is not associated with the select")
			}
			run(t, tab, chromedp.Focus("#account-timezone"), chromedp.KeyEvent(kb.Tab))
			if !eval[bool](t, tab, `document.activeElement === document.querySelector('#account-theme')`) {
				t.Fatal("Tab did not focus the theme select")
			}
			run(t, tab, chromedp.KeyEvent("d"))
			if inputValue(t, tab, "#account-theme") != "dark" {
				t.Fatal("keyboard did not select dark theme")
			}
			click(t, tab, `form[action="/account/profile"] button[type="submit"]`)
			eventually(t, tab, `location.search.includes('saved=1')`, "profile save did not confirm")
			navigate(t, tab, "/account")
			if inputValue(t, tab, "#account-theme") != "dark" {
				t.Fatal("keyboard-selected theme did not persist")
			}
			expectTheme(t, tab, "dark")

			navigate(t, tab, workspace+"/settings/tokens")
			fill(t, tab, "#token-name", "Expiry recovery token")
			click(t, tab, `input[name="scope"][value="workspace:read"]`)
			run(t, tab, chromedp.SetValue("#token-expiry", "2000-01-01"))
			click(t, tab, `form[action$="/settings/tokens"] button[value="create"]`)
			eventually(t, tab, `document.querySelector('[role="alert"]') && document.querySelector('#token-name')?.value === 'Expiry recovery token' && document.querySelector('#token-expiry')?.value === '2000-01-01' && document.querySelector('input[name="scope"][value="workspace:read"]')?.checked`, "invalid expiry did not preserve the token draft")
			if eval[bool](t, tab, `!!document.querySelector('.success code') || [...document.querySelectorAll('.settings-record strong')].some(e => e.textContent.trim() === 'Expiry recovery token')`) {
				t.Fatal("invalid expiry created a token")
			}
			run(t, tab, chromedp.SetValue("#token-expiry", "2099-01-01"))
			click(t, tab, `form[action$="/settings/tokens"] button[value="create"]`)
			eventually(t, tab, `!!document.querySelector('.success code')?.textContent.trim() && [...document.querySelectorAll('.settings-record strong')].some(e => e.textContent.trim() === 'Expiry recovery token')`, "corrected token was not created")
			navigate(t, tab, workspace+"/settings/tokens")
			if !eval[bool](t, tab, `[...document.querySelectorAll('.settings-record strong')].some(e => e.textContent.trim() === 'Expiry recovery token') && !document.querySelector('.success code')`) {
				t.Fatal("created token did not persist or its secret reappeared")
			}
		})
	}
}
