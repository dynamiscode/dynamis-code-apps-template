//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXEngagementPickerKeyboardAndStaleStage(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	fixture := tab.Value(fixtureContextKey{}).(*browserFixture)
	navigate(t, tab, workspace+"/engagements/new")
	fill(t, tab, "#engagement-name", "Keyboard stage draft")
	run(t, tab, chromedp.Focus("#engagement-client-picker"), chromedp.KeyEvent(kb.Enter))
	run(t, tab, chromedp.Focus(`#engagement-client-results [data-client-option]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('[data-client-current]')?.textContent.includes('Picker client')`, "keyboard client selection failed")

	field := `[data-entry-field]:has(#engagement-stage)`
	trigger := field + ` .entry-picker-trigger`
	run(t, tab, chromedp.Focus(trigger), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.activeElement?.matches('[role="option"]')`, "opening stage picker did not focus an option")
	run(t, tab, chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown))
	eventually(t, tab, `document.activeElement?.textContent.trim() === 'Second'`, "keyboard did not reach second stage")
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('#engagement-stage').selectedOptions[0].textContent.trim() === 'Second' && document.activeElement === document.querySelector('[data-entry-field]:has(#engagement-stage) .entry-picker-trigger')`, "stage selection or focus restoration failed")

	other := fixture.newTab(t, 1280, 900, "")
	signInAs(t, other, fixtureOwnerEmail, fixturePassword)
	navigate(t, other, workspace+"/engagement-stages")
	card := `[data-stage-card]:has(strong)`
	stageID := eval[string](t, other, `[...document.querySelectorAll('[data-stage-card]')].find(card => card.querySelector('strong')?.textContent.trim() === 'Second')?.dataset.stageId || ''`)
	if stageID == "" {
		t.Fatal("second stage missing")
	}
	card = `[data-stage-card][data-stage-id="` + stageID + `"]`
	click(t, other, card+` .list-menu > summary`)
	click(t, other, card+` [data-detail-editor] > summary`)
	click(t, other, card+` input[name="confirm_archive"]`)
	click(t, other, card+` form[action$="/archive"] button[type="submit"]`)
	eventually(t, other, `![...document.querySelectorAll('[data-stage-card] strong')].some(el => el.textContent.trim() === 'Second')`, "stage was not archived")

	click(t, tab, `form:has(#engagement-name) .modal-action button[type="submit"]`)
	eventually(t, tab, `document.querySelector('#engagement-stage[aria-invalid="true"]') && document.querySelector('#engagement-stage-error')?.textContent.trim() && document.querySelector('#engagement-name')?.value === 'Keyboard stage draft' && document.querySelector('[data-client-current]')?.textContent.includes('Picker client')`, "stale stage did not show an error while preserving the draft")
	run(t, tab, chromedp.Focus(trigger), chromedp.KeyEvent(kb.Enter), chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('#engagement-stage').selectedOptions[0].textContent.trim() === 'Open'`, "valid replacement stage could not be selected")
	click(t, tab, `form:has(#engagement-name) .modal-action button[type="submit"]`)
	eventually(t, tab, `/\/engagements\/[^/?]+$/.test(location.pathname) && document.body.textContent.includes('Keyboard stage draft')`, "retry with valid stage did not create engagement")
	eventually(t, tab, `document.querySelector('#engagement-stage')?.selectedOptions[0].textContent.trim() === 'Open'`, "replacement stage did not persist")
}

func TestUXEngagementPickerWithoutJavaScript(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/engagements/new")
	fill(t, tab, "#engagement-name", "Native picker draft")
	run(t, tab, chromedp.Focus("#engagement-client-picker"), chromedp.KeyEvent(kb.Enter))
	run(t, tab, chromedp.Focus("#client-search"), chromedp.KeyEvent("Picker client 2"), chromedp.KeyEvent(kb.Tab), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `(() => { const options = [...document.querySelectorAll('#engagement-client-results [data-client-option]')]; return document.querySelector('#engagement-name')?.value === 'Native picker draft' && document.querySelector('#client-search')?.value === 'Picker client 2' && options.length === 1 && options[0].textContent.trim() === 'Picker client 2'; })()`, "native client search lost draft or result")
	run(t, tab, chromedp.Focus(`#engagement-client-results [data-client-option]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('[data-client-current]')?.textContent.includes('Picker client 2') && document.querySelector('#engagement-name')?.value === 'Native picker draft'`, "native client selection lost draft")
	selectEngagementStage(t, tab, "Second")
	click(t, tab, `form:has(#engagement-name) .modal-action button[type="submit"]`)
	eventually(t, tab, `/\/engagements\/[^/?]+$/.test(location.pathname) && document.body.textContent.includes('Native picker draft') && document.querySelector('#engagement-stage')?.selectedOptions[0].textContent.trim() === 'Second'`, "native selections did not persist")
}
