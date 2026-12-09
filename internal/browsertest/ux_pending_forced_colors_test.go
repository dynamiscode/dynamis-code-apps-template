//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

func TestUXPendingForcedColorsKeyboardAndNames(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 390, 844, "")
	call(t, tab, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{
		{Name: "forced-colors", Value: "active"},
		{Name: "prefers-reduced-motion", Value: "reduce"},
	}})
	openClients(t, tab)
	path := eval[string](t, tab, "location.pathname")
	navigate(t, tab, path+"/new")
	fillByLabel(t, tab, "Display name", "Forced colors fixture")
	clickByText(t, tab, "Create client")
	eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "client fixture was not created")
	navigate(t, tab, path)
	waitVisible(t, tab, "#list-search")
	eventually(t, tab, `matchMedia('(forced-colors: active)').matches`, "forced colors were not enabled")
	run(t, tab, chromedp.Focus("#list-search"))
	eventually(t, tab, `(() => { const e = document.activeElement; const s = getComputedStyle(e); return e.id === 'list-search' && s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0 && e.labels.length > 0; })()`, "search lacks a visible focus outline or label in forced colors")
	expectAxeClean(t, tab)
	navigate(t, tab, "/account")
	waitVisible(t, tab, "#display-name")
	run(t, tab, chromedp.Focus("#display-name"))
	eventually(t, tab, `(() => { const e = document.activeElement; const s = getComputedStyle(e); return e.id === 'display-name' && s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0 && e.labels.length > 0; })()`, "account input lacks a visible focus outline or label in forced colors")
	expectAxeClean(t, tab)
}
