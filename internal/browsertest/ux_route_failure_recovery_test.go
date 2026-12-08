//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
)

func TestUXStageCreationFailureRecovery(t *testing.T) {
	owner, workspace := pendingEngagementFixture(t, 0)
	fixture := owner.Value(fixtureContextKey{}).(*browserFixture)
	path := workspace + "/engagement-stages"
	call(t, owner, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, owner, path)
	click(t, owner, "#stages details > summary")
	fill(t, owner, "#stage-name", "   ")
	selectByLabelID(t, owner, "stage-kind", "won")
	click(t, owner, `form:has(#stage-name) button[type=submit]`)
	eventually(t, owner, `(() => {
		const dialog = document.querySelector('[aria-labelledby="stage-add-title"]');
		const alert = dialog?.querySelector('[role="alert"]');
		return dialog?.open && alert?.getClientRects().length > 0 &&
			alert.textContent.includes('Enter a valid name and kind.') &&
			document.querySelector('#stage-name').value === '   ' &&
			document.querySelector('#stage-kind').value === 'won';
	})()`, "invalid stage did not show a visible error and preserve its draft")

	fill(t, owner, "#stage-name", "Recovered won stage")
	click(t, owner, `form:has(#stage-name) button[type=submit]`)
	eventually(t, owner, `document.querySelector('[data-stage-order]')?.textContent.includes('Recovered won stage')`, "corrected stage was not created")
	navigate(t, owner, path)
	eventually(t, owner, `document.querySelector('[data-stage-order]')?.textContent.includes('Recovered won stage')`, "corrected stage did not persist")

	reader := fixture.newTab(t, 1280, 900, "")
	signInAs(t, reader, "board-reader@example.com", fixturePassword)
	navigate(t, reader, path)
	eventually(t, reader, `document.querySelector('[data-stage-order]')?.textContent.includes('Recovered won stage')`, "reader cannot see the recovered stage")
	expectCount(t, reader, "#stage-name", 0)
	csrf := inputValue(t, reader, `form[action="/logout"] input[name="csrf"]`)
	if csrf == "" {
		t.Fatal("missing reader CSRF token")
	}
	if status := postStatus(t, reader, path, map[string]string{"csrf": csrf, "name": "Unauthorized stage", "kind": "won"}); status != 403 {
		t.Fatalf("reader stage creation status %d, want 403", status)
	}
	navigate(t, owner, path)
	if eval[bool](t, owner, `document.querySelector('[data-stage-order]')?.textContent.includes('Unauthorized stage')`) {
		t.Fatal("reader created a stage without permission")
	}
}
