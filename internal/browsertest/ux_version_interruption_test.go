//go:build browser

package browsertest

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

type interruptedVersionBody struct {
	io.ReadCloser
	remaining int64
	release   <-chan struct{}
}

func (b *interruptedVersionBody) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		<-b.release
		return 0, errors.New("fixture interrupted version download")
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.ReadCloser.Read(p)
	b.remaining -= int64(n)
	return n, err
}

func TestUXVersionDownloadInterruptedCanRetry(t *testing.T) {
	fixture := newFixture(t)
	target, err := url.Parse(fixture.baseURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.FlushInterval = -1
	var versionPath atomic.Value
	versionPath.Store("")
	var interrupt atomic.Bool
	interrupt.Store(true)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseTransfer := func() { releaseOnce.Do(func() { close(release) }) }
	proxy.ModifyResponse = func(response *http.Response) error {
		if interrupt.Load() && response.Request.URL.Path == versionPath.Load().(string) && response.StatusCode == http.StatusOK {
			response.Body = &interruptedVersionBody{ReadCloser: response.Body, remaining: 32 << 10, release: release}
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	defer releaseTransfer()

	tab := fixture.newTab(t, 1280, 900, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	run(t, tab, chromedp.Navigate(server.URL+workspace+"/files"))
	waitVisible(t, tab, "#file-upload")
	eventually(t, tab, `!document.getElementById("file-upload").disabled`, "upload recovery did not finish")
	const filename = "version-interrupted.txt"
	content := strings.Repeat("retained version content\n", 16384)
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, filename, []byte(content))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	click(t, tab, "[data-upload-ack]")
	eventuallyWithin(t, tab, visibleDownloadExpr(filename), "uploaded file was not listed", 15*time.Second)
	historyPath := eval[string](t, tab, `(() => { const row = [...document.querySelectorAll("tr")].find(x => x.textContent.includes("version-interrupted.txt")); return row?.querySelector('a[href$="/versions"]')?.getAttribute("href") || ""; })()`)
	if historyPath == "" {
		t.Fatal("version history action was not available")
	}
	grantKeyboardActivate(t, tab, `tr.list-row:has(a[href="`+historyPath+`"]) summary`, kb.Enter)
	grantKeyboardActivate(t, tab, `tr.list-row a[href="`+historyPath+`"]`, kb.Enter)
	waitVisible(t, tab, "#file-upload")
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "replacement.txt", []byte("newer version"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	click(t, tab, "[data-upload-ack]")
	eventuallyWithin(t, tab, `document.body.textContent.includes("Version 1") && document.body.textContent.includes("Version 2")`, "version history did not retain both versions", 15*time.Second)
	path := eval[string](t, tab, `([...document.querySelectorAll('a')].find(a => a.textContent.trim() === 'Version 1')?.getAttribute('href')) || ''`)
	if path == "" {
		t.Fatal("original version download was not available")
	}
	versionPath.Store(path)

	downloads := t.TempDir()
	events := make(chan *browser.EventDownloadProgress, 128)
	if err := chromedp.Listen(tab, func(event any) {
		if progress, ok := event.(*browser.EventDownloadProgress); ok {
			select {
			case events <- progress:
			default:
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	enabled := true
	call(t, tab, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow, DownloadPath: downloads, EventsEnabled: &enabled})
	selector := `a[href="` + path + `"]`
	grantKeyboardActivate(t, tab, selector, kb.Enter)
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	waitProgress := func(state browser.DownloadProgressState, requireBytes bool) *browser.EventDownloadProgress {
		t.Helper()
		for {
			select {
			case event := <-events:
				if event.State == state && (!requireBytes || event.ReceivedBytes > 0) {
					return event
				}
				if requireBytes && event.State == browser.DownloadProgressStateCanceled {
					t.Fatal("download canceled before the browser reported receiving bytes")
				}
			case <-timer.C:
				t.Fatalf("download did not reach %s", state)
			}
		}
	}
	progress := waitProgress(browser.DownloadProgressStateInProgress, true)
	if progress.ReceivedBytes >= float64(len(content)) {
		t.Fatalf("browser received %v bytes before interruption; expected a partial download", progress.ReceivedBytes)
	}
	releaseTransfer()
	waitProgress(browser.DownloadProgressStateCanceled, false)
	entries, err := os.ReadDir(downloads)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("canceled download left files: %v", entries)
	}
	interrupt.Store(false)
	grantKeyboardActivate(t, tab, selector, kb.Enter)
	waitProgress(browser.DownloadProgressStateCompleted, false)
	data, err := os.ReadFile(filepath.Join(downloads, filename))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Fatal("retried version contents differ from the original")
	}
}
