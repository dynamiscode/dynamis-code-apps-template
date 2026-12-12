//go:build browser

package ssrtest

import (
	"fmt"
	"net"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

func TestSSREmailProviderValidationWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated"} {
		t.Run(app, func(t *testing.T) {
			address, caFile := workspaceSMTP(t)
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				t.Fatal(err)
			}
			origin, workspace := startSSRWorkspaceApp(t, app, caFile)
			interactive := fixture.newTab(t, 1280, 900, "")
			run(t, interactive, chromedp.Navigate(origin+"/login"))
			waitVisible(t, interactive, "#email")
			fill(t, interactive, "#email", fixtureOwnerEmail)
			fill(t, interactive, "#password", fixturePassword)
			click(t, interactive, `form:has(#email) button[type="submit"]`)
			eventually(t, interactive, `location.pathname !== '/login'`, "sign-in failed")
			path := fmt.Sprintf("/workspaces/%d/settings/email", workspace)
			run(t, interactive, chromedp.Navigate(origin+path))
			eventually(t, interactive, `document.querySelector('#email-host') && !document.querySelector('#email-api-key') && !document.querySelector('#email-server-token')`, "SMTP disclosure did not hydrate")
			fill(t, interactive, "#email-port", "65536")
			eval[any](t, interactive, `(() => { const el = document.querySelector('#email-provider'); el.value = 'resend'; el.dispatchEvent(new Event('change', {bubbles:true})); })()`)
			eventually(t, interactive, `document.querySelector('#email-api-key') && !document.querySelector('#email-host') && !document.querySelector('#email-server-token')`, "Resend disclosure did not replace SMTP")
			fill(t, interactive, "#email-sender-address", "sender@example.com")
			click(t, interactive, `form:has(#email-sender-address) button[type="submit"]`)
			eventually(t, interactive, `!!document.querySelector('[role="alert"]')`, "unselected SMTP port blocked Resend submission")
			eval[any](t, interactive, `(() => { const el = document.querySelector('#email-provider'); el.value = 'smtp'; el.dispatchEvent(new Event('change', {bubbles:true})); })()`)
			eventually(t, interactive, `document.querySelector('#email-host') && !document.querySelector('#email-api-key')`, "SMTP disclosure did not return")
			eventually(t, interactive, `document.querySelector('#email-port').validity.rangeOverflow`, "selected SMTP port lost validation")

			tab := fixture.newTab(t, 1280, 900, "")
			call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			run(t, tab, chromedp.Navigate(origin+"/login"))
			waitVisible(t, tab, "#email")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			click(t, tab, `form:has(#email) button[type="submit"]`)
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")

			path = fmt.Sprintf("/workspaces/%d/settings/email", workspace)
			run(t, tab, chromedp.Navigate(origin+path))
			waitVisible(t, tab, "#email-sender-address")
			fill(t, tab, "#email-sender-address", "sender@example.com")
			fill(t, tab, "#email-host", host)
			fill(t, tab, "#email-port", port)
			click(t, tab, `form:has(#email-sender-address) button[type="submit"]`)
			eventually(t, tab, `new URLSearchParams(location.search).get('saved') === '1' || new URLSearchParams(location.search).get('saved') === 'true'`, "SMTP setup did not save")
			run(t, tab, chromedp.Navigate(origin+path))
			waitVisible(t, tab, "#email-sender-address")
			fill(t, tab, "#email-sender-address", "sender@example.com")
			fill(t, tab, "#email-port", "65536")
			run(t, tab, chromedp.SetValue("#email-provider", "resend"))
			click(t, tab, `form:has(#email-sender-address) button[type="submit"]`)
			eventually(t, tab, `new URLSearchParams(location.search).get('error') === 'email-password-required'`, "unselected SMTP port blocked Resend submission")

			run(t, tab, chromedp.Navigate(origin+path))
			waitVisible(t, tab, "#email-sender-address")
			fill(t, tab, "#email-sender-address", "sender@example.com")
			fill(t, tab, "#email-host", "smtp.example.com")
			fill(t, tab, "#email-port", "65536")
			click(t, tab, `form:has(#email-sender-address) button[type="submit"]`)
			eventually(t, tab, `new URLSearchParams(location.search).get('error') === 'email-invalid'`, "invalid selected SMTP port was not rejected")
		})
	}
}
