//go:build browser

package browsertest

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func TestUXShellFailedEnhancementAsset(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	call(t, tab, network.Enable, network.EnableParams{})
	call(t, tab, network.SetCacheDisabled, network.SetCacheDisabledParams{CacheDisabled: true})
	call(t, tab, network.SetBlockedURLs, network.SetBlockedURLsParams{
		URLPatterns: []*network.BlockPattern{{URLPattern: fixture.baseURL + "/assets/js/alpine.min.js", Block: true}},
	})

	navigate(t, tab, "/login")
	waitVisible(t, tab, "#email")
	if !eval[bool](t, tab, `!!document.querySelector('script[src="/assets/js/alpine.min.js"]') && !window.Alpine && fetch('/assets/js/alpine.min.js', {cache: 'no-store'}).then(() => false, () => true)`, awaitPromise) {
		t.Fatal("enhancement asset was not blocked")
	}
	policy := eval[string](t, tab, `fetch(location.href).then(response => response.headers.get('Content-Security-Policy') || '')`, awaitPromise)
	if !strings.Contains(policy, "script-src 'self'") || !strings.Contains(policy, "style-src 'self'") || strings.Contains(policy, "'unsafe-inline'") {
		t.Fatalf("expected production CSP without unsafe-inline, got %q", policy)
	}
	// Fetching the login page rotates its CSRF cookie, so load a matching form.
	navigate(t, tab, "/login")
	waitVisible(t, tab, "#email")
	if !eval[bool](t, tab, `!!(document.querySelector('main h1')?.textContent.trim() && document.querySelector('form[action="/login"] #email') && document.querySelector('form[action="/login"] #password') && document.querySelector('a[href="/password-reset"]'))`) {
		t.Fatal("login content or native form fallback is missing")
	}
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form[action="/login"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/" || /^\/workspaces\/[^/]+$/.test(location.pathname)`, "native login did not reach a workspace with the enhancement asset blocked")

	openWorkspaceSettings(t, tab, "")
	waitVisible(t, tab, "[data-workspace-home]")

	call(t, tab, network.SetBlockedURLs, network.SetBlockedURLsParams{URLPatterns: []*network.BlockPattern{}})
	run(t, tab, chromedp.Reload())
	eventually(t, tab, `!!window.Alpine && !!document.querySelector('main') && document.querySelector('main').innerText.trim().length > 0`, "normal reload did not restore the enhancement and shell content")
}
