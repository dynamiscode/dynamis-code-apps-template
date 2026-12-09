//go:build browser

package browsertest

import (
	"fmt"
	"net/url"
	"testing"
)

func TestTransactionListHistoryPreservesClientPickerDraft(t *testing.T) {
	fixture := newFixture(t)
	owner := fixture.newTab(t, 1280, 900, "")
	workspace := fixture.openIsolatedFiles(t, owner)
	navigate(t, owner, workspace+"/clients/new")
	fillByLabel(t, owner, "Display name", "List picker client")
	clickByText(t, owner, "Create client")
	eventually(t, owner, `/\/clients\/[^/?]+$/.test(location.pathname)`, "client was not created")

	path := workspace + "/transactions"
	for _, entry := range []struct{ description, method string }{
		{"List history cash", "cash"},
		{"List history card", "card"},
	} {
		navigate(t, owner, path+"?view=record")
		fill(t, owner, "#transactions-description", entry.description)
		fill(t, owner, "#transactions-amount", "125")
		selectByLabelID(t, owner, "transactions-currency", "USD")
		selectByLabelID(t, owner, "transactions-method", entry.method)
		click(t, owner, `[data-transactions-submit]`)
		eventually(t, owner, fmt.Sprintf(`document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes(%s)`, jsString(entry.description)), "transaction was not recorded")
	}

	query := url.Values{"filter": {"payment_method:equals:cash"}, "limit": {"10"}}
	navigate(t, owner, path+"?"+query.Encode())
	eventually(t, owner, `document.querySelector('.list-filter-chip') && document.querySelector('#list-results')?.textContent.includes('List history cash') && !document.querySelector('#list-results')?.textContent.includes('List history card')`, "cash filter did not restrict transactions")
	click(t, owner, "#list-filter-add summary")
	click(t, owner, `#list-filter-add [data-filter-field="client_id"]`)
	waitVisible(t, owner, "#transactions-filter-search")
	fill(t, owner, "#transactions-filter-search", "List picker draft")
	clientID := eval[string](t, owner, `[...document.querySelector('#transactions-filter-client').options].find(option => option.textContent.trim() === 'List picker client')?.value || ''`)
	if clientID == "" {
		t.Fatal("client picker option missing")
	}
	selectByLabelID(t, owner, "transactions-filter-client", clientID)
	click(t, owner, ".list-page-size summary")
	click(t, owner, `.list-page-size a[href*="limit=50"]`)

	assertState := func(limit string) {
		t.Helper()
		eventually(t, owner, fmt.Sprintf(`(() => {
			const p = new URLSearchParams(location.search);
			const results = document.querySelector('#list-results')?.textContent || '';
			return p.get('filter') === 'payment_method:equals:cash' && p.get('limit') === %s &&
				document.querySelector('.list-filter-chip') && results.includes('List history cash') && !results.includes('List history card') &&
				document.querySelector('#transactions-filter-search')?.value === 'List picker draft' &&
				document.querySelector('#transactions-filter-client')?.value === %s;
		})()`, jsString(limit), jsString(clientID)), "history lost the filter, results, page size, or client picker draft")
	}
	assertState("50")
	eval[any](t, owner, `history.back()`)
	eventually(t, owner, `new URLSearchParams(location.search).get('limit') === '10'`, "history back did not restore page-size URL")
	assertState("10")
	eval[any](t, owner, `history.forward()`)
	eventually(t, owner, `new URLSearchParams(location.search).get('limit') === '50'`, "history forward did not restore page-size URL")
	assertState("50")

	outsider := fixture.newTab(t, 1280, 900, "")
	signInAs(t, outsider, fixtureOwnerEmail, fixturePassword)
	navigate(t, outsider, path+"?"+query.Encode())
	if eval[bool](t, outsider, `document.body.textContent.includes('List history cash') || !!document.querySelector('#transactions-filter-client')`) {
		t.Fatal("non-member can see transaction results or the client picker")
	}
}
