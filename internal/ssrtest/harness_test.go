//go:build browser

package ssrtest

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const (
	fixturePassword    = "playwright-password-123"
	fixtureOwnerEmail  = "playwright@example.com"
	fixtureMemberEmail = "playwright-member@example.com"
	fixtureNone        = 0
	actionWait         = 5 * time.Second
	navigationWait     = 15 * time.Second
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

type browserFixture struct{ browser playwright.Browser }

func newFixture(t *testing.T, _ int) *browserFixture {
	t.Helper()
	pw, err := playwright.Run()
	if err != nil {
		t.Fatalf("start Playwright: %v", err)
	}
	t.Cleanup(func() { _ = pw.Stop() })
	opts := playwright.BrowserTypeLaunchOptions{}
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
		opts.ExecutablePath = &path
	}
	browser, err := pw.Chromium.Launch(opts)
	if err != nil {
		t.Fatalf("start Chrome: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })
	return &browserFixture{browser: browser}
}

func (f *browserFixture) newTab(t *testing.T, width, height int64, colorScheme string) playwright.Page {
	t.Helper()
	opts := playwright.BrowserNewContextOptions{
		Viewport:      &playwright.Size{Width: int(width), Height: int(height)},
		ReducedMotion: playwright.ReducedMotionReduce,
	}
	if colorScheme != "" {
		scheme := playwright.ColorScheme(colorScheme)
		opts.ColorScheme = &scheme
	}
	ctx, err := f.browser.NewContext(opts)
	must(t, err)
	t.Cleanup(func() { _ = ctx.Close() })
	ctx.SetDefaultTimeout(float64(actionWait.Milliseconds()))
	ctx.SetDefaultNavigationTimeout(float64(navigationWait.Milliseconds()))
	tab, err := ctx.NewPage()
	must(t, err)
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
	deadline := time.Now().Add(120 * time.Second)
	client := &http.Client{Timeout: 10 * time.Second}
	for time.Now().Before(deadline) {
		response, err := client.Get(url)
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

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func navigate(t *testing.T, tab playwright.Page, url string) {
	t.Helper()
	_, err := tab.Goto(url)
	if err != nil {
		t.Fatalf("navigate: %v%s", err, pageSummary(tab))
	}
}

func reload(t *testing.T, tab playwright.Page) {
	t.Helper()
	_, err := tab.Reload()
	if err != nil {
		t.Fatalf("reload: %v%s", err, pageSummary(tab))
	}
}

func disableJS(t *testing.T, tab playwright.Page) {
	t.Helper()
	session, err := tab.Context().NewCDPSession(tab)
	must(t, err)
	_, err = session.Send("Emulation.setScriptExecutionDisabled", map[string]interface{}{"value": true})
	must(t, err)
}

func eval[T any](t *testing.T, tab playwright.Page, expr string) T {
	t.Helper()
	value, err := tab.Evaluate(expr)
	if err != nil {
		t.Fatalf("evaluate %q: %v", expr, err)
	}
	data, err := json.Marshal(value)
	must(t, err)
	var result T
	must(t, json.Unmarshal(data, &result))
	return result
}

func eventually(t *testing.T, tab playwright.Page, expr, message string) {
	t.Helper()
	eventuallyWithin(t, tab, expr, message, actionWait)
}

func eventuallyWithin(t *testing.T, tab playwright.Page, expr, message string, wait time.Duration) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for {
		value, err := tab.Evaluate(expr)
		if err == nil && value == true {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s (predicate %s, last error %v)%s", message, expr, err, pageSummary(tab))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitVisible(t *testing.T, tab playwright.Page, selector string) {
	t.Helper()
	expr := fmt.Sprintf(`(() => { const node = document.querySelector(%s); return !!node && node.getClientRects().length > 0 && getComputedStyle(node).visibility !== "hidden"; })()`, jsString(selector))
	eventuallyWithin(t, tab, expr, "element not visible: "+selector, navigationWait)
}

func fill(t *testing.T, tab playwright.Page, selector, value string) {
	t.Helper()
	must(t, tab.Locator(selector).Fill(value))
}

func click(t *testing.T, tab playwright.Page, selector string) {
	t.Helper()
	eval[any](t, tab, `window.__bt = 1`)
	must(t, tab.Locator(selector).Click(playwright.LocatorClickOptions{NoWaitAfter: playwright.Bool(true)}))
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		marker, err := tab.Evaluate(`window.__bt === 1`)
		if err != nil || marker != true {
			eventuallyWithin(t, tab, `document.body !== null`, "navigation did not start loading", navigationWait)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func acceptDialogs(tab playwright.Page) {
	tab.OnDialog(func(dialog playwright.Dialog) { _ = dialog.Accept() })
}

func jsString(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func pageSummary(tab playwright.Page) string {
	location := tab.URL()
	text, _ := tab.Evaluate(`document.body ? document.body.innerText.slice(0, 600) : ""`)
	diag, _ := tab.Evaluate(`(() => {
		const pending = performance.getEntriesByType('resource').filter(e => e.responseEnd === 0).map(e => e.name + ' [dur=' + e.duration + ']');
		const sheets = Array.from(document.styleSheets).map(s => s.href + ' rules=' + (() => { try { return s.cssRules.length; } catch (e) { return 'ERR:' + e.message; } })());
		const links = Array.from(document.querySelectorAll('link[rel="stylesheet"]')).map(l => l.rel + ' ' + l.href + ' media=' + l.media);
		const scripts = Array.from(document.querySelectorAll('script[src]')).map(s => s.src + ' type=' + s.type);
		return 'readyState=' + document.readyState + ' pendingResources=' + JSON.stringify(pending) + ' sheets=' + JSON.stringify(sheets) + ' links=' + JSON.stringify(links) + ' scripts=' + JSON.stringify(scripts);
	})()`)
	return fmt.Sprintf("\n  page: %s\n  text: %q\n  diag: %v", location, text, diag)
}
