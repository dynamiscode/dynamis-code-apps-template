//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
)

func TestPendingPublicIntakeInvalidLinkRejectsSubmission(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 390, 844, "")
	path := "/intake/not-a-valid-intake-token"
	navigate(t, tab, path)
	if eval[bool](t, tab, `!!document.querySelector('#name, input[name=consent]')`) {
		t.Fatal("invalid link displayed an intake form")
	}
	result := eval[struct {
		GetStatus  int    `json:"getStatus"`
		PostStatus int    `json:"postStatus"`
		Cache      string `json:"cache"`
		Referrer   string `json:"referrer"`
	}](t, tab, `(async () => {
		const get = await fetch(location.pathname);
		const post = await fetch(location.pathname, {method: 'POST', headers: {'Content-Type': 'application/x-www-form-urlencoded'}, body: 'name=Visitor&email=visitor%40example.invalid&consent=on'});
		return {getStatus: get.status, postStatus: post.status, cache: get.headers.get('Cache-Control'), referrer: get.headers.get('Referrer-Policy')};
	})()`, awaitPromise)
	if result.GetStatus != 404 || result.PostStatus != 404 || result.Cache != "no-store" || result.Referrer != "no-referrer" {
		t.Fatalf("invalid link responses: %+v", result)
	}
}

func TestPendingIntakeClipboardFailureAndDisabledLink(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/intake")
	waitVisible(t, tab, "#intake-link")
	link := eval[string](t, tab, `document.querySelector('#intake-link').value`)
	if link == "" {
		t.Fatal("active intake link missing")
	}
	eval[any](t, tab, `Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {writeText: () => Promise.reject(new Error('clipboard denied'))}})`)
	click(t, tab, `button[data-copy-target="intake-link"]`)
	eventually(t, tab, `(() => { const input = document.querySelector('#intake-link'); return document.activeElement === input && input.selectionStart === 0 && input.selectionEnd === input.value.length && !document.querySelector('[data-copy-status]').textContent; })()`, "failed copy did not select the link for manual copying")
	click(t, tab, `button[name=action][value=disable]`)
	click(t, tab, `form:has(input[name=action][value=disable]) button[type=submit]`)
	eventually(t, tab, `!document.querySelector('#intake-link') && !!document.querySelector('button[name=action][value=create]')`, "confirmed disable did not remove the link")
	status := eval[int](t, tab, `(async () => (await fetch(`+jsString(link)+`)).status)()`, awaitPromise)
	if status != 404 {
		t.Fatalf("disabled intake link status = %d, want 404", status)
	}
}

func TestPendingIntakeCopyHiddenWithoutJavaScript(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/intake")
	if !eval[bool](t, tab, `(() => { const input = document.querySelector('#intake-link'); const copy = document.querySelector('button[data-copy-target="intake-link"]'); return input?.readOnly && !!input.value && copy?.hidden && copy.getClientRects().length === 0; })()`) {
		t.Fatal("native intake page did not provide a selectable link without an inoperable copy button")
	}
}
