//go:build browser

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"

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
			const original = "2024-02-28"
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			first := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`)
			firstDate, err := time.Parse(time.DateOnly, first)
			if err != nil {
				t.Fatalf("stepping the incomplete date produced %q: %v", first, err)
			}
			originalDate, _ := time.Parse(time.DateOnly, original)
			// If the initial step restored the original value, probe the selected segment.
			probe := firstDate
			if first == original {
				run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
				value := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`)
				probe, err = time.Parse(time.DateOnly, value)
				if err != nil {
					t.Fatalf("probing the date segment produced %q: %v", value, err)
				}
				run(t, tab, chromedp.KeyEvent(kb.ArrowDown))
			}
			var steps int
			var increased time.Time
			switch {
			case probe.Year() != originalDate.Year() && probe.Month() == originalDate.Month() && probe.Day() == originalDate.Day():
				steps = originalDate.Year() - firstDate.Year()
				increased = originalDate.AddDate(1, 0, 0)
			case probe.Year() == originalDate.Year() && probe.Month() != originalDate.Month() && probe.Day() == originalDate.Day():
				steps = int(originalDate.Month() - firstDate.Month())
				increased = originalDate.AddDate(0, 1, 0)
			case probe.Year() == originalDate.Year() && probe.Month() == originalDate.Month() && probe.Day() != originalDate.Day():
				steps = originalDate.Day() - firstDate.Day()
				increased = originalDate.AddDate(0, 0, 1)
			default:
				t.Fatalf("cannot identify cleared date segment from %q and %q", first, probe.Format(time.DateOnly))
			}
			key := kb.ArrowUp
			if steps < 0 {
				key = kb.ArrowDown
				steps = -steps
			}
			if steps > 0 {
				run(t, tab, chromedp.KeyEvent(strings.Repeat(key, steps)))
			}
			if got := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`); got != original {
				t.Fatalf("repairing the incomplete date produced %q, want %s", got, original)
			}
			run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Tab))
			expectFocused(t, tab, start)
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			if got := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`); got != increased.Format(time.DateOnly) {
				t.Fatalf("editing the date segment produced %q, want %s", got, increased.Format(time.DateOnly))
			}
			run(t, tab, chromedp.Focus(submit), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, fmt.Sprintf(`document.querySelector('[role="alert"]') && document.querySelector('#transactions-totals-start')?.value === %q && document.querySelector('#transactions-totals-end')?.value === '2024-02-28'`, increased.Format(time.DateOnly)), "invalid date range did not retain the keyboard-edited dates")
			run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Tab))
			expectFocused(t, tab, start)
			run(t, tab, chromedp.KeyEvent(kb.ArrowDown))
			if got := eval[string](t, tab, `document.querySelector('#transactions-totals-start').value`); got != "2024-02-28" {
				t.Fatalf("correcting the date segment produced %q, want 2024-02-28", got)
			}
			run(t, tab, chromedp.Focus(submit), chromedp.KeyEvent(kb.Enter))
			eventually(t, tab, `(() => { const section = document.querySelector('section[aria-label="USD"]'); return !document.querySelector('[role="alert"]') && section && section.textContent.includes('USD 1.00') && !section.textContent.includes('USD 2.00') && !section.textContent.includes('USD 4.00'); })()`, "corrected date range did not show February 28 totals")
		})
	}
}
