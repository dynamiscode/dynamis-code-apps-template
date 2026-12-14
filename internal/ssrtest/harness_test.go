//go:build browser

package ssrtest

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const (
	fixturePassword    = "playwright-password-123"
	fixtureOwnerEmail  = "playwright@example.com"
	fixtureMemberEmail = "playwright-member@example.com"
	fixtureNone        = 0
	actionWait         = 5 * time.Second
	navigationWait     = 15 * time.Second
	tabLifetime        = 2 * time.Minute
)

var repoRoot, binaryDir string

func TestMain(m *testing.M) {
	var err error
	repoRoot, err = filepath.Abs("../..")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binaryDir, err = os.MkdirTemp("", "ssrtest-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(binaryDir, "server"), "./cmd/server")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build browser server: %v\n%s", err, out)
		os.RemoveAll(binaryDir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(binaryDir)
	os.Exit(code)
}

type browserFixture struct{ allocCtx context.Context }

func newFixture(t *testing.T, _ int) *browserFixture {
	t.Helper()
	opts := []chromedp.ExecAllocatorOption{
		chromedp.Flag("headless", true), chromedp.NoSandbox, chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck, chromedp.WindowSize(1280, 900),
	}
	path := os.Getenv("CHROME_PATH")
	if path == "" {
		for _, candidate := range []string{"/opt/google/chrome/chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
			if _, err := os.Stat(candidate); err == nil {
				path = candidate
				break
			}
		}
	}
	if path != "" {
		opts = append(opts, chromedp.ExecPath(path))
	}
	allocator, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	t.Cleanup(cancel)
	return &browserFixture{allocCtx: allocator}
}

func (f *browserFixture) newTab(t *testing.T, width, height int64, colorScheme string) context.Context {
	t.Helper()
	tab, cancel := chromedp.NewContext(f.allocCtx)
	t.Cleanup(cancel)
	if err := chromedp.Do(tab); err != nil {
		t.Fatalf("start Chrome: %v", err)
	}
	tab, cancelTimeout := context.WithTimeout(tab, tabLifetime)
	t.Cleanup(cancelTimeout)
	features := []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: "reduce"}}
	if colorScheme != "" {
		features = append(features, &emulation.MediaFeature{Name: "prefers-color-scheme", Value: colorScheme})
	}
	run(t, tab, chromedp.EmulateViewport(width, height))
	call(t, tab, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: features})
	return tab
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func waitReady(url string) error {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		response, err := http.Get(url)
		if err == nil {
			response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("server not ready at %s", url)
}

func run(t *testing.T, tab context.Context, steps ...chromedp.Action[chromedp.Void]) {
	t.Helper()
	deadline := time.Now().Add(actionWait)
	for {
		// Per-attempt budget is navigationWait, not actionWait: Navigate and
		// Reload wait for the document load event, which under vite-dev cold
		// compile (first styles.css variant + client module graph) exceeds
		// 5s (same latency as the click() readyState gate above). The retry
		// deadline for missing-node polls stays actionWait.
		ctx, cancel := context.WithTimeout(tab, navigationWait)
		err := chromedp.Do(ctx, steps...)
		cancel()
		if err == nil {
			return
		}
		if strings.Contains(err.Error(), "Could not find node") && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		t.Fatalf("browser action: %v%s", err, pageSummary(tab))
	}
}

func call[P, R any](t *testing.T, tab context.Context, command cdp.Command[P, R], params P) R {
	t.Helper()
	// navigationWait: protocol commands can stall past 5s while the tab is
	// busy with vite-dev cold-compile work (see run()).
	ctx, cancel := context.WithTimeout(tab, navigationWait)
	defer cancel()
	result, err := chromedp.Run[R](ctx, func(ctx context.Context, target *chromedp.Target) (R, error) {
		return cdp.Call(ctx, target, command, params)
	})
	if err != nil {
		t.Fatalf("protocol command: %v", err)
	}
	return result
}

func eval[T any](t *testing.T, tab context.Context, expr string, opts ...chromedp.EvaluateOption) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(tab, actionWait)
	defer cancel()
	value, err := chromedp.Run(ctx, chromedp.Evaluate[T](expr, opts...))
	if err != nil {
		t.Fatalf("evaluate %q: %v", expr, err)
	}
	return value
}

func eventually(t *testing.T, tab context.Context, expr, message string) {
	t.Helper()
	eventuallyWithin(t, tab, expr, message, actionWait)
}

func eventuallyWithin(t *testing.T, tab context.Context, expr, message string, wait time.Duration) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for {
		ok, err := chromedp.Run(tab, chromedp.Evaluate[bool](expr))
		if err == nil && ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s (predicate %s, last error %v)%s", message, expr, err, pageSummary(tab))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitVisible(t *testing.T, tab context.Context, selector string) {
	t.Helper()
	expr := fmt.Sprintf(`(() => { const node = document.querySelector(%s); return !!node && node.getClientRects().length > 0 && getComputedStyle(node).visibility !== "hidden"; })()`, jsString(selector))
	eventuallyWithin(t, tab, expr, "element not visible: "+selector, navigationWait)
}

func fill(t *testing.T, tab context.Context, selector, value string) {
	t.Helper()
	textControl := eval[bool](t, tab, fmt.Sprintf(`(() => {
		const el = document.querySelector(%s);
		if (el instanceof HTMLTextAreaElement || (el instanceof HTMLInputElement && ["text", "search", "url", "tel", "email", "password"].includes(el.type))) {
			el.focus(); el.select(); return true;
		}
		el.value = ""; return false;
	})()`, jsString(selector)))
	if textControl {
		run(t, tab, chromedp.KeyEvent(kb.Backspace), chromedp.SendKeys(selector, value))
		return
	}
	run(t, tab, chromedp.SendKeys(selector, value))
}

func click(t *testing.T, tab context.Context, selector string) {
	t.Helper()
	eval[any](t, tab, `window.__bt = 1`)
	run(t, tab, chromedp.Click(selector))
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(tab, time.Second)
		marker, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`window.__bt === 1`))
		cancel()
		if err != nil || !marker {
			// Navigation committed (marker gone / context replaced). Do NOT
			// gate on readyState==="complete": under vite-dev the load event
			// waits on first-transform of the per-route styles.css variant
			// and the client module graph, which took >5s and, in one run,
			// >15s (pageSummary diag: readyState=loading, stylesheet pending,
			// body already rendered) — dev-compile latency, not app
			// readiness. Browsersmoke's click likewise waits only for the
			// caller's own pathname/visibility predicates. Here we wait only
			// for the new document's body to exist; callers then poll their
			// assertions (eventually/waitVisible) as before.
			eventuallyWithin(t, tab, `document.body !== null`, "navigation did not start loading", navigationWait)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func acceptDialogs(tab context.Context) {
	_ = chromedp.Listen(tab, func(ev any) {
		if _, ok := ev.(*page.EventJavascriptDialogOpening); ok {
			go func() {
				_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
					return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: true})
				})
			}()
		}
	})
}

func jsString(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func pageSummary(tab context.Context) string {
	ctx, cancel := context.WithTimeout(tab, 2*time.Second)
	defer cancel()
	location, _ := chromedp.Run(ctx, chromedp.Location())
	text, _ := chromedp.Run(ctx, chromedp.Evaluate[string](`document.body ? document.body.innerText.slice(0, 600) : ""`))
	diag, _ := chromedp.Run(ctx, chromedp.Evaluate[string](`(() => {
		const pending = performance.getEntriesByType('resource').filter(e => e.responseEnd === 0).map(e => e.name + ' [dur=' + e.duration + ']');
		const sheets = Array.from(document.styleSheets).map(s => s.href + ' rules=' + (() => { try { return s.cssRules.length; } catch (e) { return 'ERR:' + e.message; } })());
		const links = Array.from(document.querySelectorAll('link[rel="stylesheet"]')).map(l => l.rel + ' ' + l.href + ' media=' + l.media);
		const scripts = Array.from(document.querySelectorAll('script[src]')).map(s => s.src + ' type=' + s.type);
		return 'readyState=' + document.readyState + ' pendingResources=' + JSON.stringify(pending) + ' sheets=' + JSON.stringify(sheets) + ' links=' + JSON.stringify(links) + ' scripts=' + JSON.stringify(scripts);
	})()`))
	return fmt.Sprintf("\n  page: %s\n  text: %q\n  diag: %s", location, text, diag)
}
