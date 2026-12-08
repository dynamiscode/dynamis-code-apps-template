//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func catalogPickerCurrency(t *testing.T, tab context.Context, workspace string) string {
	t.Helper()
	navigate(t, tab, workspace+"/settings/currencies")
	code := eval[string](t, tab, `document.querySelector('#currency-choice option[value]:not([value=""])')?.value || ''`)
	if code == "" {
		t.Fatal("no unused currency available for picker fixture")
	}
	run(t, tab, chromedp.SetValue("#currency-choice", code), chromedp.Click(`.settings-page form[method="post"] button[type="submit"]`))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('input[name="remove_%s"]') !== null`, code), "fixture currency was not enabled")
	return code
}

func TestUXCatalogCurrencyPickerKeyboardAndStaleChoice(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	workspace := openWorkspaceSettings(t, tab, "/settings/currencies")
	stale := catalogPickerCurrency(t, tab, workspace)
	replacement := catalogPickerCurrency(t, tab, workspace)
	name := fmt.Sprintf("Currency picker %d", time.Now().UnixNano())
	for range 3 {
		catalogPickerCurrency(t, tab, workspace)
	}

	navigate(t, tab, workspace+"/catalog?create=true")
	fill(t, tab, "#catalog-create-name", name)
	fill(t, tab, "#catalog-create-amount", "12")
	run(t, tab, chromedp.Focus(`[data-catalog-dialog] details > summary`), chromedp.KeyEvent(kb.Enter))
	field := `[data-entry-field]:has(#catalog-create-currency)`
	trigger := field + ` .entry-picker-trigger`
	search := field + ` .entry-picker-search`
	run(t, tab, chromedp.Focus(trigger), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.activeElement === document.querySelector(%s)`, jsString(search)), "opening currency picker did not focus search")
	run(t, tab, chromedp.KeyEvent(strings.ToLower(stale)))
	eventually(t, tab, fmt.Sprintf(`(() => { const options = [...document.querySelectorAll(%s)]; return options.length === 1 && options[0].textContent.includes(%s); })()`, jsString(field+` [role="option"]`), jsString(stale)), "currency search did not filter to the matching option")
	run(t, tab, chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-create-currency').value === %s && document.activeElement === document.querySelector(%s) && document.activeElement.getAttribute('aria-expanded') === 'false'`, jsString(stale), jsString(trigger)), "keyboard selection did not retain currency and restore focus")

	other := fixture.newTab(t, 1280, 900, "")
	signIn(t, other)
	navigate(t, other, workspace+"/settings/currencies")
	click(t, other, `input[name="remove_`+stale+`"]`)
	click(t, other, `.settings-page form[method="post"] button[type="submit"]`)
	eventually(t, other, fmt.Sprintf(`!document.querySelector('input[name="remove_%s"]')`, stale), "fixture currency was not disabled")

	click(t, tab, `[data-catalog-dialog] button[type="submit"]:not([formnovalidate])`)
	eventually(t, tab, fmt.Sprintf(`document.querySelector('[data-catalog-dialog] [role="alert"]') && document.querySelector('#catalog-create-name')?.value === %s && document.querySelector('#catalog-create-amount')?.value === '12' && document.querySelector('#catalog-create-currency')?.value === %s`, jsString(name), jsString(stale)), "stale currency was not rejected with the draft preserved")
	run(t, tab, chromedp.Focus(trigger), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.activeElement === document.querySelector(%s)`, jsString(search)), "currency picker did not reopen after rejection")
	run(t, tab, chromedp.KeyEvent(strings.ToLower(replacement)))
	eventually(t, tab, fmt.Sprintf(`(() => { const options = [...document.querySelectorAll(%s)]; return options.length === 1 && options[0].textContent.includes(%s); })()`, jsString(field+` [role="option"]`), jsString(replacement)), "replacement currency was not found")
	run(t, tab, chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-create-currency').value === %s`, jsString(replacement)), "replacement currency was not selected")
	click(t, tab, `[data-catalog-dialog] button[type="submit"]:not([formnovalidate])`)
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-view')?.textContent.includes(%s) && !document.querySelector('[data-catalog-dialog][open]')`, jsString(name)), "valid replacement did not create the catalog entry")
	href := eval[string](t, tab, fmt.Sprintf(`[...document.querySelectorAll('#catalog-view a')].find(a => a.textContent.trim() === %s)?.getAttribute('href') || ''`, jsString(name)))
	if href == "" {
		t.Fatal("created catalog entry link missing")
	}
	navigate(t, tab, href)
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-view')?.textContent.includes(%s)`, jsString(replacement)), "replacement currency did not persist")
}

func TestUXCatalogCurrencyPickerNativeSearchAndSelection(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	workspace := openWorkspaceSettings(t, tab, "/settings/currencies")
	currency := eval[string](t, tab, `(() => {
		const initials = new Set([...document.querySelectorAll('input[name^="remove_"]')].map(input => input.name.slice(7, 8)));
		return [...document.querySelector('#currency-choice').options].find(option => option.value && !initials.has(option.value[0]))?.value || '';
	})()`)
	if currency == "" {
		t.Fatal("no unused currency with a unique initial available for native picker fixture")
	}
	run(t, tab, chromedp.SetValue("#currency-choice", currency), chromedp.Click(`.settings-page form[method="post"] button[type="submit"]`))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('input[name="remove_%s"]') !== null`, currency), "fixture currency was not enabled")
	name := fmt.Sprintf("Native currency picker %d", time.Now().UnixNano())
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/catalog?create=true")
	fill(t, tab, "#catalog-create-name", name)
	fill(t, tab, "#catalog-create-amount", "12")
	run(t, tab, chromedp.Focus(`[data-catalog-dialog] details > summary`), chromedp.KeyEvent(kb.Enter))
	run(t, tab, chromedp.Focus("#catalog-create-currency-search"), chromedp.KeyEvent(strings.ToLower(currency)), chromedp.KeyEvent(kb.Tab), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-create-name')?.value === %s && document.querySelector('#catalog-create-amount')?.value === '12' && document.querySelector('#catalog-create-currency-search')?.value === %s && [...document.querySelector('#catalog-create-currency').options].some(o => o.value === %s && !o.hidden)`, jsString(name), jsString(strings.ToLower(currency)), jsString(currency)), "native search lost the draft or matching currency")
	moveUp := eval[bool](t, tab, fmt.Sprintf(`(() => { const select = document.querySelector('#catalog-create-currency'); return [...select.options].findIndex(option => option.value === %s) < select.selectedIndex; })()`, jsString(currency)))
	key := kb.ArrowDown
	if moveUp {
		key = kb.ArrowUp
	}
	run(t, tab, chromedp.Click("#catalog-create-currency"), chromedp.KeyEvent(key), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-create-currency').value === %s`, jsString(currency)), "native keyboard selection failed")
	click(t, tab, `[data-catalog-dialog] button[type="submit"]:not([formnovalidate])`)
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-view')?.textContent.includes(%s) && !document.querySelector('[data-catalog-dialog][open]')`, jsString(name)), "native picker did not create the catalog entry")
	href := eval[string](t, tab, fmt.Sprintf(`[...document.querySelectorAll('#catalog-view a')].find(a => a.textContent.trim() === %s)?.getAttribute('href') || ''`, jsString(name)))
	if href == "" {
		t.Fatal("created catalog entry link missing")
	}
	navigate(t, tab, href)
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#catalog-view')?.textContent.includes(%s)`, jsString(currency)), "native currency selection did not persist")
}
