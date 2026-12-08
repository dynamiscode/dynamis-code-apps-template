//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXTransactionPickerKeyboardAndFallback(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	workspace := openWorkspaceSettings(t, tab, "/transactions")
	prefix := fmt.Sprintf("Keyboard picker %d", time.Now().UnixNano())
	var clientID string
	for i := range 6 {
		navigate(t, tab, workspace+"/clients/new")
		fillByLabel(t, tab, "Display name", fmt.Sprintf("%s %d", prefix, i))
		clickByText(t, tab, "Create client")
		eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "picker client was not created")
		if i == 0 {
			path := eval[string](t, tab, `location.pathname`)
			clientID = path[strings.LastIndex(path, "/")+1:]
		}
	}
	name := prefix + " 0"
	field := `[data-entry-field]:has(#transactions-client)`
	trigger := field + ` .entry-picker-trigger`
	search := field + ` .entry-picker-search`

	navigate(t, tab, workspace+"/transactions?view=record")
	waitVisible(t, tab, "#transactions-description")
	fill(t, tab, "#transactions-description", "Keyboard picker draft")
	fill(t, tab, "#transactions-amount", "12")
	run(t, tab, chromedp.Focus(".transaction-advanced > summary"), chromedp.KeyEvent(kb.Enter))
	run(t, tab, chromedp.Focus(trigger), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.activeElement === document.querySelector(%s)`, jsString(search)), "opening picker did not focus search")
	run(t, tab, chromedp.KeyEvent(name))
	eventually(t, tab, fmt.Sprintf(`(() => { const options = [...document.querySelectorAll(%s)]; return options.length === 1 && options[0].textContent.trim() === %s; })()`, jsString(field+` [role="option"]`), jsString(name)), "keyboard search did not return the matching client")
	run(t, tab, chromedp.KeyEvent(kb.ArrowDown))
	eventually(t, tab, fmt.Sprintf(`document.activeElement?.matches(%s) && document.activeElement.textContent.trim() === %s`, jsString(field+` [role="option"]`), jsString(name)), "arrow key did not focus the result")
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#transactions-client').value === %s && document.activeElement === document.querySelector(%s) && document.activeElement.getAttribute('aria-expanded') === 'false'`, jsString(clientID), jsString(trigger)), "keyboard selection did not retain client and restore focus")

	// Fail a later search while the search box has focus, then use the native fallback.
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.activeElement === document.querySelector(%s) && document.querySelectorAll(%s).length > 0`, jsString(search), jsString(field+` [role="option"]`)), "picker did not reopen")
	if err := chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
		}()
	}); err != nil {
		t.Fatal(err)
	}
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/transactions/client-options*", RequestStage: fetch.RequestStageRequest}}})
	run(t, tab, chromedp.KeyEvent(name))
	eventually(t, tab, fmt.Sprintf(`document.activeElement === document.querySelector('#transactions-client-search') && document.activeElement.value === %s && !document.querySelector('#transactions-client').hasAttribute('aria-hidden') && document.querySelector('#transactions-client').value === %s`, jsString(name), jsString(clientID)), "failed search did not restore focus, query, and selection to native controls")
	call(t, tab, fetch.Disable, cdp.Empty{})
	run(t, tab, chromedp.KeyEvent(kb.Tab), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#transactions-client-search')?.value === %s && document.querySelector('#transactions-client')?.hasAttribute('autofocus') && document.querySelector('#transactions-client')?.value === %s && document.querySelector('#transactions-description')?.value === 'Keyboard picker draft' && document.querySelector('#transactions-amount')?.value === '12'`, jsString(name), jsString(clientID)), "native search after failure lost selection or draft")

	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/transactions?view=record")
	waitVisible(t, tab, "#transactions-description")
	fill(t, tab, "#transactions-description", "No script picker draft")
	fill(t, tab, "#transactions-amount", "12")
	run(t, tab, chromedp.Focus(".transaction-advanced > summary"), chromedp.KeyEvent(kb.Enter))
	run(t, tab, chromedp.Focus("#transactions-client-search"), chromedp.KeyEvent(name), chromedp.KeyEvent(kb.Tab), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#transactions-client-search')?.value === %s && document.querySelector('#transactions-client')?.hasAttribute('autofocus') && document.querySelector('#transactions-description')?.value === 'No script picker draft' && document.querySelector('#transactions-amount')?.value === '12' && [...document.querySelector('#transactions-client').options].some(o => o.value === %s && o.textContent.trim() === %s)`, jsString(name), jsString(clientID), jsString(name)), "no-script native search did not preserve draft and find client")
	run(t, tab, chromedp.Focus("#transactions-client"), chromedp.KeyEvent("K"))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#transactions-client').value === %s`, jsString(clientID)), "no-script native picker could not select client by keyboard")
}
