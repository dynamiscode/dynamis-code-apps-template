//go:build browser

package browsertest

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXNativeDateKeyboardRecovery(t *testing.T) {
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab, workspace := pendingTransactionBoundaryFixture(t)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/transactions/totals?period=custom&start=2024-02-28&end=2024-02-28")
			const start = "#transactions-totals-start"
			const summary = `section[aria-labelledby="transactions-totals-period-heading"] details > summary`
			const submit = `form:has(#transactions-totals-start) button[type="submit"]`
			waitVisible(t, tab, start)
			run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Tab))
			expectFocused(t, tab, start)
			if !eval[bool](t, tab, `document.querySelector('#transactions-totals-start').type === 'date' && document.querySelector('#transactions-totals-start').value === '2024-02-28'`) {
				t.Fatal("start is not the expected native date input")
			}
			run(t, tab, chromedp.KeyEvent(kb.Backspace))
			if !eval[bool](t, tab, `document.querySelector('#transactions-totals-start').validity.badInput`) {
				t.Fatal("incomplete date was not rejected as bad input")
			}
			run(t, tab, chromedp.Focus(submit), chromedp.KeyEvent(kb.Enter))
			if tc.noJS {
				expectFocused(t, tab, start)
			} else if !eval[bool](t, tab, `!!document.querySelector('[role="alert"]')`) {
				t.Fatal("invalid date submission did not show a validation alert")
			}
			if !eval[bool](t, tab, `document.querySelector('#transactions-totals-start').validity.badInput`) {
				t.Fatal("invalid date submission did not preserve the incomplete date")
			}
			run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Tab))
			expectFocused(t, tab, start)
			// Step from the empty day instead of relying on native numeric type-ahead.
			run(t, tab, chromedp.KeyEvent(strings.Repeat(kb.ArrowUp, 28)))
			if got := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`); got != "2024-02-28" {
				t.Fatalf("repairing the incomplete date produced %q, want 2024-02-28", got)
			}
			run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Tab))
			expectFocused(t, tab, start)
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			if got := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`); got != "2024-02-29" {
				t.Fatalf("editing the day segment produced %q, want 2024-02-29", got)
			}
			run(t, tab, chromedp.Focus(submit), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `document.querySelector('[role="alert"]') && document.querySelector('#transactions-totals-start')?.value === '2024-02-29' && document.querySelector('#transactions-totals-end')?.value === '2024-02-28'`, "invalid date range did not retain the keyboard-edited dates")
			run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Tab))
			expectFocused(t, tab, start)
			run(t, tab, chromedp.KeyEvent(kb.ArrowDown))
			if got := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`); got != "2024-02-28" {
				t.Fatalf("correcting the day segment produced %q, want 2024-02-28", got)
			}
			run(t, tab, chromedp.Focus(submit), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `(() => { const section = document.querySelector('section[aria-label="USD"]'); return !document.querySelector('[role="alert"]') && section && section.textContent.includes('USD 1.00') && !section.textContent.includes('USD 2.00') && !section.textContent.includes('USD 4.00'); })()`, "corrected date range did not show February 28 totals")
		})
	}
}
