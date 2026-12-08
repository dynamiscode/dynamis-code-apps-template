//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXInlineEditorsKeyboardCancel(t *testing.T) {
	tab, path := editDialogEngagementFixture(t)
	navigate(t, tab, path)

	nameSummary := `[data-inline-title]:has(#engagement-name) > summary`
	run(t, tab, chromedp.Focus(nameSummary), chromedp.KeyEvent(kb.Enter))
	expectFocused(t, tab, "#engagement-name")
	fill(t, tab, "#engagement-name", "Discarded name")
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[data-inline-title]:has(#engagement-name)').open && document.activeElement === document.querySelector('[data-inline-title]:has(#engagement-name) > summary')`, "Escape did not close the name editor and restore focus")
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	expectFocused(t, tab, "#engagement-name")
	if got := eval[string](t, tab, `document.querySelector('#engagement-name').value`); got != "Dialog engagement" {
		t.Fatalf("canceled name reopened as %q", got)
	}
	press(t, tab, kb.Escape)

	notesSummary := `[data-notes-editor] > summary`
	run(t, tab, chromedp.Focus(notesSummary), chromedp.KeyEvent(kb.Enter))
	waitVisible(t, tab, `[data-notes-rich] .ProseMirror`)
	click(t, tab, `[data-notes-source-mode]`)
	fill(t, tab, "#engagement-notes", "Discarded notes")
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[data-notes-editor]').open && document.activeElement === document.querySelector('[data-notes-editor] > summary')`, "Escape did not close the notes editor and restore focus")
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	waitVisible(t, tab, `[data-notes-rich] .ProseMirror`)
	click(t, tab, `[data-notes-source-mode]`)
	if got := eval[string](t, tab, `document.querySelector('#engagement-notes').value`); got != "" {
		t.Fatalf("canceled notes reopened as %q", got)
	}
	press(t, tab, kb.Escape)
	navigate(t, tab, path)
	if eval[bool](t, tab, `document.body.textContent.includes('Discarded name') || document.body.textContent.includes('Discarded notes')`) {
		t.Fatal("canceled edits persisted after reload")
	}
}

func TestUXNotesNativeConflictRetry(t *testing.T) {
	tab, path := editDialogEngagementFixture(t)
	fixture := tab.Value(fixtureContextKey{}).(*browserFixture)
	peer := fixture.newTab(t, 1280, 900, "")
	signInAs(t, peer, fixtureOwnerEmail, fixturePassword)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	call(t, peer, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, path)
	navigate(t, peer, path)

	click(t, tab, `[data-notes-editor] > summary`)
	waitVisible(t, tab, "#engagement-notes")
	fill(t, tab, "#engagement-notes", "Native draft")
	click(t, peer, `[data-notes-editor] > summary`)
	waitVisible(t, peer, "#engagement-notes")
	fill(t, peer, "#engagement-notes", "Concurrent notes")
	click(t, peer, `[data-notes-form] button[type=submit]`)
	eventually(t, peer, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Concurrent notes')`, "concurrent native save did not appear")

	click(t, tab, `[data-notes-form] button[type=submit]`)
	eventually(t, tab, `document.querySelector('[data-notes-editor][data-notes-conflict]')?.open && document.querySelector('#engagement-notes')?.value === 'Native draft' && Boolean(document.querySelector('[data-notes-form] [role=alert]'))`, "native conflict did not retain the draft and show an error")
	click(t, tab, `[data-notes-form] button[type=submit]`)
	eventually(t, tab, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Native draft')`, "native retry did not save the draft")
	navigate(t, peer, path)
	eventually(t, peer, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Native draft')`, "native retry did not persist")
}
