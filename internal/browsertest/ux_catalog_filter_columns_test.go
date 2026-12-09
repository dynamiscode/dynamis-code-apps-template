//go:build browser

package browsertest

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXCatalogFilterColumnSortHistory(t *testing.T) {
	ownerTab, _, service, _, _, actor, workspace, _ := catalogActionFixture(t)
	fixture := ownerTab.Value(fixtureContextKey{}).(*browserFixture)
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + workspace.String() + "/catalog"

	for _, fixture := range []struct {
		name     string
		duration int
	}{
		{"Archived long", 60},
		{"Archived short", 15},
	} {
		entry, err := service.Create(tab, actor, workspace, fixture.name, &fixture.duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
		if err != nil {
			t.Fatal(err)
		}
		navigate(t, tab, path+"?entry="+entry.ID.String())
		click(t, tab, `details:has(form[action$="/archive"]) > summary`)
		click(t, tab, `form[action$="/archive"] button[type=submit]`)
		eventually(t, tab, `location.pathname === `+jsString(path)+` && !location.search && document.querySelector('#catalog-view tbody')?.textContent.includes('Original entry') && !document.querySelector('#catalog-view tbody')?.textContent.includes(`+jsString(fixture.name)+`)`, "archived entry remained in the active catalog")
	}

	navigate(t, tab, path)
	call(t, tab, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: "no-preference"}}})
	eval[any](t, tab, `window.__catalogTransitions = 0; document.addEventListener('htmx:before:viewTransition', () => window.__catalogTransitions++);`)
	eventually(t, tab, `document.querySelector('#catalog-view tbody')?.textContent.includes('Original entry') && !document.querySelector('#catalog-view tbody')?.textContent.includes('Archived long')`, "active catalog contains archived entries")
	click(t, tab, `.list-toolbar details:has(#catalog-status) > summary`)
	run(t, tab, chromedp.Focus("#catalog-status"), chromedp.KeyEvent("arc"), chromedp.KeyEvent(kb.Tab))
	eventually(t, tab, `document.querySelector('#catalog-status')?.value === 'true'`, "archived option was not selected")
	click(t, tab, `form:has(#catalog-status) button[type=submit]`)

	assertArchived := func(direction string, first, second string) {
		t.Helper()
		eventually(t, tab, `(() => {
			const p = new URLSearchParams(location.search);
			const rows = [...document.querySelectorAll('#catalog-view tbody tr')];
			const cells = row => [...row.querySelectorAll('td[data-column]')].map(cell => cell.textContent.trim());
			return p.get('includeArchived') === 'true' && p.get('sort') === 'duration' && p.get('direction') === `+jsString(direction)+` &&
				rows.length === 2 && cells(rows[0])[0] === `+jsString(first)+` && cells(rows[1])[0] === `+jsString(second)+` &&
				rows.every(row => { const c = cells(row); return c[1] === (c[0] === 'Archived short' ? '15 min' : '60 min') && c[2].includes('Standard:') && c[2].includes('USD'); });
		})()`, "archived rows, column values, or sort state are incorrect")
	}

	eventually(t, tab, `new URLSearchParams(location.search).get('includeArchived') === 'true' && document.querySelectorAll('#catalog-view tbody tr').length === 2`, "archived filter did not update rows")
	if eval[bool](t, tab, `typeof document.startViewTransition === 'function'`) && !eval[bool](t, tab, `window.__catalogTransitions > 0`) {
		t.Fatal("catalog filter did not start its view transition")
	}
	click(t, tab, `th[data-column="duration"] a`)
	assertArchived("asc", "Archived short", "Archived long")
	click(t, tab, `th[data-column="duration"] a`)
	assertArchived("desc", "Archived long", "Archived short")
	eval[any](t, tab, `history.back()`)
	assertArchived("asc", "Archived short", "Archived long")
	eval[any](t, tab, `history.forward()`)
	assertArchived("desc", "Archived long", "Archived short")
	for i := 0; i < 80 && !eval[bool](t, tab, `document.activeElement === document.querySelector('.list-toolbar summary')`); i++ {
		run(t, tab, chromedp.KeyEvent(kb.Tab))
	}
	if !eval[bool](t, tab, `document.activeElement === document.querySelector('.list-toolbar summary')`) {
		t.Fatal("keyboard navigation did not reach the filter menu")
	}
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('.list-toolbar details')?.open === true`, "filter menu did not open")
	run(t, tab, chromedp.KeyEvent(kb.Tab))
	if !eval[bool](t, tab, `document.activeElement === document.querySelector('#catalog-status')`) {
		t.Fatal("keyboard navigation did not reach the status filter")
	}
	run(t, tab, chromedp.KeyEvent("act"), chromedp.KeyEvent(kb.Tab))
	eventually(t, tab, `document.querySelector('#catalog-status')?.value === 'false'`, "active option was not selected")
	if !eval[bool](t, tab, `document.activeElement === document.querySelector('form:has(#catalog-status) button[type=submit]')`) {
		t.Fatal("keyboard navigation did not reach Apply")
	}
	call(t, tab, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: "reduce"}}})
	run(t, tab, chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `(() => {
		const p = new URLSearchParams(location.search);
		const rows = [...document.querySelectorAll('#catalog-view tbody tr')];
		return p.get('includeArchived') === 'false' && p.get('sort') === 'duration' && p.get('direction') === 'desc' &&
			rows.length === 1 && rows[0].querySelector('td[data-column="name"]')?.textContent.trim() === 'Original entry';
	})()`, "active filter did not preserve sorting or restore the active row")
	if !eval[bool](t, tab, `matchMedia('(prefers-reduced-motion: reduce)').matches && document.getAnimations().every(animation => animation.playState !== 'running')`) {
		t.Fatalf("catalog filter kept animating with reduced motion: %s", eval[string](t, tab, `JSON.stringify(document.getAnimations().filter(a => a.playState === 'running').map(a => ({name: a.animationName || '', pseudo: a.effect?.pseudoElement || '', target: a.effect?.target?.tagName || ''})))`))
	}
	eval[any](t, tab, `history.back()`)
	assertArchived("desc", "Archived long", "Archived short")
}
