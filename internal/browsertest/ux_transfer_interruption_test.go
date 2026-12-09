//go:build browser

package browsertest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestUXUploadInterruptedAfterBodyBytesCanRetry(t *testing.T) {
	fixture := newFixture(t)
	target, err := url.Parse(fixture.baseURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	transferred := make(chan int, 1)
	var interrupted atomic.Bool
	var allowRetry atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/operation") && !allowRetry.Load() {
			buf := make([]byte, 32<<10)
			n, err := io.ReadFull(r.Body, buf)
			if err != nil {
				if interrupted.CompareAndSwap(false, true) {
					transferred <- n
				}
				return
			}
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				if interrupted.CompareAndSwap(false, true) {
					transferred <- 0
				}
				return
			}
			if interrupted.CompareAndSwap(false, true) {
				transferred <- n
			}
			_ = conn.Close()
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	tab := fixture.newTab(t, 1280, 900, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	run(t, tab, chromedp.Navigate(server.URL+workspace+"/files"))
	waitVisible(t, tab, "#file-upload")
	eventually(t, tab, `!document.getElementById("file-upload").disabled`, "upload recovery did not finish")
	const name = "interrupted-transfer.txt"
	const size = 1 << 20
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, name, []byte(strings.Repeat("x", size)))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	select {
	case n := <-transferred:
		if n != 32<<10 {
			t.Fatalf("proxy received %d body bytes before interruption; want %d", n, 32<<10)
		}
		t.Logf("interrupted browser upload after proxy received %d body bytes", n)
	case <-time.After(actionWait):
		t.Fatal("proxy did not receive upload body bytes")
	}
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("outcome unknown")`, "interrupted transfer did not report unknown outcome")
	allowRetry.Store(true)
	click(t, tab, "[data-upload-check]")
	eventually(t, tab, `!document.getElementById("file-upload").disabled && !document.querySelector('.file-upload-form button[type="submit"]').disabled`, "checking the pending operation did not enable retry")
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	click(t, tab, "[data-upload-ack]")
	eventuallyWithin(t, tab, `[...document.querySelectorAll("li.list-row")].filter(x => x.textContent.includes("interrupted-transfer.txt")).length === 1`, "retry did not produce exactly one file", 15*time.Second)
	_ = eval[bool](t, tab, `(() => {
		const row = [...document.querySelectorAll("li.list-row")].find(x => x.textContent.includes("interrupted-transfer.txt"));
		const link = [...row.querySelectorAll("a")].find(a => a.textContent.trim().endsWith("interrupted-transfer.txt"));
		fetch(link.href).then(r => r.text()).then(text => { window.transferContentOK = text.length === 1048576 && /^x+$/.test(text); }).catch(() => { window.transferContentOK = false; });
		return true;
	})()`)
	eventually(t, tab, `window.transferContentOK === true`, "retried file content was lost or corrupted")
}
