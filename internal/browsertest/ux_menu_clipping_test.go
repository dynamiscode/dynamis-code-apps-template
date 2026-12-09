//go:build browser

package browsertest

import (
	"fmt"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp/kb"
)

func TestUXMobileMenusAreReachableAndUnclipped(t *testing.T) {
	fixture := newFixture(t)
	for _, mode := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(mode.name, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			workspace := fixture.openIsolatedFiles(t, tab)
			navigate(t, tab, workspace+"/clients")
			waitVisible(t, tab, "#client-list")
			createArchiveClient(t, tab, workspace+"/clients", "Mobile menu fixture")
			if mode.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}

			for _, menu := range []struct {
				name, selector string
			}{
				{"account", `header details.dropdown-end:has(a[href="/account"])`},
				{"client row", `.list-view-cards > li > details.list-menu`},
			} {
				t.Run(menu.name, func(t *testing.T) {
					navigate(t, tab, workspace+"/clients")
					summary := menu.selector + " > summary"
					waitVisible(t, tab, summary)
					grantKeyboardActivate(t, tab, summary, kb.Enter)
					eventually(t, tab, fmt.Sprintf(`document.querySelector(%s)?.open`, jsString(menu.selector)), "keyboard did not open menu")
					expectNoOverflow(t, tab, 320)

					count := eval[int](t, tab, fmt.Sprintf(`document.querySelector(%s).querySelectorAll('.dropdown-content a[href], .dropdown-content button:not([disabled])').length`, jsString(menu.selector)))
					if count == 0 {
						t.Fatal("open menu has no controls")
					}
					for i := range count {
						press(t, tab, kb.Tab)
						result := eval[string](t, tab, fmt.Sprintf(`(() => {
							const menu = document.querySelector(%s);
							const panel = menu.querySelector('.dropdown-content');
							const controls = panel.querySelectorAll('a[href], button:not([disabled])');
							const control = controls[%d];
							if (document.activeElement !== control) return 'control is not reachable by Tab';
							for (const element of [panel, control]) {
								const r = element.getBoundingClientRect();
								if (!r.width || !r.height || r.left < 0 || r.top < 0 || r.right > innerWidth || r.bottom > innerHeight)
									return 'panel or control exceeds viewport';
							}
							const r = control.getBoundingClientRect();
							for (let ancestor = control.parentElement; ancestor; ancestor = ancestor.parentElement) {
								const style = getComputedStyle(ancestor);
								const bounds = ancestor.getBoundingClientRect();
								const left = bounds.left + ancestor.clientLeft, top = bounds.top + ancestor.clientTop;
								if (/^(auto|scroll|hidden|clip)$/.test(style.overflowX) && (r.left < left - 1 || r.right > left + ancestor.clientWidth + 1))
									return 'control is horizontally clipped';
								if (/^(auto|scroll|hidden|clip)$/.test(style.overflowY) && (r.top < top - 1 || r.bottom > top + ancestor.clientHeight + 1))
									return 'control is vertically clipped';
							}
							const hit = document.elementFromPoint((r.left + r.right) / 2, (r.top + r.bottom) / 2);
							if (!hit || (hit !== control && !control.contains(hit))) return 'control is covered';
							return '';
						})()`, jsString(menu.selector), i))
						if result != "" {
							t.Fatalf("control %d: %s", i+1, result)
						}
					}
				})
			}
		})
	}
}
