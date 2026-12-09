//go:build browser

package browsertest

import (
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestUXRejectedUploadPreservesSelectionAndAllowsRetry(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 390, 844, "")
	fixture.openIsolatedFiles(t, tab)

	const name = "upload-draft.txt"
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, name, nil)}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	eventually(t, tab, `(() => {
		const status = document.querySelector('[data-upload-status]');
		const input = document.querySelector('#file-upload');
		return status?.getClientRects().length > 0 && status.textContent.includes('The selected file is invalid') &&
			status.getAttribute('role') === 'status' && status.getAttribute('aria-live') === 'polite' &&
			input.files.length === 1 && input.files[0].name === 'upload-draft.txt' && input.files[0].size === 0 &&
			!input.disabled && !document.querySelector('.file-upload-form button[type="submit"]').disabled;
	})()`, "rejected upload did not show feedback and preserve the selected file for correction")

	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, name, []byte("corrected upload content"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	click(t, tab, "[data-upload-ack]")
	eventuallyWithin(t, tab, visibleDownloadExpr(name), "corrected upload was not listed", 15*time.Second)
	_ = eval[bool](t, tab, `(() => {
		const link = [...document.querySelectorAll('a')].find(a => a.getClientRects().length > 0 && a.textContent.trim().endsWith('upload-draft.txt'));
		fetch(link.href).then(r => r.text()).then(text => { window.uploadRetryContentOK = text === 'corrected upload content'; }).catch(() => { window.uploadRetryContentOK = false; });
		return true;
	})()`)
	eventually(t, tab, `window.uploadRetryContentOK === true`, "corrected upload content was not preserved")
}
