//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"github.com/chromedp/cdproto/emulation"
)

func TestUXCatalogPriceConflictRecovery(t *testing.T) {
	for _, mode := range []string{"javascript", "native"} {
		t.Run(mode, func(t *testing.T) {
			tab, path, service, _, _, actor, workspace, entry := catalogActionFixture(t)
			if mode == "native" {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, path)
			priceID := entry.Prices[0].ID
			field := "#catalog-edit-variant-" + priceID.String()
			form := `form[action$="/prices/` + priceID.String() + `/edit"]`
			click(t, tab, `details:has(`+field+`) > summary`)
			waitVisible(t, tab, field)
			fill(t, tab, field, "My price draft")

			if err := service.UpdatePrice(context.Background(), actor, workspace, entry.ID, priceID, catalog.PriceOption{Mode: "manual", Currency: "USD", Variant: "Changed elsewhere"}); err != nil {
				t.Fatal(err)
			}
			click(t, tab, form+` button[type=submit]:not([formnovalidate])`)
			eventually(t, tab, fmt.Sprintf(`document.querySelector(%s)?.value === 'My price draft' && document.querySelector(%s + ' [role=alert]') && document.body.textContent.includes('Changed elsewhere')`, jsString(field), jsString(form)), "conflict did not preserve the price draft and show the current value")
			click(t, tab, form+` button[type=submit]:not([formnovalidate])`)
			eventually(t, tab, `document.querySelector('#catalog-view')?.textContent.includes('My price draft') && !document.querySelector('[role=alert]')`, "retry did not save the recovered price")
			navigate(t, tab, path)
			eventually(t, tab, `document.querySelector('#catalog-view')?.textContent.includes('My price draft')`, "recovered price did not persist")
		})
	}
}
