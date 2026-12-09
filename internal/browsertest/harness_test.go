//go:build browser

// Package browsertest drives a bootstrapped local server in headless Chrome
// through chromedp. It replaces the Playwright and Selenium browser suites.
// Run it with: go test -tags browser ./internal/browsertest
package browsertest

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

//go:embed axe.min.js
var axeSource string

const (
	fixturePassword    = "playwright-password-123"
	fixtureMemberPass  = "playwright-member-password-123"
	fixtureOwnerEmail  = "playwright@example.com"
	fixtureMemberEmail = "playwright-member@example.com"
	actionWait         = 5 * time.Second
	tabLifetime        = 2 * time.Minute
)

var (
	repoRoot         string
	binaryDir        string
	seededDB         []byte
	chromeCandidates = []string{
		"/opt/google/chrome/chrome",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	}
)

func TestMain(m *testing.M) {
	var err error
	repoRoot, err = filepath.Abs("../..")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binaryDir, err = os.MkdirTemp("", "browsertest-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	build := exec.Command("go", "build", "-o", binaryDir, "./cmd/server", "./cmd/bootstrap-admin", "./internal/browsertest/seedmember")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build browser fixtures: %v\n%s", err, out)
		os.RemoveAll(binaryDir)
		os.Exit(1)
	}
	if os.Getenv("DCS_BROWSER_LINUX") == "1" {
		linuxBuild := exec.Command("go", "build", "-o", filepath.Join(binaryDir, "server-linux"), "./cmd/server")
		linuxBuild.Dir = repoRoot
		linuxBuild.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
		if out, err := linuxBuild.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "build Linux browser server: %v\n%s", err, out)
			os.RemoveAll(binaryDir)
			os.Exit(1)
		}
	}
	oidcBuild := exec.Command("go", "build", "-tags", "oidcfixture", "-o", filepath.Join(binaryDir, "oidc-fixture"), "./internal/web/testdata/oidcfixture")
	oidcBuild.Dir = repoRoot
	if out, err := oidcBuild.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build oidc-fixture: %v\n%s", err, out)
		os.RemoveAll(binaryDir)
		os.Exit(1)
	}
	seedPath := filepath.Join(binaryDir, "seed.db")
	seedBase := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + binaryDir, "TMPDIR=" + binaryDir,
		"DATABASE_DRIVER=sqlite", "SQLITE_PATH=" + seedPath, "STORAGE_DRIVER=local",
		"STORAGE_LOCAL_PATH=" + filepath.Join(binaryDir, "seed-files"), "BOOTSTRAP_ADMIN_PASSWORD=" + fixturePassword}
	err = runTool(binaryDir, seedBase, "bootstrap-admin", "-email", fixtureOwnerEmail, "-workspace", "UI Baselines")
	if err == nil {
		seedEnv := append(append([]string{}, seedBase...),
			"PLAYWRIGHT_EMAIL="+fixtureOwnerEmail, "PLAYWRIGHT_MEMBER_EMAIL="+fixtureMemberEmail,
			"PLAYWRIGHT_MEMBER_PASSWORD="+fixtureMemberPass, "PLAYWRIGHT_SQLITE_PATH="+seedPath)
		err = runTool(binaryDir, seedEnv, "seedmember")
	}
	if err == nil {
		seededDB, err = os.ReadFile(seedPath)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "seed browser fixtures: %v\n", err)
		os.RemoveAll(binaryDir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(binaryDir)
	os.Exit(code)
}

type fixtureRole uint8

const fixtureNone fixtureRole = 0

const (
	fixtureMain fixtureRole = 1 << iota
	fixtureMembers
	fixtureOIDC
	fixtureSetup
	fixtureUX
)

type browserFixture struct {
	baseURL, membersURL, membersDBFile, appDBFile string
	oidcURL, setupURL, uxURL                      string
	allocCtx                                      context.Context
	serverLog                                     *bytes.Buffer
}

type fixtureContextKey struct{}

func newFixture(t *testing.T, roles ...fixtureRole) *browserFixture {
	t.Helper()
	requested := fixtureMain
	if len(roles) != 0 {
		requested = 0
		for _, role := range roles {
			requested |= role
		}
	}
	f := &browserFixture{}
	cleanup, err := f.startFixtures(requested)
	if err != nil {
		t.Fatalf("browsertest fixtures: %v", err)
	}
	t.Cleanup(func() {
		cleanup()
		if t.Failed() && f.serverLog != nil {
			t.Logf("--- main server log ---\n%s", f.serverLog.String())
		}
	})
	return f
}

func TestFixtureIsolationFirst(t *testing.T) {
	t.Parallel()
	f := newFixture(t, fixtureMain, fixtureMembers)
	checkFixtureIsolation(t, f)
}

func TestFixtureIsolationSecond(t *testing.T) {
	t.Parallel()
	f := newFixture(t, fixtureMain, fixtureMembers)
	checkFixtureIsolation(t, f)
}

func TestFixtureIsolationConcurrent(t *testing.T) {
	first := newFixture(t, fixtureMain, fixtureMembers)
	second := newFixture(t, fixtureMain, fixtureMembers)
	checkFixtureIsolation(t, first)

	for _, path := range []string{second.appDBFile, second.membersDBFile} {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		var markers int
		if err := db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE title = 'fixture isolation marker'`).Scan(&markers); err != nil {
			t.Fatal(err)
		}
		if markers != 0 {
			t.Fatalf("%s: other fixture left %d notifications", path, markers)
		}
	}
	for _, f := range []*browserFixture{first, second} {
		tab := f.newTab(t, 800, 600, "")
		navigate(t, tab, "/health/ready")
		if got := eval[string](t, tab, "location.origin"); got != f.baseURL {
			t.Fatalf("tab origin = %q, want %q", got, f.baseURL)
		}
	}
}

func checkFixtureIsolation(t *testing.T, f *browserFixture) {
	t.Helper()
	for _, path := range []string{f.appDBFile, f.membersDBFile} {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		var owners, markers int
		if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE email = ?`, fixtureOwnerEmail).Scan(&owners); err != nil {
			t.Fatal(err)
		}
		if owners != 1 {
			t.Fatalf("%s: seeded owner count = %d", path, owners)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE title = 'fixture isolation marker'`).Scan(&markers); err != nil {
			t.Fatal(err)
		}
		if markers != 0 {
			t.Fatalf("%s: previous test left %d notifications", path, markers)
		}
		result, err := db.Exec(`INSERT INTO notifications (user_id, workspace_id, notification_type, title, body, created_at)
			SELECT u.id, wm.workspace_id, 'system', 'fixture isolation marker', 'marker', strftime('%Y-%m-%dT%H:%M:%fZ','now')
			FROM users u JOIN workspace_members wm ON wm.user_id = u.id WHERE u.email = ? LIMIT 1`, fixtureOwnerEmail)
		if err != nil {
			t.Fatal(err)
		}
		if count, err := result.RowsAffected(); err != nil || count != 1 {
			t.Fatalf("%s: inserted %d markers: %v", path, count, err)
		}
	}
}

// startFixtures creates independent servers, databases, and storage for one test.
func (f *browserFixture) startFixtures(roles fixtureRole) (func(), error) {
	dir, err := os.MkdirTemp("", "browsertest-")
	if err != nil {
		return nil, err
	}
	cleanups := []func(){func() { os.RemoveAll(dir) }}
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}
	fail := func(err error) (func(), error) {
		cleanup()
		return nil, err
	}

	appDB := filepath.Join(dir, "app.db")
	f.appDBFile = appDB
	membersDB := filepath.Join(dir, "members.db")
	f.membersDBFile = membersDB
	if roles&fixtureMain != 0 {
		if err := os.WriteFile(appDB, seededDB, 0o600); err != nil {
			return fail(err)
		}
	}
	if roles&fixtureMembers != 0 {
		if err := os.WriteFile(membersDB, seededDB, 0o600); err != nil {
			return fail(err)
		}
	}

	port, err := freePort()
	if err != nil {
		return fail(err)
	}
	serverHost, secure := "127.0.0.1", "false"
	if os.Getenv("DCS_BROWSER_LINUX") == "1" {
		serverHost, secure = "0.0.0.0", "true"
	}
	serverEnv := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir,
		"MULTI_WORKSPACE_ENABLED=true", "HTTP_SECURE=" + secure, "HTTP_REQUESTS_PER_MINUTE=10000", "HTTP_AUTH_REQUESTS_PER_MINUTE=1000",
		"WEBHOOK_ENCRYPTION_KEY=" + strings.Repeat("0", 64), "ENCRYPTION_KEY=",
		"SSL_CERT_FILE=" + os.Getenv("SSL_CERT_FILE"),
		"DATABASE_DRIVER=sqlite", "SQLITE_PATH=" + appDB, "STORAGE_DRIVER=local",
		"STORAGE_LOCAL_PATH=" + filepath.Join(dir, "files"), "HTTP_SSE_POLL_INTERVAL=1s",
		"HTTP_SSE_MAX_LIFETIME=5m", fmt.Sprintf("HTTP_ADDRESS=%s:%d", serverHost, port)}
	if os.Getenv("DCS_SMTP_HOST") != "" {
		serverEnv = append(serverEnv, fmt.Sprintf("APP_PUBLIC_URL=http://127.0.0.1:%d", port))
	}
	if roles&fixtureMain != 0 {
		server := exec.Command(filepath.Join(binaryDir, "server"))
		server.Env = serverEnv
		containerName := ""
		if os.Getenv("DCS_BROWSER_LINUX") == "1" {
			containerName = "dcs-browser-" + filepath.Base(dir)
			certDir := filepath.Dir(os.Getenv("SSL_CERT_FILE"))
			args := []string{"run", "--rm", "--name", containerName, "--add-host", "host.docker.internal:host-gateway",
				"-p", fmt.Sprintf("127.0.0.1:%d:%d", port, port), "-v", dir + ":" + dir,
				"-v", binaryDir + ":" + binaryDir + ":ro", "-v", certDir + ":" + certDir + ":ro"}
			for _, entry := range serverEnv {
				args = append(args, "-e", entry)
			}
			args = append(args, "postgres:16-alpine", filepath.Join(binaryDir, "server-linux"))
			server = exec.Command("docker", args...)
		}
		f.serverLog = &bytes.Buffer{}
		server.Stdout, server.Stderr = f.serverLog, f.serverLog
		if err := server.Start(); err != nil {
			return fail(err)
		}
		cleanups = append(cleanups, func() {
			if containerName != "" {
				_ = exec.Command("docker", "rm", "-f", containerName).Run()
			}
			_ = server.Process.Kill()
			_ = server.Wait()
		})
		f.baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
		if err := waitReady(f.baseURL + "/health/ready"); err != nil {
			cleanup()
			return nil, fmt.Errorf("%w: %s", err, f.serverLog.String())
		}
	}

	if roles&fixtureMembers != 0 {
		// The unkeyed server has no webhook encryption key, the state the admin pages explain.
		unkeyedPort, err := freePort()
		if err != nil {
			return fail(err)
		}
		unkeyedEnv := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir,
			"MULTI_WORKSPACE_ENABLED=true", "HTTP_SECURE=false", "HTTP_REQUESTS_PER_MINUTE=10000", "HTTP_AUTH_REQUESTS_PER_MINUTE=1000",
			"DATABASE_DRIVER=sqlite", "SQLITE_PATH=" + membersDB, "STORAGE_DRIVER=local",
			"STORAGE_LOCAL_PATH=" + filepath.Join(dir, "members-files"), "HTTP_SSE_POLL_INTERVAL=1s",
			"HTTP_SSE_MAX_LIFETIME=1m", fmt.Sprintf("HTTP_ADDRESS=127.0.0.1:%d", unkeyedPort)}
		unkeyed := exec.Command(filepath.Join(binaryDir, "server"))
		unkeyed.Env = unkeyedEnv
		unkeyed.Stdout, unkeyed.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
		if err := unkeyed.Start(); err != nil {
			return fail(err)
		}
		cleanups = append(cleanups, func() {
			_ = unkeyed.Process.Kill()
			_ = unkeyed.Wait()
		})
		f.membersURL = fmt.Sprintf("http://127.0.0.1:%d", unkeyedPort)
		if err := waitReady(f.membersURL + "/health/ready"); err != nil {
			return fail(err)
		}
	}

	if roles&fixtureOIDC != 0 {
		// The OIDC fixture is a separate server with its own database.
		oidcPort, err := freePort()
		if err != nil {
			return fail(err)
		}
		oidc := exec.Command(filepath.Join(binaryDir, "oidc-fixture"))
		oidc.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir,
			fmt.Sprintf("OIDC_FIXTURE_ADDRESS=127.0.0.1:%d", oidcPort), "OIDC_FIXTURE_DATABASE=" + filepath.Join(dir, "oidc-fixture.db")}
		oidc.Stdout, oidc.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
		if err := oidc.Start(); err != nil {
			return fail(err)
		}
		cleanups = append(cleanups, func() {
			_ = oidc.Process.Kill()
			_ = oidc.Wait()
		})
		f.oidcURL = fmt.Sprintf("http://127.0.0.1:%d", oidcPort)
		if err := waitReady(f.oidcURL + "/health/ready"); err != nil {
			return fail(err)
		}
	}

	if roles&fixtureSetup != 0 {
		// The setup server starts with an empty database, so the first-owner wizard is open.
		setupPort, err := freePort()
		if err != nil {
			return fail(err)
		}
		setupEnv := append(append([]string{}, serverEnv...), "SQLITE_PATH="+filepath.Join(dir, "setup.db"),
			"STORAGE_LOCAL_PATH="+filepath.Join(dir, "setup-files"), fmt.Sprintf("HTTP_ADDRESS=127.0.0.1:%d", setupPort))
		setup := exec.Command(filepath.Join(binaryDir, "server"))
		setup.Env = setupEnv
		setup.Stdout, setup.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
		if err := setup.Start(); err != nil {
			return fail(err)
		}
		cleanups = append(cleanups, func() {
			_ = setup.Process.Kill()
			_ = setup.Wait()
		})
		f.setupURL = fmt.Sprintf("http://127.0.0.1:%d", setupPort)
		if err := waitReady(f.setupURL + "/health/ready"); err != nil {
			return fail(err)
		}
	}

	if roles&fixtureUX != 0 {
		// The UX journey runs its own first-owner setup on a fresh database.
		uxPort, err := freePort()
		if err != nil {
			return fail(err)
		}
		uxEnv := append(append([]string{}, serverEnv...), "SQLITE_PATH="+filepath.Join(dir, "ux.db"),
			"STORAGE_LOCAL_PATH="+filepath.Join(dir, "ux-files"), fmt.Sprintf("HTTP_ADDRESS=127.0.0.1:%d", uxPort))
		ux := exec.Command(filepath.Join(binaryDir, "server"))
		ux.Env = uxEnv
		ux.Stdout, ux.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
		if err := ux.Start(); err != nil {
			return fail(err)
		}
		cleanups = append(cleanups, func() {
			_ = ux.Process.Kill()
			_ = ux.Wait()
		})
		f.uxURL = fmt.Sprintf("http://127.0.0.1:%d", uxPort)
		if err := waitReady(f.uxURL + "/health/ready"); err != nil {
			return fail(err)
		}
	}

	browserCtx, stopBrowser, err := startChrome()
	if err != nil {
		return fail(err)
	}
	cleanups = append(cleanups, stopBrowser)
	f.allocCtx = browserCtx
	return cleanup, nil
}

func runTool(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(filepath.Join(dir, name), args...)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", name, err, out)
	}
	return nil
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

// startChrome returns the headless Chrome allocator. Each test opens its own tab and browser.
func startChrome() (context.Context, func(), error) {
	opts := []chromedp.ExecAllocatorOption{
		chromedp.Flag("headless", true),
		chromedp.NoSandbox,
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.WindowSize(1280, 900),
		// The OIDC fixture redirects to an HTTPS origin, as the Playwright suite allowed.
		chromedp.Flag("ignore-certificate-errors", true),
	}
	if path := chromePath(); path != "" {
		opts = append(opts, chromedp.ExecPath(path))
	}
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), opts...)
	return allocator, cancelAllocator, nil
}

func chromePath() string {
	if path := os.Getenv("CHROME_PATH"); path != "" {
		return path
	}
	for _, candidate := range chromeCandidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// newTab opens a fresh page at the viewport with the given color scheme and
// reduced motion, as the Playwright config did.
func (f *browserFixture) newTab(t *testing.T, width, height int64, colorScheme string) context.Context {
	t.Helper()
	tab, cancelTab := chromedp.NewContext(context.WithValue(f.allocCtx, fixtureContextKey{}, f))
	t.Cleanup(cancelTab)
	// The first action on a tab owns its browser, so start it on the root
	// context before any per-action timeout is derived from it.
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

// setTheme stores the theme cookie for the server, as the page's own preference does.
func setTheme(t *testing.T, tab context.Context, theme string) {
	t.Helper()
	call(t, tab, network.SetCookie, network.SetCookieParams{Name: "theme", Value: theme, URL: tab.Value(fixtureContextKey{}).(*browserFixture).baseURL, Path: "/"})
}

// run performs browser actions under actionWait so a missing element fails the test.
func run(t *testing.T, tab context.Context, steps ...chromedp.Action[chromedp.Void]) {
	t.Helper()
	deadline := time.Now().Add(actionWait)
	for {
		ctx, cancel := context.WithTimeout(tab, actionWait)
		err := chromedp.Do(ctx, steps...)
		cancel()
		if err == nil {
			return
		}
		// A realtime refresh can replace the nodes an action resolved; resolve them again.
		if strings.Contains(err.Error(), "Could not find node") && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		t.Fatalf("browser action: %v%s", err, pageSummary(tab))
	}
}

// call runs one DevTools protocol command on the tab.
func call[P, R any](t *testing.T, tab context.Context, command cdp.Command[P, R], params P) R {
	t.Helper()
	ctx, cancel := context.WithTimeout(tab, actionWait)
	defer cancel()
	result, err := chromedp.Run[R](ctx, func(ctx context.Context, target *chromedp.Target) (R, error) {
		return cdp.Call(ctx, target, command, params)
	})
	if err != nil {
		t.Fatalf("protocol command: %v", err)
	}
	return result
}

// eval reads an expression's value from the page.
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

var awaitPromise = chromedp.EvalAwaitPromise

// eventually polls a page predicate until it holds or actionWait passes.
func eventually(t *testing.T, tab context.Context, expr, message string) {
	t.Helper()
	eventuallyWithin(t, tab, expr, message, actionWait)
}

// eventuallyWithin polls a page predicate until it holds or the wait passes.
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

// waitVisible waits for an element to be visible.
func waitVisible(t *testing.T, tab context.Context, selector string) {
	t.Helper()
	expr := fmt.Sprintf(`(() => { const node = document.querySelector(%s); return !!node && node.getClientRects().length > 0 && getComputedStyle(node).visibility !== "hidden"; })()`, jsString(selector))
	eventuallyWithin(t, tab, expr, "element not visible: "+selector, navigationWait)
}

// fill replaces text in text controls with trusted key events and clears other inputs.
func fill(t *testing.T, tab context.Context, selector, value string) {
	t.Helper()
	textControl := eval[bool](t, tab, fmt.Sprintf(`(() => {
		const el = document.querySelector(%s);
		if (el instanceof HTMLTextAreaElement
			|| (el instanceof HTMLInputElement && ["text", "search", "url", "tel", "email", "password"].includes(el.type))) {
			el.focus();
			el.select();
			return true;
		}
		el.value = "";
		return false;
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
	settle(t, tab)
}

func press(t *testing.T, tab context.Context, key string) {
	t.Helper()
	run(t, tab, chromedp.KeyEvent(key))
}

func navigate(t *testing.T, tab context.Context, path string) {
	t.Helper()
	run(t, tab, chromedp.Navigate(tab.Value(fixtureContextKey{}).(*browserFixture).baseURL+path))
}

func attribute(t *testing.T, tab context.Context, selector, name string) string {
	t.Helper()
	return eval[string](t, tab, fmt.Sprintf("document.querySelector(%s)?.getAttribute(%s) ?? null", jsString(selector), jsString(name)))
}

func expectAttribute(t *testing.T, tab context.Context, selector, name, want string) {
	t.Helper()
	if got := attribute(t, tab, selector, name); got != want {
		t.Fatalf("%s %s = %q, want %q", selector, name, got, want)
	}
}

// expectTheme checks the root data-theme. The "system" preference renders no
// data-theme attribute, so daisyUI follows prefers-color-scheme.
func expectTheme(t *testing.T, tab context.Context, theme string) {
	t.Helper()
	if theme == "system" {
		got := eval[string](t, tab, `document.querySelector("html")?.getAttribute("data-theme") ?? ""`)
		if got != "" {
			t.Fatalf("html data-theme = %q, want absent for system", got)
		}
		return
	}
	expectAttribute(t, tab, "html", "data-theme", theme)
}

func expectFocused(t *testing.T, tab context.Context, selector string) {
	t.Helper()
	eventually(t, tab, fmt.Sprintf("document.activeElement === document.querySelector(%s)", jsString(selector)),
		fmt.Sprintf("focus did not reach %s", selector))
}

func expectText(t *testing.T, tab context.Context, selector string, pattern *regexp.Regexp) {
	t.Helper()
	text := eval[string](t, tab, fmt.Sprintf("document.querySelector(%s)?.textContent ?? ''", jsString(selector)))
	if !pattern.MatchString(text) {
		t.Fatalf("%s text %q does not match %s", selector, text, pattern)
	}
}

func expectNoOverflow(t *testing.T, tab context.Context, width int64) {
	t.Helper()
	scroll := eval[int64](t, tab, "document.documentElement.scrollWidth")
	if scroll > width {
		t.Fatalf("horizontal overflow: scrollWidth %d exceeds viewport %d", scroll, width)
	}
}

// expectAxeClean runs axe-core in the page and fails on any violation.
func expectAxeClean(t *testing.T, tab context.Context) {
	t.Helper()
	eval[any](t, tab, axeSource)
	type node struct {
		Target []string `json:"target"`
		HTML   string   `json:"html"`
	}
	type violation struct {
		ID     string `json:"id"`
		Impact string `json:"impact"`
		Help   string `json:"help"`
		Nodes  []node `json:"nodes"`
	}
	res := eval[struct {
		Error      string      `json:"error"`
		Violations []violation `json:"violations"`
	}](t, tab, `new Promise((done) => {
		axe.run(document).then(done).catch((error) => done({ error: error.message }));
	})`, awaitPromise)
	if res.Error != "" {
		t.Fatalf("axe: %s", res.Error)
	}
	if len(res.Violations) != 0 {
		var details strings.Builder
		for _, v := range res.Violations {
			fmt.Fprintf(&details, "\n%s (%s): %s", v.ID, v.Impact, v.Help)
			for _, n := range v.Nodes {
				fmt.Fprintf(&details, "\n  %s %s", strings.Join(n.Target, ", "), n.HTML)
			}
		}
		t.Fatalf("axe violations:%s", details.String())
	}
}

func jsString(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}
func urlQuery(value string) string {
	return strings.NewReplacer("/", "%2F", "?", "%3F", "&", "%26", "=", "%3D").Replace(value)
}

// selectByLabelID chooses an option of the select with the given id.
func selectByLabelID(t *testing.T, tab context.Context, id, value string) {
	t.Helper()
	eval[any](t, tab, fmt.Sprintf(`(() => { const control = document.getElementById(%s); control.value = %s; control.dispatchEvent(new Event("change", { bubbles: true })); })()`, jsString(id), jsString(value)))
}

// pageSummary describes the current page for a failure message.
func pageSummary(tab context.Context) string {
	ctx, cancel := context.WithTimeout(tab, 2*time.Second)
	defer cancel()
	location, _ := chromedp.Run(ctx, chromedp.Location())
	text, _ := chromedp.Run(ctx, chromedp.Evaluate[string](`document.body ? document.body.innerText.slice(0, 600) : ""`))
	return fmt.Sprintf("\n  page: %s\n  text: %q", location, text)
}

// settle waits for a page navigation that a click started. A navigation replaces the
// document, which drops the marker set before the click; with no navigation the marker
// stays, and the call returns after the grace period.
func settle(t *testing.T, tab context.Context) {
	t.Helper()
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(tab, time.Second)
		marker, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`window.__bt === 1`))
		cancel()
		if err != nil || !marker {
			eventually(t, tab, `document.readyState === "complete"`, "navigation did not finish loading")
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// navigationWait bounds a page load whose response status is read; CI runners can be slow.
const navigationWait = 15 * time.Second
