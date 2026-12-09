//go:build browser

package browsertest

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXShellFailedHTMXAsset(t *testing.T) {
	production := newFixture(t).newTab(t, 1280, 900, "")
	navigate(t, production, "/login")
	policy := eval[string](t, production, `fetch('/health/ready', {method: 'HEAD'}).then(response => response.headers.get('Content-Security-Policy') || '')`, awaitPromise)
	if !strings.Contains(policy, "script-src 'self'") || !strings.Contains(policy, "style-src 'self'") || strings.Contains(policy, "'unsafe-inline'") {
		t.Fatal("expected production CSP without unsafe-inline")
	}

	tab, workspace := pendingEngagementFixture(t)

	fixture := tab.Value(fixtureContextKey{}).(*browserFixture)
	call(t, tab, network.Enable, network.EnableParams{})
	call(t, tab, network.SetCacheDisabled, network.SetCacheDisabledParams{CacheDisabled: true})
	call(t, tab, network.SetBlockedURLs, network.SetBlockedURLsParams{
		URLPatterns: []*network.BlockPattern{{URLPattern: fixture.baseURL + "/assets/htmx.min.js", Block: true}},
	})
	navigate(t, tab, workspace+"/clients")
	eventually(t, tab, `document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`, "fixture clients were not listed")
	if !eval[bool](t, tab, `!!document.querySelector('script[src="/assets/htmx.min.js"]') && !window.htmx && fetch('/assets/htmx.min.js', {cache: 'no-store'}).then(() => false, () => true)`, awaitPromise) {
		t.Fatal("HTMX asset was not blocked")
	}
	if !eval[bool](t, tab, `document.querySelector('form.list-search[method="get"] #list-search[name="q"]') !== null`) {
		t.Fatal("native search form is missing")
	}
	eval[any](t, tab, `window.__nativeSearchPage = true`)
	run(t, tab, chromedp.Focus("#list-search"), chromedp.KeyEvent("Picker client 1"), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `!window.__nativeSearchPage && new URLSearchParams(location.search).get('q') === 'Picker client 1' && document.querySelector('#list-search')?.value === 'Picker client 1' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 0')`, "native search did not navigate to matching results")

	call(t, tab, network.SetBlockedURLs, network.SetBlockedURLsParams{URLPatterns: []*network.BlockPattern{}})
	run(t, tab, chromedp.Reload())
	eventually(t, tab, `!!window.htmx && !!document.querySelector('.list-search[data-htmx-powered="true"]') && document.querySelector('#list-search')?.value === 'Picker client 1'`, "reload did not restore HTMX")
	eval[any](t, tab, `window.__liveSearchPage = true; window.__liveSearchRequest = false; document.addEventListener('htmx:before:request', event => { if (event.detail?.ctx?.sourceElement?.matches('.list-search')) window.__liveSearchRequest = true; })`)
	eval[any](t, tab, `document.querySelector("#list-search").select()`)
	run(t, tab, chromedp.SendKeys("#list-search", "Picker client 2"))
	eventually(t, tab, `window.__liveSearchPage && window.__liveSearchRequest && new URLSearchParams(location.search).get('q') === 'Picker client 2' && document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 2') && !document.querySelector('.list-view-table tbody')?.textContent.includes('Picker client 1')`, "HTMX live search did not recover after reload")
}
