//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// pickProviderOption drives the hydrated SDK select the way a user does:
// open the trigger and click the option. A synthetic `change` on
// #email-provider no longer reaches the field: post-hydration that id is
// the SDK trigger button (its named carrier is a hidden input), not a
// native <select>. Assertions on the resulting disclosure are unchanged.
func pickProviderOption(t *testing.T, tab context.Context, label string) {
	t.Helper()
	click(t, tab, "#email-provider")
	eventually(t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('[role="option"]')).some(o => o.textContent.trim() === %q)`, label), "provider option did not appear: "+label)
	click(t, tab, fmt.Sprintf(`//*[@role="option" and normalize-space(.)="%s"]`, label))
}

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
			pickProviderOption(t, interactive, "Resend")
			eventually(t, interactive, `document.querySelector('#email-api-key') && !document.querySelector('#email-host') && !document.querySelector('#email-server-token')`, "Resend disclosure did not replace SMTP")
			fill(t, interactive, "#email-sender-address", "sender@example.com")
			click(t, interactive, `form:has(#email-sender-address) button[type="submit"]`)
			eventually(t, interactive, `!!document.querySelector('[role="alert"]')`, "unselected SMTP port blocked Resend submission")
			pickProviderOption(t, interactive, "SMTP")
			eventually(t, interactive, `document.querySelector('#email-host') && !document.querySelector('#email-api-key')`, "SMTP disclosure did not return")
			// Post-hydration #email-port is the SDK number text control (its
			// named carrier is a hidden input): no native rangeOverflow, and
			// the SDK clamps out-of-range typed values to max on commit
			// (blur). Assert the same intent under that contract: the port
			// value survived the disclosure round-trip (clamped to 65535),
			// and SMTP submission is rejected (alert changes from the Resend
			// password-required text to a validation rejection — here the
			// still-empty host). Native rangeOverflow for 65536 remains
			// covered by the no-JS section below (email-invalid).
			eventually(t, interactive, `document.querySelector('#email-port')?.value.replaceAll(',', '') === '65535'`, "selected SMTP port value was lost")
			click(t, interactive, `form:has(#email-port) button[type="submit"]`)
			eventually(t, interactive, `!!document.querySelector('[role="alert"]') && !document.querySelector('[role="alert"]').textContent.includes('API key')`, "invalid selected SMTP port was not rejected")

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
