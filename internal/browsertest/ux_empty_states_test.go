//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestFileEmptyStatesKeyboardRecovery(t *testing.T) {
	fixture := newFixture(t)
	for _, noJS := range []bool{false, true} {
		name := "script"
		if noJS {
			name = "no-script"
		}
		t.Run(name, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			workspace := fixture.openIsolatedFiles(t, tab)
			if noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/files?q=missing")
			waitVisible(t, tab, `#file-empty-state[role="status"]`)
			if !eval[bool](t, tab, `(() => {
				const state = document.querySelector('#file-empty-state');
				const link = state.querySelector('a');
				return state.textContent.includes('No files yet.') && link?.textContent.trim() === 'Clear filters' &&
					link.getClientRects().length > 0 && !document.querySelector('#list-results table');
			})()`) {
				t.Fatal("filtered file empty state lacks its message, clear link, or empty results")
			}
			grantKeyboardActivate(t, tab, `#file-empty-state a`, kb.Enter)
			eventually(t, tab, `(() => {
				const state = document.querySelector('#file-empty-state');
				return !new URLSearchParams(location.search).has('q') && state?.querySelector('h3')?.textContent.trim() === 'Upload your first file' &&
					state.querySelector('p')?.textContent.includes('Use the upload panel') && state.getClientRects().length > 0;
			})()`, "clearing filters did not restore the first-file empty state")
			grantKeyboardActivate(t, tab, `#file-empty-state a[href="#file-upload-heading"]`, kb.Enter)
			eventually(t, tab, `location.hash === '#file-upload-heading'`, "first-file action did not reach the upload panel")
			run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "empty-state.txt", []byte("file"))}))
			grantKeyboardActivate(t, tab, `.file-upload-form button[type="submit"]`, kb.Enter)
			if noJS {
				waitVisible(t, tab, "#file-recovery-heading")
				grantKeyboardActivate(t, tab, `form[action$="/operation/form/acknowledge"] button`, kb.Enter)
			} else {
				waitVisible(t, tab, "[data-upload-ack]")
				grantKeyboardActivate(t, tab, "[data-upload-ack]", kb.Enter)
			}
			eventually(t, tab, visibleDownloadExpr("empty-state.txt"), "upload did not replace the empty state with a file")
			if eval[bool](t, tab, `!!document.querySelector('#file-empty-state')`) {
				t.Fatal("file empty state remains after upload")
			}
		})
	}
}

func TestInvitationEmptyStateKeyboardRecovery(t *testing.T) {
	fixture := newFixture(t)
	for _, noJS := range []bool{false, true} {
		name := "script"
		if noJS {
			name = "no-script"
		}
		t.Run(name, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			workspace := fixture.openIsolatedFiles(t, tab)
			if noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, workspace+"/settings/invitations")
			waitVisible(t, tab, `section[aria-labelledby="invitation-list-title"] p`)
			if !eval[bool](t, tab, `(() => {
				const section = document.querySelector('section[aria-labelledby="invitation-list-title"]');
				const heading = section?.querySelector('#invitation-list-title');
				const message = [...section.querySelectorAll('p')].find(p => p.textContent.trim() === 'No invitations yet.');
				return heading?.tagName === 'H2' && heading.textContent.trim() === 'Invitations' &&
					message?.getClientRects().length > 0 && !section.querySelector('table') &&
					document.querySelector('label[for="invite-email"]')?.textContent.trim() === 'Email';
			})()`) {
				t.Fatal("invitation list lacks its visible, labelled empty state or email label")
			}
			fill(t, tab, "#invite-email", "empty-state@example.com")
			run(t, tab, chromedp.Focus("#invite-role"), chromedp.KeyEvent("a"))
			eventually(t, tab, `document.querySelector('#invite-role').value === 'admin'`, "keyboard selection did not choose admin")
			grantKeyboardActivate(t, tab, `button[name="action"][value="create"]`, kb.Enter)
			eventually(t, tab, `(() => {
				const section = document.querySelector('section[aria-labelledby="invitation-list-title"]');
				const row = [...section.querySelectorAll('tbody tr')].find(row => row.textContent.includes('empty-state@example.com'));
				return row?.getClientRects().length > 0 && !section.textContent.includes('No invitations yet.');
			})()`, "creating an invitation did not replace the empty state with a visible row")
		})
	}
}
