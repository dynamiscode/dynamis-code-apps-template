//go:build browser

package browsertest

import (
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestFileFilterSortHistoryPreservesUploadDraft(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	for _, file := range []struct{ name, content string }{
		{"history-match.txt", "hello world"},
		{"history-other.txt", "short"},
	} {
		run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, file.name, []byte(file.content))}))
		grantKeyboardActivate(t, tab, `.file-upload-form button[type="submit"]`, kb.Enter)
		waitVisible(t, tab, "[data-upload-ack]")
		grantKeyboardActivate(t, tab, "[data-upload-ack]", kb.Enter)
		eventuallyWithin(t, tab, visibleDownloadExpr(file.name), "uploaded fixture was not listed", 15*time.Second)
	}

	grantKeyboardActivate(t, tab, "#list-filter-add summary", kb.Enter)
	grantKeyboardActivate(t, tab, `#list-filter-add [data-filter-field="size"]`, kb.Enter)
	waitVisible(t, tab, "#list-filter-value")
	run(t, tab, chromedp.Focus("#list-filter-value"), chromedp.KeyEvent("11"))
	grantKeyboardActivate(t, tab, `.client-add-step button[type="submit"]`, kb.Enter)
	eventually(t, tab, `new URLSearchParams(location.search).get('filter_field') === 'size' && new URLSearchParams(location.search).get('filter_op') === 'equals' && new URLSearchParams(location.search).get('filter_value') === '11' && document.querySelector('.list-filter-chip') && `+visibleDownloadExpr("history-match.txt")+` && !`+visibleDownloadExpr("history-other.txt"), "size filter did not restrict files")

	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "draft-upload.txt", []byte("unsent draft"))}))
	run(t, tab, chromedp.Focus("#list-search"), chromedp.KeyEvent("history"))
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'history' && `+visibleDownloadExpr("history-match.txt"), "search did not update filtered files")
	grantKeyboardActivate(t, tab, `th[data-column="original_name"] a`, kb.Enter)

	assertState := func(sorted bool) {
		t.Helper()
		wantSort := "false"
		if sorted {
			wantSort = "true"
		}
		eventually(t, tab, `(() => {
			const params = new URLSearchParams(location.search);
			const upload = document.querySelector('#file-upload');
			return location.pathname === `+jsString(workspace+"/files")+` &&
				params.get('filter') === 'size:equals:11' && params.get('q') === 'history' &&
				(params.get('sort') === 'original_name') === `+wantSort+` &&
				document.querySelector('#list-search')?.value === 'history' &&
				document.querySelector('.list-filter-chip')?.textContent.includes('11') &&
				upload?.files.length === 1 && upload.files[0].name === 'draft-upload.txt' &&
				`+visibleDownloadExpr("history-match.txt")+` && !`+visibleDownloadExpr("history-other.txt")+`;
		})()`, "history lost the filter, search, results, sort, or selected upload")
	}
	assertState(true)
	eval[any](t, tab, `history.back()`)
	assertState(false)
	eval[any](t, tab, `history.forward()`)
	assertState(true)
}
