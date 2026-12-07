//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

func TestPublicIntakeLongConsentReflow(t *testing.T) {
	fixture := newFixture(t)
	owner := fixture.newTab(t, 1280, 900, "light")
	signIn(t, owner)
	if eval[bool](t, owner, `location.pathname === "/"`) {
		click(t, owner, ".cards a")
	}
	workspace := eval[string](t, owner, `location.pathname`)
	navigate(t, owner, workspace+"/engagement-stages")
	click(t, owner, `#stages details > summary`)
	waitVisible(t, owner, "#stage-name")
	fill(t, owner, "#stage-name", "Discovery")
	click(t, owner, `form:has(#stage-name) button[type=submit]`)
	navigate(t, owner, workspace+"/intake")
	consent := strings.Repeat("LongConsent", 130)
	fill(t, owner, "#intake-consent", consent)
	click(t, owner, `button[name=action][value=create]`)
	waitVisible(t, owner, "#intake-link")
	link := eval[string](t, owner, `new URL(document.querySelector('#intake-link').value, location.href).href`)

	for _, tc := range []struct {
		name, theme   string
		width, height int64
	}{{"mobile-dark", "dark", 390, 844}, {"desktop-light", "light", 1440, 900}} {
		t.Run(tc.name, func(t *testing.T) {
			tab := fixture.newTab(t, tc.width, tc.height, tc.theme)
			setTheme(t, tab, tc.theme)
			run(t, tab, chromedp.Navigate(link))
			waitVisible(t, tab, `input[name=consent]`)
			width := eval[int](t, tab, `document.documentElement.scrollWidth`)
			t.Logf("document width %d; viewport %d", width, tc.width)
			if width > int(tc.width) {
				t.Fatalf("document scroll width = %d, viewport = %d", width, tc.width)
			}
			if got := eval[int](t, tab, `document.querySelector('input[name=consent] + span').textContent.length`); got != len(consent) {
				t.Fatalf("consent length = %d, want %d", got, len(consent))
			}
			expectAxeClean(t, tab)
			for _, selector := range []string{"#name", "#phone", "#email", "#notes", `input[name=consent]`} {
				assertTabFocus(t, tab, selector)
				if selector == `input[name=consent]` {
					capturePublicIntake(t, tab, tc.name+"-keyboard-consent.png")
				}
			}
			if !eval[bool](t, tab, `document.querySelector('button[type=submit]').disabled`) {
				t.Fatal("submit enabled before required fields are complete")
			}
			eval[any](t, tab, `(() => { const el = document.querySelector('#name'); el.value = 'Synthetic Visitor'; el.dispatchEvent(new Event('input', { bubbles: true })); })()`)
			press(t, tab, " ")
			if !eval[bool](t, tab, `document.querySelector('button[type=submit]').disabled`) {
				t.Fatal("submit enabled without a phone number or email address")
			}
			eval[any](t, tab, `(() => { const el = document.querySelector('#email'); el.value = 'visitor@example.invalid'; el.dispatchEvent(new Event('input', { bubbles: true })); })()`)
			assertTabFocus(t, tab, `button[type=submit]`)
			capturePublicIntake(t, tab, tc.name+"-form.png")
			expectAxeClean(t, tab)
		})
	}

	t.Run("success-without-javascript", func(t *testing.T) {
		tab := fixture.newTab(t, 390, 844, "light")
		call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
		run(t, tab, chromedp.Navigate(link))
		waitVisible(t, tab, `input[name=consent]`)
		fill(t, tab, "#name", "Synthetic Visitor")
		click(t, tab, `input[name=consent]`)
		click(t, tab, `button[type=submit]`)
		waitVisible(t, tab, `[role=alert]`)
		if !eval[bool](t, tab, `document.querySelector('[role=alert]').textContent.includes('phone number or email address')`) {
			t.Fatal("missing contact validation error without JavaScript")
		}
		capturePublicIntake(t, tab, "mobile-nojs-error.png")
		fill(t, tab, "#name", "Synthetic Visitor")
		fill(t, tab, "#email", "visitor@example.invalid")
		if !eval[bool](t, tab, `document.querySelector('input[name=consent]').checked`) {
			click(t, tab, `input[name=consent]`)
		}
		click(t, tab, `button[type=submit]`)
		eventually(t, tab, `document.querySelector('h1')?.textContent.includes('Your message has been received')`, "public submission did not complete")
		capturePublicIntake(t, tab, "mobile-nojs-success.png")
	})
}

func capturePublicIntake(t *testing.T, tab context.Context, name string) {
	t.Helper()
	dir := os.Getenv("PUBLIC_INTAKE_EVIDENCE_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	png, err := chromedp.Run(tab, chromedp.CaptureScreenshot())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), png, 0644); err != nil {
		t.Fatal(fmt.Errorf("write screenshot: %w", err))
	}
}
