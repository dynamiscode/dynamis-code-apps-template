// Command browsersmoke drives a bootstrapped local server in headless Chrome
// for the accessibility and WebMCP smoke gates. scripts/accessibility-smoke.sh
// and scripts/webmcp-smoke.sh start the server and call this program.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const (
	actionTimeout     = 15 * time.Second
	waitTimeout       = 5 * time.Second
	navigationTimeout = 15 * time.Second
	runTimeout        = 15 * time.Minute
)

// errUsage marks a misconfigured invocation, which exits with status 2.
var errUsage = errors.New("usage")

// chromeCandidates are probed when CHROME_PATH is unset. The first is where
// Playwright's `install --with-deps chrome` puts Chrome on Linux CI.
var chromeCandidates = []string{
	"/opt/google/chrome/chrome",
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"headless_shell", "headless-shell", "chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "google-chrome-beta", "google-chrome-unstable",
}

func main() {
	mode := flag.String("mode", "", "accessibility or webmcp")
	flag.Parse()
	var err error
	switch *mode {
	case "accessibility":
		err = runAccessibility()
	case "webmcp":
		err = runWebMCP()
	default:
		err = fmt.Errorf("-mode must be accessibility or webmcp: %w", errUsage)
	}
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, err)
	if errors.Is(err, errUsage) {
		os.Exit(2)
	}
	os.Exit(1)
}

// browser is one headless Chrome tab. failed records that an audit found
// critical or serious violations; the run keeps going so every page reports.
type browser struct {
	page    playwright.Page
	context playwright.BrowserContext
	failed  bool
}

func newBrowser() (*browser, func(), error) {
	return launchBrowser(nil)
}

func launchBrowser(args []string) (*browser, func(), error) {
	pw, err := playwright.Run()
	if err != nil {
		return nil, nil, fmt.Errorf("starting Playwright: %w", err)
	}
	opts := playwright.BrowserTypeLaunchOptions{Args: args}
	if path := chromeExecPath(); path != "" {
		opts.ExecutablePath = &path
	}
	chrome, err := pw.Chromium.Launch(opts)
	if err != nil {
		_ = pw.Stop()
		return nil, nil, fmt.Errorf("starting Chrome: %w", err)
	}
	ctx, err := chrome.NewContext(playwright.BrowserNewContextOptions{Viewport: &playwright.Size{Width: 1280, Height: 900}})
	if err != nil {
		_ = chrome.Close()
		_ = pw.Stop()
		return nil, nil, err
	}
	ctx.SetDefaultTimeout(float64(actionTimeout.Milliseconds()))
	ctx.SetDefaultNavigationTimeout(float64(actionTimeout.Milliseconds()))
	page, err := ctx.NewPage()
	if err != nil {
		_ = chrome.Close()
		_ = pw.Stop()
		return nil, nil, err
	}
	timer := time.AfterFunc(runTimeout, func() { _ = chrome.Close() })
	return &browser{page: page, context: ctx}, func() {
		timer.Stop()
		_ = chrome.Close()
		_ = pw.Stop()
	}, nil
}

func chromeExecPath() string {
	if path := os.Getenv("CHROME_PATH"); path != "" {
		return path
	}
	for _, candidate := range chromeCandidates {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	return ""
}

// eval runs an expression in the page and decodes its value into T.
func eval[T any](b *browser, expr string) (T, error) {
	var result T
	type evaluation struct {
		value any
		err   error
	}
	done := make(chan evaluation, 1)
	go func() {
		value, err := b.page.Evaluate(expr)
		done <- evaluation{value: value, err: err}
	}()
	var response evaluation
	select {
	case response = <-done:
	case <-time.After(actionTimeout):
		return result, fmt.Errorf("evaluation timed out after %s", actionTimeout)
	}
	if response.err != nil {
		return result, response.err
	}
	data, err := json.Marshal(response.value)
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(data, &result)
	return result, err
}

func (b *browser) goTo(url string) error {
	_, err := b.page.Goto(url)
	return err
}

func (b *browser) setViewport(width, height int64) error {
	return b.page.SetViewportSize(int(width), int(height))
}

func (b *browser) typeText(selector, text string) error {
	return b.page.Fill(selector, text)
}

func (b *browser) fillSignIn(email, password string) error {
	// SDK input handlers attach during hydration, after the server renders the form.
	if err := b.waitUntilTimeout(`(() => {
		const input = document.querySelector('#email');
		const form = input?.form;
		const key = form && Object.keys(form).find((name) => name.startsWith('__reactProps$'));
		return Boolean(input && Object.keys(input).some((name) => name.startsWith('__reactProps$'))
			&& key && typeof form[key].onSubmit === 'function');
	})()`, navigationTimeout); err != nil {
		return fmt.Errorf("sign-in form did not hydrate: %w", err)
	}
	if err := b.typeText("#email", email); err != nil {
		return err
	}
	if err := b.typeText("#password", password); err != nil {
		return err
	}
	return b.click(`form:has(#email) button[type="submit"]`)
}

func (b *browser) click(selector string) error {
	return b.page.Click(selector)
}

// press sends a key to whatever element has focus.
func (b *browser) press(key string) error {
	if key == "\t" {
		key = "Tab"
	}
	return b.page.Keyboard().Press(key)
}

func (b *browser) waitFor(selector string) error {
	_, err := b.page.WaitForSelector(selector, playwright.PageWaitForSelectorOptions{State: playwright.WaitForSelectorStateAttached})
	if err != nil {
		return fmt.Errorf("waiting for %s: %w", selector, err)
	}
	return nil
}

// waitUntil polls a page expression for up to waitTimeout.
func (b *browser) waitUntil(expr string) error {
	return b.waitUntilTimeout(expr, waitTimeout)
}

// waitUntilTimeout polls a page expression for up to timeout. Navigation
// waits (sign-in redirect under vite-dev on CI) pass navigationTimeout;
// instant DOM/focus polls keep the shorter waitTimeout default.
func (b *browser) waitUntilTimeout(expr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if ok, err := eval[bool](b, expr); err == nil && ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out after %s waiting for %s", timeout, expr)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (b *browser) location() (string, error) {
	return eval[string](b, "location.href")
}

// jsString quotes s as a JavaScript string literal.
func jsString(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

// chromeOnly rejects browser names other than chrome.
func chromeOnly(name string) error {
	if name != "chrome" {
		return fmt.Errorf("browser %q is not supported: Chromium only: %w", name, errUsage)
	}
	return nil
}

func envDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
