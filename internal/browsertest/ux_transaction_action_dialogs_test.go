//go:build browser

package browsertest

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXTransactionDetailsKeyboardCancelDoesNotWrite(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	navigate(t, tab, workspace+"/transactions")
	trigger := `.list-view-table tbody tr:first-child td[data-column="description"] a`
	var writes atomic.Int32
	if err := chromedp.Listen(tab, func(event any) {
		if request, ok := event.(*network.EventRequestWillBeSent); ok && request.Request.Method == "POST" {
			writes.Add(1)
		}
	}); err != nil {
		t.Fatal(err)
	}
	call(t, tab, network.Enable, network.EnableParams{})
	run(t, tab, chromedp.Focus(trigger))
	pressDialogEnter(t, tab)
	waitVisible(t, tab, `#transactions-entry-details:modal`)
	eventually(t, tab, `document.querySelector('#transactions-entry-details').contains(document.activeElement)`, "focus did not enter transaction details")
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('#transactions-entry-details') && document.activeElement === document.querySelector('.list-view-table tbody tr:first-child td[data-column="description"] a')`, "Escape did not close transaction details and restore focus")
	if writes.Load() != 0 {
		t.Fatal("opening or canceling transaction details submitted a write")
	}
}

func TestUXTransactionStaleVoidDoesNotOverwriteConfirmedVoid(t *testing.T) {
	stale, workspace := pendingTransactionBoundaryFixture(t)
	fixture := stale.Value(fixtureContextKey{}).(*browserFixture)
	path := workspace + "/transactions"
	navigate(t, stale, path)
	row := `.list-view-table tbody tr:first-child`
	click(t, stale, row+` .list-row-menu-button`)
	click(t, stale, row+` a[href*="action=void"]`)
	waitVisible(t, stale, `#transactions-entry-details:modal input[name="confirm_void"]`)
	fill(t, stale, `#transactions-entry-details input[name="reason"]`, "Stale correction")
	click(t, stale, `#transactions-entry-details input[name="confirm_void"]`)

	current := fixture.newTab(t, 1280, 900, "")
	signInAs(t, current, fixtureOwnerEmail, fixturePassword)
	navigate(t, current, path)
	click(t, current, row+` .list-row-menu-button`)
	click(t, current, row+` a[href*="action=void"]`)
	waitVisible(t, current, `#transactions-entry-details:modal input[name="confirm_void"]`)
	fill(t, current, `#transactions-entry-details input[name="reason"]`, "Confirmed correction")
	click(t, current, `#transactions-entry-details input[name="confirm_void"]`)
	click(t, current, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
	eventually(t, current, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Voided')`, "confirmed void did not complete")

	statuses := make(chan int64, 1)
	if err := chromedp.Listen(stale, func(event any) {
		if response, ok := event.(*network.EventResponseReceived); ok && strings.Contains(response.Response.URL, "/void") {
			select {
			case statuses <- response.Response.Status:
			default:
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	call(t, stale, network.Enable, network.EnableParams{})
	click(t, stale, `#transactions-entry-details form[action*="/void"] button[type="submit"]`)
	select {
	case status := <-statuses:
		if status != 422 {
			t.Fatalf("stale void response = %d, want 422", status)
		}
	case <-time.After(actionWait):
		t.Fatal("stale void received no server response")
	}
	eventually(t, stale, `(() => { const dialog = document.querySelector('#transactions-entry-details:modal'); const alert = dialog?.querySelector('[role="alert"]'); return alert && alert.getClientRects().length > 0 && document.activeElement === alert && dialog.textContent.includes('Stale correction') && dialog.textContent.includes('Confirmed correction'); })()`, "stale void did not show and focus its error with both submitted and confirmed reasons")
	navigate(t, current, path)
	click(t, current, row+` td[data-column="description"] a`)
	waitVisible(t, current, `#transactions-entry-details:modal`)
	if !eval[bool](t, current, `document.querySelector('#transactions-entry-details').textContent.includes('Confirmed correction') && !document.querySelector('#transactions-entry-details').textContent.includes('Stale correction')`) {
		t.Fatal("stale void changed the confirmed correction")
	}
}
