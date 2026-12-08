//go:build browser

package browsertest

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
)

func TestPendingCatalogInvalidPricePreservesNativeDraft(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	workspace := openWorkspaceSettings(t, tab, "/catalog?create=true")
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/catalog?create=true")
	fill(t, tab, "#catalog-create-name", "Unsaved catalog price")
	fill(t, tab, "#catalog-create-amount", "0.123456789012345678")
	click(t, tab, `[data-catalog-dialog] button[type="submit"]:not([formnovalidate])`)
	eventually(t, tab, `document.querySelector('[role=alert]') && document.querySelector('#catalog-create-name')?.value === 'Unsaved catalog price' && document.querySelector('#catalog-create-amount')?.value === '0.123456789012345678'`, "invalid price did not preserve draft and error")
}
