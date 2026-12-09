//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXFormWidgetsDateRangeRecovery(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, workspace := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/transactions/totals")
			selectByLabelID(t, tab, "transactions-totals-period", "custom")
			run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-02-29"))
			click(t, tab, `label[for="transactions-totals-start"]`)
			if !eval[bool](t, tab, `document.activeElement === document.querySelector('#transactions-totals-start') && document.activeElement.type === 'date'`) {
				t.Fatal("date label did not focus the native date input")
			}
			click(t, tab, `label[for="transactions-totals-end"]`)
			if !eval[bool](t, tab, `document.activeElement === document.querySelector('#transactions-totals-end') && document.activeElement.type === 'date'`) {
				t.Fatal("end date label did not focus the native date input")
			}
			run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-03-01"), chromedp.SetValue("#transactions-totals-end", "2024-02-28"))
			run(t, tab, chromedp.Focus(`form:has(#transactions-totals-start) button[type="submit"]`), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `document.querySelector('[role="alert"]') && document.querySelector('#transactions-totals-period').value === 'custom' && document.querySelector('#transactions-totals-start').value === '2024-03-01' && document.querySelector('#transactions-totals-end').value === '2024-02-28'`, "invalid date range did not retain the draft")
			run(t, tab, chromedp.SetValue("#transactions-totals-start", "2024-02-29"), chromedp.SetValue("#transactions-totals-end", "2024-02-29"))
			run(t, tab, chromedp.Focus(`form:has(#transactions-totals-start) button[type="submit"]`), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `(() => { const section = document.querySelector('section[aria-label="USD"]'); return !document.querySelector('[role="alert"]') && section && section.textContent.includes('USD 2.00') && !section.textContent.includes('USD 1.00') && !section.textContent.includes('USD 4.00'); })()`, "corrected date range did not show leap-day totals")
		})
	}
}
func TestUXFormWidgetsCheckboxLabelAndKeyboard(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, workspace := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/transactions")
			row := `.list-view-table tbody tr:first-child`
			click(t, tab, row+` .list-row-menu-button`)
			click(t, tab, row+` a[href*="action=void"]`)
			checkbox := `#transactions-entry-details input[name="confirm_void"]`
			waitVisible(t, tab, checkbox)
			click(t, tab, `#transactions-entry-details label:has(input[name="confirm_void"]) span`)
			if !eval[bool](t, tab, `document.querySelector('#transactions-entry-details input[name="confirm_void"]').checked`) {
				t.Fatal("checkbox label did not check confirmation")
			}
			run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
			if !eval[bool](t, tab, `!document.querySelector('#transactions-entry-details input[name="confirm_void"]').checked`) {
				t.Fatal("Space did not uncheck confirmation")
			}
			click(t, tab, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
			if !eval[bool](t, tab, `!!document.querySelector('#transactions-entry-details input[name="confirm_void"]:invalid')`) {
				t.Fatal("unchecked confirmation did not block submission")
			}
			run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
			click(t, tab, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
			eventually(t, tab, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Voided')`, "keyboard-confirmed void was not saved")
		})
	}
}
