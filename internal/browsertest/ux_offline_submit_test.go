//go:build browser

package browsertest

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestUXOfflineSubmitRetainsDraftAndRetries(t *testing.T) {
	tab, engagementPath := editDialogEngagementFixture(t)
	clientPath := strings.SplitN(engagementPath, "/clients/", 2)[0] + "/clients"
	navigate(t, tab, clientPath)
	click(t, tab, "[data-client-create]")
	waitVisible(t, tab, "[data-client-dialog]:modal")
	fill(t, tab, "#client-display-name", "Offline submission draft")

	call(t, tab, network.Enable, network.EnableParams{})
	call(t, tab, network.EmulateNetworkConditionsByRule, network.EmulateNetworkConditionsByRuleParams{
		MatchedNetworkConditions: []*network.Conditions{{Offline: true, DownloadThroughput: -1, UploadThroughput: -1}},
	})
	call(t, tab, network.OverrideNetworkState, network.OverrideNetworkStateParams{Offline: true, DownloadThroughput: -1, UploadThroughput: -1})
	if !eval[bool](t, tab, `!navigator.onLine && fetch(location.href, {cache: 'no-store'}).then(() => false, () => true)`, awaitPromise) {
		t.Fatal("browser did not go offline")
	}

	click(t, tab, `form.create button[type="submit"]`)
	eventually(t, tab, `(() => {
		const error = document.querySelector('.toasts .alert-error');
		return error && error.getClientRects().length > 0 && error.textContent.trim().length > 0;
	})()`, "offline submission did not show an error")
	if !eval[bool](t, tab, `document.querySelector('[data-client-dialog]:modal') && document.querySelector('#client-display-name')?.value === 'Offline submission draft' && !document.querySelector('form.create button[type="submit"]').disabled`) {
		t.Fatal("offline submission lost or disabled the draft")
	}

	call(t, tab, network.EmulateNetworkConditionsByRule, network.EmulateNetworkConditionsByRuleParams{MatchedNetworkConditions: []*network.Conditions{}})
	call(t, tab, network.OverrideNetworkState, network.OverrideNetworkStateParams{DownloadThroughput: -1, UploadThroughput: -1})
	if !eval[bool](t, tab, `navigator.onLine && fetch(location.href, {cache: 'no-store'}).then(response => response.ok, () => false)`, awaitPromise) {
		t.Fatal("browser did not reconnect")
	}
	if !eval[bool](t, tab, `document.querySelector('[data-client-dialog]:modal') && document.querySelector('#client-display-name')?.value === 'Offline submission draft'`) {
		t.Fatal("reconnection lost the draft")
	}
	click(t, tab, `form.create button[type="submit"]`)
	eventually(t, tab, `!location.pathname.endsWith('/clients') && document.body.textContent.includes('Offline submission draft')`, "retry did not save the draft")
	navigate(t, tab, clientPath)
	eventually(t, tab, `document.querySelector('#client-list')?.textContent.includes('Offline submission draft')`, "retried draft did not persist")
}
