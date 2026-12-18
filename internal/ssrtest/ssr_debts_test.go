//go:build browser

package ssrtest

import (
	"fmt"
	"net/url"
	"path"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// The same ordinary-form journey exercises the template and the generated finance profile.
func TestSSRDebtNativeJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) {
			_, caFile := workspaceSMTP(t)
			origin, workspace, _ := startSSRWorkspaceAppWithDB(t, app, caFile)
			tab := fixture.newTab(t, 320, 800, "")
			navigate(t, tab, origin+"/login")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			click(t, tab, `form:has(#email) button[type="submit"]`)
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
			disableJS(t, tab)
			base := fmt.Sprintf("%s/workspaces/%d/finance", origin, workspace)

			navigate(t, tab, base+"/suppliers/new")
			fill(t, tab, "#supplier-name", "Debt supplier")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Supplier saved.')`, "supplier creation failed")
			supplierURL := tab.URL()
			parsed, err := url.Parse(supplierURL)
			must(t, err)
			supplierID := path.Base(parsed.Path)
			if supplierID == "new" || supplierID == "." || supplierID == "" {
				t.Fatalf("invalid supplier URL: %s", supplierURL)
			}

			navigate(t, tab, base+"/accounts/new")
			fill(t, tab, "#account-name", "Debt cash")
			_, err = tab.SelectOption("#account-currency", playwright.SelectOptionValues{Values: &[]string{"USD"}})
			must(t, err)
			fill(t, tab, "#account-amount", "100.00")
			fill(t, tab, "#account-date", "2024-01-01")
			fill(t, tab, "#account-reference", "Opening account")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Account saved.')`, "account creation failed")

			navigate(t, tab, base+"/debts/new")
			must(t, tab.Locator("#counterparty").Focus())
			must(t, tab.Keyboard().Press("Tab"))
			if !eval[bool](t, tab, `document.activeElement?.id === 'clientId'`) {
				t.Fatal("keyboard did not reach client field")
			}
			fill(t, tab, "#supplierId", supplierID)
			fill(t, tab, "#principal", "0")
			fill(t, tab, "#currency", "USD")
			fill(t, tab, "#startOn", "2024-01-01")
			fill(t, tab, "#reason", "Historical loan")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Check the counterparty') && document.querySelector('input[name="supplierId"]').value !== ''`, "invalid debt draft was not retained")
			fill(t, tab, `input[name="principal"]`, "12.34")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Debt supplier') && document.body.textContent.includes('12.34') && document.body.textContent.includes('We owe')`, "opening debt was not created")
			debtURL := tab.URL()
			if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
				t.Fatal("debt detail overflows at 320px")
			}

			click(t, tab, `a:has-text("Record a principal movement first")`)
			_, err = tab.SelectOption("#accountId", playwright.SelectOptionValues{Labels: &[]string{"Debt cash · USD"}})
			must(t, err)
			_, err = tab.SelectOption("#direction", playwright.SelectOptionValues{Values: &[]string{"out"}})
			must(t, err)
			fill(t, tab, "#amount", "12.34")
			fill(t, tab, "#effectiveOn", "2024-01-02")
			fill(t, tab, "#reference", "Repayment evidence")
			fill(t, tab, "#reason", "Historical repayment")
			must(t, tab.Locator(`button[value="review"]`).Focus())
			must(t, tab.Keyboard().Press("Enter"))
			eventually(t, tab, `document.body.textContent.includes('Review principal movement') && document.body.textContent.includes('Repayment evidence') && document.body.textContent.includes('Historical repayment')`, "principal movement review missing")
			if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
				t.Fatal("principal review overflows at 320px")
			}
			click(t, tab, `button[value="save"]`)
			eventually(t, tab, `document.body.textContent.includes('Record principal repayment') && !!document.querySelector('select[name="movementId"] option:not([disabled])')`, "principal movement was not available for repayment")

			movementID := eval[string](t, tab, `document.querySelector('#movementId option:not([disabled])').value`)
			_, err = tab.SelectOption("#movementId", playwright.SelectOptionValues{Values: &[]string{movementID}})
			must(t, err)
			fill(t, tab, "#amount", "13.00")
			click(t, tab, `button[value="review"]`)
			eventually(t, tab, `document.body.textContent.includes('Check the counterparty') && document.querySelector('input[name="amount"]').value === '13.00'`, "overpayment was not rejected with draft retained")
			fill(t, tab, `input[name="amount"]`, "12.34")
			click(t, tab, `button[value="review"]`)
			eventually(t, tab, `document.body.textContent.includes('Review principal repayment') && document.body.textContent.includes('12.34') && document.body.textContent.includes('0.00')`, "repayment effect was not reviewed")
			click(t, tab, `button[value="save"]`)
			eventually(t, tab, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('Settled') && document.body.textContent.includes('Principal repayment history') && document.body.textContent.includes('12.34')`, "repayment was not recorded and settled")
			if strings.Split(tab.URL(), "?")[0] != strings.Split(debtURL, "?")[0] {
				t.Fatal("repayment returned a different debt")
			}

			navigate(t, tab, supplierURL)
			eventually(t, tab, `document.body.textContent.includes('Linked debts') && document.body.textContent.includes('Settled') && document.body.textContent.includes('Principal repayments') && document.body.textContent.includes('12.34')`, "supplier debt history missing")
			if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
				t.Fatal("supplier history overflows at 320px")
			}
			click(t, tab, `a:has-text("We owe")`)
			eventually(t, tab, `document.body.textContent.includes('Principal repayment history') && document.body.textContent.includes('Settled')`, "supplier history did not open the debt")
		})
	}
}

func TestSSRDebtLargeNewLoanNativeJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) {
			_, caFile := workspaceSMTP(t)
			origin, workspace, _ := startSSRWorkspaceAppWithDB(t, app, caFile)
			tab := fixture.newTab(t, 320, 800, "")
			navigate(t, tab, origin+"/login")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			click(t, tab, `form:has(#email) button[type="submit"]`)
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
			disableJS(t, tab)
			base := fmt.Sprintf("%s/workspaces/%d/finance", origin, workspace)

			navigate(t, tab, base+"/accounts/new")
			fill(t, tab, "#account-name", "Large loan account")
			_, err := tab.SelectOption("#account-currency", playwright.SelectOptionValues{Values: &[]string{"USD"}})
			must(t, err)
			fill(t, tab, "#account-amount", "0")
			fill(t, tab, "#account-date", "2024-01-01")
			fill(t, tab, "#account-reference", "Opening account")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Account saved.')`, "account creation failed")

			navigate(t, tab, base+"/debts/movement?returnTo=new")
			_, err = tab.SelectOption("#accountId", playwright.SelectOptionValues{Labels: &[]string{"Large loan account · USD"}})
			must(t, err)
			_, err = tab.SelectOption("#direction", playwright.SelectOptionValues{Values: &[]string{"in"}})
			must(t, err)
			fill(t, tab, "#amount", "90071992547409.93")
			fill(t, tab, "#effectiveOn", "2024-01-02")
			fill(t, tab, "#reference", "Large loan proceeds")
			fill(t, tab, "#reason", "Historical loan proceeds")
			click(t, tab, `button[value="review"]`)
			eventually(t, tab, `document.body.textContent.includes('Review principal movement') && document.body.textContent.includes('90071992547409.93')`, "large loan movement was not reviewed exactly")
			click(t, tab, `button[value="save"]`)
			eventually(t, tab, `location.pathname.endsWith('/finance/debts/new') && !!document.querySelector('#movementId option[value]:not([value=""])')`, "loan movement was not available")

			loanMovement := eval[string](t, tab, `document.querySelector('#movementId option[value]:not([value=""])').value`)
			_, err = tab.SelectOption("#movementId", playwright.SelectOptionValues{Values: &[]string{loanMovement}})
			must(t, err)
			fill(t, tab, "#counterparty", "Large loan lender")
			_, err = tab.SelectOption("#direction", playwright.SelectOptionValues{Values: &[]string{"owe"}})
			must(t, err)
			fill(t, tab, "#principal", "90071992547409.93")
			fill(t, tab, "#currency", "USD")
			fill(t, tab, "#startOn", "2024-01-02")
			fill(t, tab, "#reason", "Historical loan")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Debt saved.') && document.body.textContent.includes('90,071,992,547,409.93') && document.body.textContent.includes('Loan movement')`, "large linked loan was not displayed exactly")

			click(t, tab, `a:has-text("Record a principal movement first")`)
			_, err = tab.SelectOption("#accountId", playwright.SelectOptionValues{Labels: &[]string{"Large loan account · USD"}})
			must(t, err)
			_, err = tab.SelectOption("#direction", playwright.SelectOptionValues{Values: &[]string{"out"}})
			must(t, err)
			fill(t, tab, "#amount", "90071992547409.93")
			fill(t, tab, "#effectiveOn", "2024-01-03")
			fill(t, tab, "#reference", "Large loan repayment")
			fill(t, tab, "#reason", "Historical repayment")
			click(t, tab, `button[value="review"]`)
			eventually(t, tab, `document.body.textContent.includes('Review principal movement') && document.body.textContent.includes('90,071,992,547,409.93')`, "exact account snapshot was not reviewed")
			click(t, tab, `button[value="save"]`)
			eventually(t, tab, `!!document.querySelector('#movementId option:not([disabled])')`, "large repayment movement was unavailable")

			repaymentMovement := eval[string](t, tab, `document.querySelector('#movementId option:not([disabled])').value`)
			_, err = tab.SelectOption("#movementId", playwright.SelectOptionValues{Values: &[]string{repaymentMovement}})
			must(t, err)
			fill(t, tab, "#amount", "90071992547409.93")
			click(t, tab, `button[value="review"]`)
			eventually(t, tab, `document.body.textContent.includes('Review principal repayment') && document.body.textContent.includes('90,071,992,547,409.93') && document.body.textContent.includes('0.00')`, "large repayment preview was not exact")
			click(t, tab, `button[value="save"]`)
			eventually(t, tab, `document.body.textContent.includes('Settled') && document.body.textContent.includes('90,071,992,547,409.93') && document.body.textContent.includes('Principal repayment history')`, "large repayment did not settle exactly")
		})
	}
}
