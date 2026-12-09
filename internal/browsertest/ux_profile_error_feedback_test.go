//go:build browser

package browsertest

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXProfileRequiredTimezoneFeedback(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, _ := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, "/account")
			fill(t, tab, "#display-name", "Profile draft")
			timezone := inputValue(t, tab, "#account-timezone")
			run(t, tab, chromedp.Focus("#account-timezone"), chromedp.KeyEvent(kb.End+strings.Repeat(kb.Backspace, len(timezone))))
			click(t, tab, `form[action="/account/profile"] button[type="submit"]`)

			if tc.noJS {
				eventually(t, tab, `(() => {
					const field = document.querySelector('#account-timezone');
					return document.activeElement === field && field.validity.valueMissing && field.validationMessage.trim().length > 0;
				})()`, "required timezone did not trigger native validation on the field")
			} else {
				eventually(t, tab, `(() => {
					const field = document.querySelector('#account-timezone');
					const error = document.querySelector('#account-timezone-error');
					return field.getAttribute('aria-invalid') === 'true' &&
						field.getAttribute('aria-describedby')?.split(/\s+/).includes(error?.id) &&
						error?.getClientRects().length > 0 && error.textContent.trim().length > 0 &&
						!!document.querySelector('.error-summary[role="alert"] a[href="#account-timezone"]');
				})()`, "required timezone did not show an associated error")
			}
			if inputValue(t, tab, "#display-name") != "Profile draft" {
				t.Fatal("validation discarded the profile draft")
			}
			fill(t, tab, "#account-timezone", "UTC")
			click(t, tab, `form[action="/account/profile"] button[type="submit"]`)
			eventually(t, tab, `location.pathname === "/account" && location.search.includes("saved=1")`, "corrected profile did not save")
			navigate(t, tab, "/account")
			if inputValue(t, tab, "#display-name") != "Profile draft" || inputValue(t, tab, "#account-timezone") != "UTC" {
				t.Fatal("corrected profile did not persist")
			}
		})
	}
}
