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
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

func TestUXPendingWorkspaceDrawerKeyboard320(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	signIn(t, tab)
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, ".cards a")
	}
	waitVisible(t, tab, "[data-workspace-home]")
	run(t, tab, chromedp.Focus("#app-drawer-button"), chromedp.KeyEvent("\r"))
	eventually(t, tab, `document.querySelector('#app-drawer').checked && document.querySelector('#app-drawer-button').getAttribute('aria-expanded') === 'true' && document.querySelector('#app-drawer-navigation').contains(document.activeElement)`, "keyboard opening did not move focus into navigation")
	if !eval[bool](t, tab, `document.querySelector('#app-drawer-content').inert`) {
		t.Fatal("background remains interactive while drawer is open")
	}
	press(t, tab, "\x1b")
	eventually(t, tab, `!document.querySelector('#app-drawer').checked && !document.querySelector('#app-drawer-content').inert && document.activeElement === document.querySelector('#app-drawer-button') && document.querySelector('#app-drawer-button').getAttribute('aria-expanded') === 'false'`, "Escape did not close drawer and restore focus")
	expectNoOverflow(t, tab, 320)
}

func TestUXPendingWorkspaceNavigationWithoutJavaScript320(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	signIn(t, tab)
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, ".cards a")
	}
	waitVisible(t, tab, "[data-workspace-home]")
	workspace := eval[string](t, tab, `location.pathname`)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace)
	if !eval[bool](t, tab, `(() => { const d = document.querySelector('#app-drawer-content > noscript > details'); return !!(d && d.querySelector('summary') && d.querySelector('nav a[href]')); })()`) {
		t.Fatal("native navigation disclosure or links are missing")
	}
	run(t, tab, chromedp.Focus("#app-drawer-content > noscript > details > summary"), chromedp.KeyEvent("\r"))
	if !eval[bool](t, tab, `document.querySelector('#app-drawer-content > noscript > details').open`) {
		t.Fatal("native navigation disclosure did not open with Enter")
	}
	expectNoOverflow(t, tab, 320)
}

func TestUXPendingClientDirtyDialogRejectDiscard(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	openClients(t, tab)
	click(t, tab, "[data-client-create]")
	waitVisible(t, tab, "[data-client-dialog]:modal")
	fill(t, tab, "#client-display-name", "Unsubmitted client")
	dialogs := make(chan string, 1)
	_ = chromedp.Listen(tab, func(ev any) {
		if event, ok := ev.(*page.EventJavascriptDialogOpening); ok {
			dialogs <- event.Message
			go func() {
				_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
					return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: false})
				})
			}()
		}
	})
	run(t, tab, chromedp.Click("[data-client-close]"))
	select {
	case message := <-dialogs:
		if strings.TrimSpace(message) == "" {
			t.Fatal("discard confirmation has no message")
		}
	case <-time.After(actionWait):
		t.Fatal("dirty dialog closed without asking about the draft")
	}
	eventually(t, tab, `document.querySelector('[data-client-dialog]')?.matches(':modal') && document.querySelector('#client-display-name')?.value === 'Unsubmitted client'`, "rejecting discard lost the open dialog or draft")
}

func TestClientCreateDialogRestoresFocus(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 390, 844, "")
	openClients(t, tab)
	click(t, tab, "[data-client-create]")
	waitVisible(t, tab, "[data-client-dialog]:modal")
	eventually(t, tab, `document.querySelector('[data-client-dialog]').contains(document.activeElement)`, "focus did not enter the create dialog")
	click(t, tab, "[data-client-close]")
	eventually(t, tab, `document.activeElement === document.querySelector('[data-client-create]')`, "focus did not return to the create control")
}

func TestUXPendingRemotePickerFailureRestoresNativeControl(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, ".cards a")
	}
	waitVisible(t, tab, "[data-workspace-home]")
	workspace := eval[string](t, tab, `location.pathname`)
	for i := range 6 {
		navigate(t, tab, workspace+"/clients/new")
		fillByLabel(t, tab, "Display name", fmt.Sprintf("Picker fallback %d %d", time.Now().UnixNano(), i))
		clickByText(t, tab, "Create client")
		eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "picker fixture client was not created")
	}
	navigate(t, tab, workspace+"/transactions?view=record")
	waitVisible(t, tab, "#transactions-description")
	fill(t, tab, "#transactions-description", "Unsubmitted picker draft")
	click(t, tab, ".transaction-advanced > summary")
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
		}()
	})
	checkFailure := func(controlID, fallbackID, query string) {
		t.Helper()
		field := `[data-entry-field]:has(> #` + controlID + `)`
		click(t, tab, field+` .entry-picker-trigger`)
		search := field + ` .entry-picker-search`
		waitVisible(t, tab, search)
		eventually(t, tab, fmt.Sprintf(`document.querySelectorAll(%s).length > 0`, jsString(field+` [role="option"]`)), "initial client options did not load")
		call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/transactions/client-options*", RequestStage: fetch.RequestStageRequest}}})
		fill(t, tab, search, query)
		eventually(t, tab, fmt.Sprintf(`(() => { const select = document.querySelector(%s); const input = document.querySelector(%s); return select && !select.hasAttribute('aria-hidden') && input && !input.closest('[data-entry-remote-fallback]').hidden && input.value === %s && document.activeElement === input; })()`, jsString("#"+controlID), jsString("#"+fallbackID), jsString(query)), "failed picker did not preserve the query and focus the native search")
		call(t, tab, fetch.Disable, cdp.Empty{})
	}
	checkFailure("transactions-client", "transactions-client-search", "entry query")
	if got := eval[string](t, tab, `document.querySelector('#transactions-description').value`); got != "Unsubmitted picker draft" {
		t.Fatalf("remote picker failure changed draft to %q", got)
	}
	navigate(t, tab, workspace+"/transactions?view=record")
	waitVisible(t, tab, "#transactions-description")
	name := fmt.Sprintf("Picker inline %d", time.Now().UnixNano())
	fill(t, tab, "#transactions-description", name)
	fill(t, tab, "#transactions-amount", "12")
	selectByLabelID(t, tab, "transactions-currency", "USD")
	selectByLabelID(t, tab, "transactions-method", "cash")
	click(t, tab, "[data-transactions-submit]")
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes(%s)`, jsString(name)), "transaction fixture was not recorded")
	navigate(t, tab, workspace+"/transactions?q="+urlQuery(name))
	click(t, tab, `.list-view-table tbody tr:first-child td[data-column="description"] a`)
	waitVisible(t, tab, "#transactions-entry-details:modal")
	click(t, tab, "#transactions-entry-details .transaction-advanced > summary")
	click(t, tab, "#transactions-entry-details details[data-transaction-choice]:has(#transaction-inline-client_id) > summary")
	checkFailure("transaction-inline-client_id", "transaction-inline-client-search", "inline query")
}

func TestUXPendingTransactionPickerNativeSearchKeepsDraft(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	signIn(t, tab)
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, ".cards a")
	}
	waitVisible(t, tab, "[data-workspace-home]")
	workspace := eval[string](t, tab, `location.pathname`)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/transactions?view=record")
	waitVisible(t, tab, "#transactions-description")
	fill(t, tab, "#transactions-description", "Native picker draft")
	fill(t, tab, "#transactions-amount", "12")
	click(t, tab, ".transaction-advanced > summary")
	fill(t, tab, "#transactions-client-search", "zz-unique-no-client-match")
	click(t, tab, `button[name="picker_action"][value="search"]`)
	eventually(t, tab, `document.querySelector('#transactions-client-search')?.value === 'zz-unique-no-client-match' && document.querySelector('#transactions-description')?.value === 'Native picker draft' && document.querySelector('#transactions-amount')?.value === '12'`, "native picker search lost the transaction draft")
	if !eval[bool](t, tab, `document.querySelector('[data-entry-remote-fallback] [role="status"]')?.textContent.trim().length > 0`) {
		t.Fatal("empty native picker search did not announce its result")
	}
}

func TestUXPendingClientListReflowsAtTwoHundredPercent(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 640, 800, "")
	openClients(t, tab)
	ensureClient(t, tab)
	eval[any](t, tab, `document.documentElement.style.zoom = "2"`)
	for _, selector := range []string{"#list-search", "[data-client-create]"} {
		run(t, tab, chromedp.Focus(selector))
		expectFocused(t, tab, selector)
		if !eval[bool](t, tab, fmt.Sprintf(`(() => { const r = document.querySelector(%s).getBoundingClientRect(); return r.width > 0 && r.left >= 0 && r.right <= innerWidth; })()`, jsString(selector))) {
			t.Fatalf("%s is not fully visible at 200%% CSS zoom", selector)
		}
	}
}
