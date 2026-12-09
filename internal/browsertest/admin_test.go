//go:build browser

package browsertest

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	_ "modernc.org/sqlite"
)

// openAdminWorkspace signs the owner in on the origin and opens the first workspace.
func openAdminWorkspace(t *testing.T, tab context.Context, origin string) string {
	t.Helper()
	navigateTo(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/" || /^\/workspaces\/[^/]+$/.test(location.pathname)`, "sign-in did not reach a workspace")
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, `.cards a[href^="/workspaces/"]`)
	}
	waitVisible(t, tab, "[data-workspace-home]")
	return regexp.MustCompile(`^(/workspaces/[^/]+)`).FindString(eval[string](t, tab, "location.pathname"))
}

// navigateTo loads an absolute URL in the tab.
func navigateTo(t *testing.T, tab context.Context, url string) {
	t.Helper()
	run(t, tab, chromedp.Navigate(url))
}

// TestUnconfiguredWebhookEncryptionExplainsControls ports the token secret and webhook
// encryption test, run against the server without webhook encryption configured.
func TestUnconfiguredWebhookEncryptionExplainsControls(t *testing.T) {
	fixture := newFixture(t, fixtureMembers)
	tab := fixture.newTab(t, 1280, 900, "")
	workspacePath := openAdminWorkspace(t, tab, fixture.membersURL)
	navigateTo(t, tab, fixture.membersURL+workspacePath+"/settings/tokens")
	tokenName := fmt.Sprintf("browser token %d", time.Now().UnixMilli())
	fill(t, tab, "#token-name", tokenName)
	eval[any](t, tab, `document.querySelector('input[name="scope"][value="workspace:read"]').click()`)
	click(t, tab, `form[action$="/settings/tokens"] button[name="action"][value="create"]`)
	waitVisible(t, tab, ".success code")
	secret := eval[string](t, tab, `document.querySelector(".success code").textContent`)
	if secret == "" {
		t.Fatal("token secret is empty")
	}
	navigateTo(t, tab, fixture.membersURL+workspacePath+"/settings/tokens")
	eventually(t, tab, fmt.Sprintf(`[...document.querySelectorAll(".settings-record")].some((r) => r.textContent.includes(%s) && r.getClientRects().length > 0)`, jsString(tokenName)), "token record not visible")
	expectCount(t, tab, ".success code", 0)
	if strings.Contains(eval[string](t, tab, "document.body.textContent"), secret) {
		t.Fatal("token secret appears after reload")
	}

	navigateTo(t, tab, fixture.membersURL+workspacePath+"/settings/webhooks")
	expectText(t, tab, "#webhook-secret-key-warning", regexp.MustCompile("ENCRYPTION_KEY"))
	if !eval[bool](t, tab, `Boolean(document.querySelector('form:has(#webhook-name) button[name="action"][value="create"]')?.disabled)`) {
		t.Fatal("webhook create is enabled without encryption")
	}
}

func TestExportPageShowsSlowDownloadGuidance(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 390, 844, "")
	workspace := openAdminWorkspace(t, tab, fixture.baseURL)
	navigateTo(t, tab, fixture.baseURL+workspace+"/settings/export")
	expectText(t, tab, ".settings-panel", regexp.MustCompile("Large exports may take a while"))
	waitVisible(t, tab, `a[data-webmcp-export]`)
	expectNoOverflow(t, tab, 390)
}

// TestAuditHistoryRendersReadOnlyRoute ports the audit history read-only route test.
func TestAuditHistoryRendersReadOnlyRoute(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspacePath := openAdminWorkspace(t, tab, fixture.baseURL)
	navigateTo(t, tab, fixture.baseURL+workspacePath+"/settings/audit?all=1")
	eventually(t, tab, `[...document.querySelectorAll("h1")].some((h) => /Audit history|Historial de auditoría/i.test(h.textContent))`, "audit heading not shown")
	waitVisible(t, tab, "#audit-table")
	expectCount(t, tab, "#audit-table form", 0)
}

func TestAuditHistoryRetriesFailedLoad(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspace := openAdminWorkspace(t, tab, fixture.baseURL)
	script := `(() => {
		const original = window.fetch;
		let fail = true;
		window.fetch = (url, ...options) => {
			if (fail && String(url).includes("/settings/audit?part=table")) {
				fail = false;
				return Promise.reject(new TypeError("offline"));
			}
			return original(url, ...options);
		};
	})()`
	call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: script})
	navigate(t, tab, workspace+"/settings/audit")
	eventually(t, tab, `document.querySelector("#audit-table .lazy-retry") !== null && document.querySelector("#audit-table [role=status]")?.textContent.trim().length > 0`, "audit load failure did not offer a retry")
	click(t, tab, "#audit-table .lazy-retry")
	eventually(t, tab, `document.querySelector("#audit-table:not([data-lazy-src])") !== null`, "audit retry did not load results")
}

func TestAuditHistoryWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspace := openAdminWorkspace(t, tab, fixture.baseURL)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/settings/audit")
	if eval[bool](t, tab, `document.querySelector('#audit-table [role="status"]')?.getClientRects().length > 0`) {
		t.Fatal("loading indicator is visible without JavaScript")
	}
	click(t, tab, `#audit-table a[href*="all=1"]`)
	eventually(t, tab, `new URLSearchParams(location.search).get("all") === "1" && !document.querySelector("#audit-table[data-lazy-src]")`, "audit fallback did not load")
}

func TestCurrencySearchPreservesDraftAndRecovers(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspacePath := openAdminWorkspace(t, tab, fixture.baseURL)
	navigateTo(t, tab, fixture.baseURL+workspacePath+"/settings/currencies")
	eventually(t, tab, `typeof htmx !== "undefined" && document.querySelector('#currency-choice')?.options.length > 2`, "currency search did not initialize")
	eval[any](t, tab, `(() => {
		window.currencySearchSwaps = 0;
		window.currencySearchFinished = 0;
		window.currencySearchRequests = [];
		document.addEventListener("htmx:config:request", event => {
			const ctx = event.detail?.ctx;
			if (!ctx?.sourceElement?.matches('form[method="get"]')) return;
			window.currencySearchRequests.push({
				includedSelection: ctx.request.body.get("new_code") === window.currencyExpectedSelected,
				includedQuery: ctx.request.body.get("q") === window.currencyExpectedQuery,
				selectionDisabled: document.querySelector("#currency-choice").disabled
			});
		});
		document.addEventListener("htmx:after:swap", event => {
			if (event.detail?.ctx?.target?.id === "currency-choice") window.currencySearchSwaps++;
		});
		document.addEventListener("htmx:finally:request", event => {
			if (event.detail?.ctx?.sourceElement?.matches('form[method="get"]')) window.currencySearchFinished++;
		});
	})()`)

	selected := eval[string](t, tab, `document.querySelector('#currency-choice option[value]:not([value=""])').value`)
	query := eval[string](t, tab, `[...document.querySelector('#currency-choice').options].find(o => o.value && o.value !== `+jsString(selected)+`).value`)
	eval[any](t, tab, `window.currencyExpectedSelected = `+jsString(selected)+`; window.currencyExpectedQuery = `+jsString(query))
	selectByLabelID(t, tab, "currency-choice", selected)
	run(t, tab, chromedp.Click(`input[name="default"][value="__new"]`), chromedp.Click(`input[name^="remove_"]`))
	fill(t, tab, `form[method="get"] input[name="q"]`, query)
	draft := `document.querySelector('#currency-choice').value === ` + jsString(selected) + ` &&
		document.querySelector('input[name="default"][value="__new"]').checked &&
		document.querySelector('input[name^="remove_"]').checked`
	waitSearch := func(t *testing.T, predicate, message string) {
		t.Helper()
		deadline := time.Now().Add(actionWait)
		for time.Now().Before(deadline) {
			if eval[bool](t, tab, predicate) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		state := eval[string](t, tab, `JSON.stringify({
			finished: window.currencySearchFinished,
			swaps: window.currencySearchSwaps,
			errorHidden: document.querySelector('#currency-search-error')?.hidden,
			choiceDisabled: document.querySelector('#currency-choice')?.disabled,
			buttonDisabled: document.querySelector('form[method="get"] button[type="submit"]')?.disabled,
			submitting: document.querySelector('form[method="get"]')?.dataset.submitting,
			queryMatches: document.querySelector('#currency-search-query')?.value === window.currencyExpectedQuery,
			choiceMatches: document.querySelector('#currency-choice')?.value === window.currencyExpectedSelected,
			queryOptionPresent: [...document.querySelector('#currency-choice').options].some(o => o.value === window.currencyExpectedQuery),
			requests: window.currencySearchRequests
		})`)
		t.Fatalf("%s: %s", message, state)
	}

	for index, failure := range []string{"400", "422", "500", "network"} {
		t.Run(failure, func(t *testing.T) {
			eval[any](t, tab, `(() => {
				const original = window.fetch;
				window.fetch = (...args) => {
					window.fetch = original;
					if (`+jsString(failure)+` === "network") return Promise.reject(new TypeError("network failure"));
					return Promise.resolve(new Response("", {status: Number(`+jsString(failure)+`)}));
				};
			})()`)
			run(t, tab, chromedp.Click(`form[method="get"] button[type="submit"]`))
			waitSearch(t, fmt.Sprintf(`window.currencySearchFinished === %d && !document.querySelector('#currency-search-error').hidden && !document.querySelector('#currency-choice').disabled && !document.querySelector('form[method="get"] button[type="submit"]').disabled && document.querySelector('form[method="get"]').dataset.submitting !== "true"`, index*2+1), "search failure did not offer a retry")
			if !eval[bool](t, tab, draft) || eval[int](t, tab, `window.currencySearchSwaps`) != index {
				t.Fatal("search failure changed the unsaved settings")
			}
			run(t, tab, chromedp.Click(`form[method="get"] button[type="submit"]`))
			waitSearch(t, fmt.Sprintf(`window.currencySearchFinished === %d && window.currencySearchSwaps === %d && document.querySelector('#currency-search-error').hidden && !document.querySelector('#currency-choice').disabled && !document.querySelector('form[method="get"] button[type="submit"]').disabled && document.querySelector('form[method="get"]').dataset.submitting !== "true" && document.querySelector('#currency-search-query').value === %s && [...document.querySelector('#currency-choice').options].some(o => o.value === %s)`, (index+1)*2, index+1, jsString(query), jsString(query)), "search retry did not recover")
			if !eval[bool](t, tab, draft) {
				t.Fatal("search retry changed the unsaved settings")
			}
		})
	}
}

// TestNotificationsKeyboardAndSpanishNavigation ports the notifications keyboard and Spanish test.
func TestNotificationsKeyboardAndSpanishNavigation(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/notifications")
	eventually(t, tab, `[...document.querySelectorAll("h1")].some((h) => h.textContent.trim() === "Notifications")`, "notifications heading not shown")
	press(t, tab, "\t")
	expectFocused(t, tab, ".skip-link")
	press(t, tab, "\r")
	eventually(t, tab, `location.hash === "#main"`, "skip link did not move to main")

	navigate(t, tab, "/language?locale=es&return_to="+urlQuery("/notifications"))
	expectAttribute(t, tab, "html", "lang", "es")
	eventually(t, tab, `[...document.querySelectorAll("h1")].some((h) => h.textContent.trim() === "Notificaciones")`, "Spanish heading not shown")
	clickByText(t, tab, "Actualizar notificaciones")
	eventually(t, tab, `[...document.querySelectorAll("h1")].some((h) => h.textContent.trim() === "Notificaciones")`, "heading lost after refresh")
}

// TestNotificationsReplayAfterNativeLifetimeReconnect ports the replay test. The unkeyed
// server ends its event streams after one minute, the configured minimum. The page's
// EventSource reports the ended stream as an error and reconnects with its cursor. A notification
// written while the stream is closed must be replayed to the page and counted.
func TestNotificationsReplayAfterNativeLifetimeReconnect(t *testing.T) {
	fixture := newFixture(t, fixtureMembers)
	tab := fixture.newTab(t, 1280, 900, "")
	script := `(() => { window.__esErrors = 0; const NativeEventSource = window.EventSource; window.EventSource = class extends NativeEventSource { constructor(...args) { super(...args); this.addEventListener("error", () => { window.__esErrors++; }); } }; })();`
	call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: script})
	signInOn(t, tab, fixture.membersURL)
	navigateTo(t, tab, fixture.membersURL+"/notifications")
	waitVisible(t, tab, "[data-notification-cursor]")
	eventually(t, tab, `Number.isInteger(Number(document.querySelector("[data-unread-count]")?.textContent.trim()))`, "unread count did not render")

	// Wait for the stream to end, then write the notification while no stream is open.
	deadline := time.Now().Add(100 * time.Second)
	for eval[int](t, tab, `window.__esErrors`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("event stream did not end within its lifetime")
		}
		time.Sleep(500 * time.Millisecond)
	}
	before := eval[int](t, tab, `Number(document.querySelector("[data-unread-count]").textContent.trim())`)
	db, err := sql.Open("sqlite", fixture.membersDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO notifications (user_id, workspace_id, notification_type, title, body, created_at)
		SELECT u.id, wm.workspace_id, 'system', 'Reconnect after lifetime', 'Replay body', strftime('%Y-%m-%dT%H:%M:%fZ','now')
		FROM users u JOIN workspace_members wm ON wm.user_id=u.id WHERE u.email=? LIMIT 1`, fixtureOwnerEmail); err != nil {
		t.Fatalf("write notification: %v", err)
	}
	eventuallyWithin(t, tab, fmt.Sprintf(`Number(document.querySelector("[data-unread-count]")?.textContent.trim()) === %d`, before+1), "replayed notification not counted", 30*time.Second)
}

// signInOn signs the owner in on the origin without navigating away from the origin's login page.
func signInOn(t *testing.T, tab context.Context, origin string) {
	t.Helper()
	navigateTo(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/" || /^\/workspaces\/[^/]+$/.test(location.pathname)`, "sign-in did not reach a workspace")
}
