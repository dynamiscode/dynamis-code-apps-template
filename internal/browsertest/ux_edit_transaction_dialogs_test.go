//go:build browser

package browsertest

import (
	"sync/atomic"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXEditTransactionKeyboardCancel(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	navigate(t, tab, workspace+"/transactions")
	trigger := `[data-transactions-create]`
	eventually(t, tab, `document.querySelector('[data-transactions-dialog]')?.dataset.bound === 'true'`, "transaction dialog was not enhanced")
	eval[any](t, tab, `(() => { window.transactionCreateBeforeSearch = document.querySelector('[data-transactions-create]'); })()`)
	fill(t, tab, "#list-search", "Leap day")
	eventually(t, tab, `(() => { const link = document.querySelector('[data-transactions-create]'); return !!link && link !== window.transactionCreateBeforeSearch && link.getClientRects().length > 0 && new URL(location.href).searchParams.get('q') === 'Leap day' && new URL(link.href).searchParams.get('q') === 'Leap day' && document.querySelector('#list-results')?.textContent.includes('Leap day') && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden'; })()`, "transaction search did not finish refreshing the create link")
	var submissions atomic.Int32
	_ = chromedp.Listen(tab, func(event any) {
		if request, ok := event.(*network.EventRequestWillBeSent); ok && request.Type == network.ResourceTypeDocument && request.Request.Method == "POST" {
			submissions.Add(1)
		}
	})
	call(t, tab, network.Enable, network.EnableParams{})
	run(t, tab, chromedp.Focus(trigger))
	pressDialogEnter(t, tab)
	waitVisible(t, tab, `[data-transactions-dialog]:modal`)
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[data-transactions-dialog]').open && document.activeElement === document.querySelector('[data-transactions-create]')`, "Escape did not close the transaction dialog and restore focus")
	if submissions.Load() != 0 {
		t.Fatal("opening the transaction dialog submitted its form")
	}
}

func TestUXEditTransactionNativeVoidRequiresConfirmation(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/transactions")
	row := `.list-view-table tbody tr:first-child`
	click(t, tab, row+` .list-row-menu-button`)
	click(t, tab, row+` a[href*="action=void"]`)
	checkbox := `#transactions-entry-details input[name="confirm_void"]`
	waitVisible(t, tab, checkbox)
	click(t, tab, `#transactions-entry-details form[action*="/void"] button[type=submit]`)
	if !eval[bool](t, tab, `document.querySelector('#transactions-entry-details input[name="confirm_void"]:invalid') && !document.querySelector('#transactions-entry-details input[name="confirm_void"]').checked`) {
		t.Fatal("unconfirmed void was not blocked by native validation")
	}
	click(t, tab, checkbox)
	click(t, tab, `#transactions-entry-details form[action*="/void"] button[type=submit]`)
	eventually(t, tab, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Voided')`, "confirmed native void did not persist")
}
