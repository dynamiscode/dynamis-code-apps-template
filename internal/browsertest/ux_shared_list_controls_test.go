//go:build browser

package browsertest

import (
	"net/url"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestFileListPageSizeAndViewerFilterChip(t *testing.T) {
	fixture := newFixture(t)
	owner := fixture.newTab(t, 1280, 900, "")
	workspace := openFiles(t, owner)
	for _, file := range []struct{ name, content string }{
		{"controls-a.txt", "hello world"},
		{"controls-b.txt", "hello world"},
		{"controls-c.txt", "hello world"},
		{"controls-short.txt", "short"},
	} {
		run(t, owner, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, file.name, []byte(file.content))}))
		grantKeyboardActivate(t, owner, `.file-upload-form button[type="submit"]`, kb.Enter)
		waitVisible(t, owner, "[data-upload-ack]")
		grantKeyboardActivate(t, owner, "[data-upload-ack]", kb.Enter)
		eventuallyWithin(t, owner, visibleDownloadExpr(file.name), "uploaded file was not listed", 15*time.Second)
	}

	query := url.Values{"q": {"controls"}, "filter": {"size:equals:11"}, "limit": {"2"}, "sort": {"original_name"}}
	navigate(t, owner, workspace+"/files?"+query.Encode())
	eventually(t, owner, visibleDownloadExpr("controls-a.txt")+` && `+visibleDownloadExpr("controls-b.txt")+` && !`+visibleDownloadExpr("controls-c.txt"), "filtered first page did not respect page size")
	run(t, owner, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "unsent.txt", []byte("draft"))}))
	grantKeyboardActivate(t, owner, ".list-page-size summary", kb.Enter)
	grantKeyboardActivate(t, owner, `.list-page-size a[href*="limit=10"]`, kb.Enter)
	eventually(t, owner, `(() => {
		const p = new URLSearchParams(location.search), upload = document.querySelector('#file-upload');
		return p.get('limit') === '10' && p.get('q') === 'controls' && p.get('filter') === 'size:equals:11' &&
			p.get('sort') === 'original_name' &&
			upload?.files.length === 1 && upload.files[0].name === 'unsent.txt' &&
			`+visibleDownloadExpr("controls-a.txt")+` && `+visibleDownloadExpr("controls-b.txt")+` &&
			`+visibleDownloadExpr("controls-c.txt")+` && !`+visibleDownloadExpr("controls-short.txt")+`;
	})()`, "page size lost the filter, sort, search, upload draft, or matching files")

	viewer := fixture.inviteMember(t, owner, workspace, "controls-viewer@example.com", "viewer")
	query.Set("limit", "10")
	navigate(t, viewer, workspace+"/files?"+query.Encode())
	eventually(t, viewer, `document.querySelector('.list-filter-chip-remove') !== null && `+visibleDownloadExpr("controls-a.txt")+` && !`+visibleDownloadExpr("controls-short.txt"), "viewer did not receive the filtered list")
	if eval[bool](t, viewer, `!!document.querySelector('form[data-file-upload], input[type="file"]')`) {
		t.Fatal("viewer received upload controls")
	}
	grantKeyboardActivate(t, viewer, ".list-filter-chip-remove", kb.Enter)
	eventually(t, viewer, `(() => {
		const p = new URLSearchParams(location.search);
		return !p.has('filter') && p.get('q') === 'controls' && p.get('limit') === '10' &&
			p.get('sort') === 'original_name' &&
			!document.querySelector('.list-filter-chip') && !document.querySelector('form[data-file-upload]') &&
			`+visibleDownloadExpr("controls-a.txt")+` && `+visibleDownloadExpr("controls-short.txt")+`;
	})()`, "keyboard chip removal lost list context, viewer restrictions, or unfiltered results")
}
