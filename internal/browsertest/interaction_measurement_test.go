//go:build browser && uimeasure

package browsertest

import (
	"testing"
)

// TestMeasureClientSearch reports a synthetic interaction, not field INP.
// Run with: go test -tags='browser uimeasure' ./internal/browsertest -run '^TestMeasureClientSearch$' -v -count=1
func TestMeasureClientSearch(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	path := eval[string](t, tab, "location.pathname")
	navigate(t, tab, path+"/new")
	fillByLabel(t, tab, "Display name", "Browser list fixture")
	clickByText(t, tab, "Create client")
	eventually(t, tab, `/\/clients\/(?!new$)[^/?]+$/.test(location.pathname)`, "synthetic client was not created")
	navigate(t, tab, path)
	waitVisible(t, tab, "#list-search")
	if !eval[bool](t, tab, `document.querySelector('#list-results').textContent.includes('Browser list fixture')`) {
		t.Fatal("synthetic client fixture missing")
	}
	t.Logf("browser=%s viewport=1280x900 fixture=one-synthetic-client network=loopback cache=warm", eval[string](t, tab, `navigator.userAgent`))
	eval[any](t, tab, `(() => {
		window.__searchMeasurement = {};
		const measurement = window.__searchMeasurement;
		document.addEventListener('input', event => { if (event.target?.id === 'list-search') measurement.input = performance.now(); }, true);
		document.addEventListener('htmx:before:request', event => {
			if (event.detail?.ctx?.sourceElement?.matches('form.list-search')) {
				measurement.request = performance.now();
				measurement.requests = (measurement.requests || 0) + 1;
			}
		});
		document.addEventListener('htmx:before:response', event => {
			if (event.detail?.ctx?.sourceElement?.matches('form.list-search')) {
				measurement.response = performance.now();
				measurement.status = event.detail.ctx.response.status;
			}
		});
		document.addEventListener('htmx:after:swap', event => {
			if (event.detail?.ctx?.sourceElement?.matches('form.list-search') && event.detail.ctx.target?.id === 'list-results') {
				measurement.swap = performance.now();
			}
		});
		return null;
	})()`)
	for _, query := range []string{"Browser list", "Browser lis", "Browser list", "Browser lis", "Browser list"} {
		eval[any](t, tab, `Object.assign(window.__searchMeasurement, {input: 0, request: 0, response: 0, swap: 0, status: 0, requests: 0})`)
		fill(t, tab, "#list-search", query)
		eventually(t, tab, `window.__searchMeasurement.swap > 0`, "measured search did not finish")
		result := eval[struct {
			Input    float64 `json:"input"`
			Request  float64 `json:"request"`
			Response float64 `json:"response"`
			Swap     float64 `json:"swap"`
			Status   int     `json:"status"`
			Requests int     `json:"requests"`
		}](t, tab, `window.__searchMeasurement`)
		if result.Status != 200 || result.Requests != 1 || result.Input <= 0 || result.Request < result.Input || result.Response < result.Request || result.Swap < result.Response || !eval[bool](t, tab, `document.querySelector('#list-results').textContent.includes('Browser list fixture')`) {
			t.Fatalf("search did not complete correctly: %+v", result)
		}
		t.Logf("input-to-request=%.1fms request-to-response=%.1fms response-to-swap=%.1fms requests=%d status=%d", result.Request-result.Input, result.Response-result.Request, result.Swap-result.Response, result.Requests, result.Status)
	}
	t.Log("INP=unavailable (synthetic run; no field interaction distribution)")
}
