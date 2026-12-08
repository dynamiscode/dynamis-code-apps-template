//go:build browser

package browsertest

import (
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXClientFieldKeyboardCancelAndConflictRecovery(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	listPath := eval[string](t, tab, "location.pathname")
	name := fmt.Sprintf("Client field recovery %d", time.Now().UnixNano())
	path := createArchiveClient(t, tab, listPath, name)
	const editor = `#client-detail details:has(#inline-display_name)`
	const summary = editor + ` > summary`

	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.activeElement === document.querySelector('#inline-display_name')`, "keyboard activation did not focus the client field")
	fill(t, tab, "#inline-display_name", "Discarded draft")
	press(t, tab, kb.Escape)
	eventually(t, tab, fmt.Sprintf(`!document.querySelector(%s).open && document.activeElement === document.querySelector(%s) && document.querySelector('#inline-display_name').value === %s`, jsString(editor), jsString(summary), jsString(name)), "Escape did not discard the draft and restore focus")

	peer := fixture.newTab(t, 1280, 900, "")
	signInAs(t, peer, fixtureOwnerEmail, fixturePassword)
	navigate(t, peer, path)
	click(t, tab, summary)
	fill(t, tab, "#inline-display_name", "First editor draft")
	click(t, peer, summary)
	fill(t, peer, "#inline-display_name", "Second editor saved")
	click(t, peer, editor+` button[type="submit"]`)
	eventually(t, peer, `document.querySelector('#client-detail h1, #client-detail h2')?.textContent.includes('Second editor saved') || document.querySelector('#inline-display_name')?.closest('details')?.dataset.inlineSaved === 'Second editor saved'`, "second editor did not save")
	click(t, tab, editor+` button[type="submit"]`)
	eventually(t, tab, `document.querySelector('#inline-display_name')?.value === 'First editor draft' && Boolean(document.querySelector('#inline-display_name').closest('details[data-inline-explicit-retry]')?.querySelector('[role=alert]'))`, "conflict did not preserve the draft and show an error")
	click(t, tab, editor+` button[type="submit"]`)
	eventually(t, tab, `document.querySelector('#inline-display_name')?.closest('details')?.dataset.inlineSaved === 'First editor draft'`, "retry did not save the draft")
	navigate(t, peer, path)
	eventually(t, peer, `document.querySelector('#inline-display_name')?.closest('details')?.dataset.inlineSaved === 'First editor draft'`, "retried client field did not persist")
}

func TestUXClientDeleteKeyboardCancelAndServerConfirmation(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	listPath := eval[string](t, tab, "location.pathname")
	name := fmt.Sprintf("Client delete confirmation %d", time.Now().UnixNano())
	path := createArchiveClient(t, tab, listPath, name)
	const menu = `#detail-main details.list-menu > summary`
	const trigger = `#detail-main button[data-client-delete]`
	click(t, tab, menu)
	run(t, tab, chromedp.Focus(trigger), chromedp.KeyEvent(kb.Enter))
	waitVisible(t, tab, `[data-client-delete-dialog]:modal`)
	if !eval[bool](t, tab, fmt.Sprintf(`document.querySelector('[data-client-delete-names]').textContent.includes(%s) && document.activeElement.matches('[data-client-delete-cancel]')`, jsString(name))) {
		t.Fatal("delete dialog did not identify the client and focus cancel")
	}
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[data-client-delete-dialog]').open && document.activeElement === document.querySelector('#detail-main button[data-client-delete]')`, "Escape did not close delete dialog and restore focus")

	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, path)
	click(t, tab, menu)
	click(t, tab, trigger)
	waitVisible(t, tab, `#confirm-client-delete`)
	if !eval[bool](t, tab, fmt.Sprintf(`document.querySelector('#confirm-client-delete').parentElement.textContent.includes(%s)`, jsString(name))) {
		t.Fatal("server confirmation did not identify the client")
	}
	click(t, tab, `section:has(#confirm-client-delete) a`)
	eventually(t, tab, fmt.Sprintf(`location.pathname === %s && document.body.textContent.includes(%s)`, jsString(path), jsString(name)), "canceling server confirmation did not keep the client")
	click(t, tab, menu)
	click(t, tab, trigger)
	waitVisible(t, tab, `#confirm-client-delete`)
	click(t, tab, `section:has(#confirm-client-delete) button[type="submit"]`)
	eventually(t, tab, fmt.Sprintf(`location.pathname === %s && !document.querySelector('#client-list')?.textContent.includes(%s)`, jsString(listPath), jsString(name)), "confirmed server deletion did not remove the client")
}
