//go:build browser

package browsertest

import (
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXPendingFileCopyReturnsFromFilteredList(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "copy-context.txt", []byte("synthetic copy"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	grantKeyboardActivate(t, tab, "[data-upload-ack]", kb.Enter)
	eventuallyWithin(t, tab, visibleDownloadExpr("copy-context.txt"), "source file was not listed", 15*time.Second)
	navigate(t, tab, workspace+"/files?q=copy-context")
	eventually(t, tab, visibleDownloadExpr("copy-context.txt"), "filtered source file was not listed")
	copyPath := eval[string](t, tab, `(() => { const row = [...document.querySelectorAll('tr')].find(x => x.textContent.includes('copy-context.txt')); return row?.querySelector('a[href*="/copy"]')?.getAttribute('href') || ''; })()`)
	if copyPath == "" {
		t.Fatal("copy action was not available")
	}
	openCopy := func() {
		grantKeyboardActivate(t, tab, `li.list-row:has(a[href="`+copyPath+`"]) summary`, kb.Enter)
		grantKeyboardActivate(t, tab, `li.list-row a[href="`+copyPath+`"]`, kb.Enter)
		eventually(t, tab, `document.querySelector('input[name="operationId"]') !== null`, "copy review did not open")
	}
	openCopy()
	grantKeyboardActivate(t, tab, `a[href="`+workspace+`/files?q=copy-context"]`, kb.Enter)
	eventually(t, tab, `location.pathname === `+jsString(workspace+"/files")+` && new URLSearchParams(location.search).get('q') === 'copy-context' && `+visibleDownloadExpr("copy-context.txt"), "Cancel did not restore the filtered list")
	openCopy()
	eval[any](t, tab, `history.back()`)
	eventually(t, tab, `location.pathname === `+jsString(workspace+"/files")+` && new URLSearchParams(location.search).get('q') === 'copy-context' && `+visibleDownloadExpr("copy-context.txt"), "Back did not restore the filtered list")
	openCopy()
	grantKeyboardActivate(t, tab, `button[type="submit"]`, kb.Enter)
	eventually(t, tab, `document.querySelector('[role="status"]')?.textContent.includes("File copied successfully.") && document.querySelector('a[href$="/content"]')?.textContent.includes("copy-context.txt")`, "copy success did not show the result download")
	grantKeyboardActivate(t, tab, `a[href="`+workspace+`/files?q=copy-context"]`, kb.Enter)
	eventually(t, tab, `location.pathname === `+jsString(workspace+"/files")+` && new URLSearchParams(location.search).get('q') === 'copy-context'`, "copy did not return to the filtered list")
	eventually(t, tab, `[...document.querySelectorAll('li.list-row')].filter(x => x.textContent.includes('copy-context.txt')).length === 2`, "copied file was not listed")
}
