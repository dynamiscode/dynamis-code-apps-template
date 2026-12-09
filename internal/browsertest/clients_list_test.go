//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// signIn signs the owner in on the tab and waits for the home page.
func signIn(t *testing.T, tab context.Context) {
	t.Helper()
	navigate(t, tab, "/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/" || /^\/workspaces\/[^/]+$/.test(location.pathname)`, "sign-in did not reach a workspace")
}

// openClients signs in and opens the clients list of the first workspace.
func openClients(t *testing.T, tab context.Context) {
	t.Helper()
	signIn(t, tab)
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, ".cards a")
	}
	waitVisible(t, tab, "[data-workspace-home]")
	click(t, tab, ".workspace-cards a[href$='/clients']")
	waitVisible(t, tab, "#client-list")
}

// ensureClient gives list-layout tests a row even in a freshly bootstrapped workspace.
func ensureClient(t *testing.T, tab context.Context) {
	t.Helper()
	path := eval[string](t, tab, "location.pathname")
	if eval[bool](t, tab, `Boolean(document.querySelector(".list-view-table tbody tr"))`) {
		return
	}
	navigate(t, tab, path+"/new")
	fillByLabel(t, tab, "Display name", "Browser list fixture")
	clickByText(t, tab, "Create client")
	eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "fixture creation did not open client detail")
	navigate(t, tab, path)
	waitVisible(t, tab, ".list-view-table tbody tr")
}

func TestListFilterFieldSelectionStaysLocalAndReloadCloses(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	start := eval[string](t, tab, `location.href`)
	eval[bool](t, tab, `window.__filterPageMarker = true`)
	click(t, tab, "#list-filter-add summary")
	run(t, tab, chromedp.Focus(`#list-filter-add [data-filter-field]`), chromedp.KeyEvent("\r"))
	waitVisible(t, tab, "#list-filter-add .client-add-step")
	if got := eval[string](t, tab, `location.href`); got != start {
		t.Fatalf("field selection navigated: %q -> %q", start, got)
	}
	eventually(t, tab, `window.__filterPageMarker === true && document.activeElement.closest(".client-add-step") !== null`, "field selection reloaded the page or failed to move focus")
	click(t, tab, "#list-filter-add [data-filter-back]")
	waitVisible(t, tab, "#list-filter-add [data-filter-field]")
	eventually(t, tab, `document.querySelector("#list-filter-add details").open && document.activeElement.matches("#list-filter-add [data-filter-field]")`, "back must keep the menu open and restore field focus")
	run(t, tab, chromedp.Reload())
	waitVisible(t, tab, "#list-filter-add summary")
	eventually(t, tab, `!document.querySelector("#list-filter-add details").open`, "filter menu reopened on reload")
	longValue := strings.Repeat("longfiltervalue", 40)
	navigate(t, tab, eval[string](t, tab, "location.pathname")+"?"+url.Values{"filter": {"displayName:contains:" + longValue}}.Encode())
	waitVisible(t, tab, ".list-filter-chip-remove")
	if !eval[bool](t, tab, `(() => {
		const chip = document.querySelector(".list-filter-chip");
		const label = chip.querySelector(".list-filter-chip-label");
		const remove = chip.querySelector(".list-filter-chip-remove");
		const strip = chip.closest(".list-filter-chips");
		return label.tagName === "SPAN" && label.querySelectorAll("strong").length === 2 &&
			!label.querySelector("a, button") && remove.getAttribute("aria-label") &&
			remove.getBoundingClientRect().width >= 44 && remove.getBoundingClientRect().height >= 44 &&
			chip.getBoundingClientRect().right <= strip.getBoundingClientRect().right + 1 &&
			chip.scrollWidth <= chip.clientWidth + 1;
	})()`) {
		t.Fatal("filter pill is interactive, inaccessible, or overflows")
	}
}

// clickByText clicks the first visible button, link, summary or submit whose text contains name.
func clickByText(t *testing.T, tab context.Context, name string) {
	t.Helper()
	found := eval[bool](t, tab, fmt.Sprintf(`(() => {
		const want = %s.toLowerCase();
		const element = [...document.querySelectorAll("button, a, summary, input[type=submit]")]
			.find((el) => el.getClientRects().length > 0 && (el.textContent || el.value || "").trim().toLowerCase().includes(want));
		if (!element) return false;
		window.__bt = 1;
		element.click();
		return true;
	})()`, jsString(name)))
	if !found {
		t.Fatalf("no visible control named %q", name)
	}
	settle(t, tab)
}

// labelledControl is the JavaScript that finds the control labelled by name.
func labelledControl(name string) string {
	return fmt.Sprintf(`(() => {
		const want = %s.toLowerCase();
		const label = [...document.querySelectorAll("label")].find((l) => l.textContent.trim().toLowerCase().includes(want));
		return label && (label.htmlFor ? document.getElementById(label.htmlFor) : label.querySelector("input, select, textarea"));
	})()`, jsString(name))
}

// fillByLabel sets the control labelled name and fires the input and change events.
func fillByLabel(t *testing.T, tab context.Context, name, value string) {
	t.Helper()
	eventually(t, tab, fmt.Sprintf("(() => { return Boolean(%s); })()", labelledControl(name)), fmt.Sprintf("no control labelled %q yet", name))
	if !eval[bool](t, tab, fmt.Sprintf(`(() => { const control = %s; if (!control) return false;
		control.value = %s;
		control.dispatchEvent(new Event("input", { bubbles: true }));
		control.dispatchEvent(new Event("change", { bubbles: true }));
		return true; })()`, labelledControl(name), jsString(value))) {
		t.Fatalf("no control labelled %q", name)
	}
}

func expectLabelValue(t *testing.T, tab context.Context, name, want string) {
	t.Helper()
	eventually(t, tab, fmt.Sprintf(`(() => { const control = %s; return Boolean(control) && control.value === %s; })()`,
		labelledControl(name), jsString(want)), fmt.Sprintf("label %q does not hold %q", name, want))
}

func expectRealtime(t *testing.T, tab context.Context, pattern string) {
	t.Helper()
	eventually(t, tab, fmt.Sprintf(`(() => { const el = document.querySelector("#realtime-status"); return Boolean(el) && new RegExp(%s).test(el.textContent); })()`, jsString(pattern)),
		"realtime status does not match "+pattern)
}

// setAccountTheme saves the owner's theme through the account profile endpoint, as the
// Playwright helper did, and returns a restore function.
func setAccountTheme(t *testing.T, tab context.Context, theme string) func() {
	t.Helper()
	navigate(t, tab, "/account")
	previous := eval[string](t, tab, `document.querySelector('form[action="/account/profile"] [name="theme"]').value`)
	save := func(value string) {
		status := eval[string](t, tab, fmt.Sprintf(`(async () => {
			const form = document.querySelector('form[action="/account/profile"]');
			const body = new URLSearchParams();
			for (const name of ["csrf", "timezone", "locale", "display_name"]) body.set(name, form.querySelector('[name="' + name + '"]').value);
			body.set("theme", %s);
			const response = await fetch("/account/profile", { method: "POST", body, redirect: "manual", credentials: "same-origin" });
			return response.type === "opaqueredirect" ? "303" : String(response.status);
		})()`, jsString(value)), awaitPromise)
		if status != "303" {
			t.Fatalf("account theme update returned %s", status)
		}
	}
	save(theme)
	return func() { navigate(t, tab, "/account"); save(previous) }
}

// acceptDialogs accepts every JavaScript dialog the tab opens, as page.once("dialog") did.
func acceptDialogs(tab context.Context) {
	_ = chromedp.Listen(tab, func(ev any) {
		if _, ok := ev.(*page.EventJavascriptDialogOpening); ok {
			go func() {
				_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
					return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: true})
				})
			}()
		}
	})
}

func TestDropdownActionsWork(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	click(t, tab, `.list-toolbar > details:has(.list-views-panel) > summary`)
	eventually(t, tab, `document.querySelector('.list-views-panel .list-view-option')?.getClientRects().length > 0`, "views menu did not open")
	click(t, tab, `a[href$="/engagements"]`)
	waitVisible(t, tab, `#engagement-view .feature-list-heading-actions details > summary`)
	click(t, tab, `#engagement-view .feature-list-heading-actions details > summary`)
	eventually(t, tab, `[...document.querySelectorAll('#engagement-view .feature-list-heading-actions .dropdown-content .menu > li > a')].filter(a => a.getClientRects().length > 0).length >= 2`, "engagement actions did not open")
}

func TestClientFilterTriggerKeyboard(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	waitVisible(t, tab, "#list-filter-add summary")
	run(t, tab, chromedp.Focus("#list-filter-add summary"), chromedp.KeyEvent("\r"))
	eventually(t, tab, `document.querySelector('#list-filter-add details').open`, "keyboard did not open filter")
}

func TestClientSelectionAndNameHoverIndependently(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	waitVisible(t, tab, ".list-view-table tbody .list-select-cell")
	moveTo := func(selector string) {
		t.Helper()
		point := eval[[]float64](t, tab, fmt.Sprintf(`(() => {
			const r = document.querySelector(%s).getBoundingClientRect();
			return [r.left + r.width / 2, r.top + r.height / 2];
		})()`, jsString(selector)))
		call(t, tab, input.DispatchMouseEvent, input.DispatchMouseEventParams{Type: input.DispatchMouseEventTypeMouseMoved, X: point[0], Y: point[1]})
	}
	moveTo(".list-view-table tbody .list-linked-cell")
	if !eval[bool](t, tab, `(() => {
		const row = document.querySelector('.list-view-table tbody tr');
		const initials = row.querySelector('.list-linked-cell .list-initials');
		return initials.getClientRects().length > 0;
	})()`) {
		t.Fatal("name hover hid the initials")
	}
	moveTo(".list-view-table tbody .list-select-cell")
	if !eval[bool](t, tab, `document.querySelector('.list-view-table tbody .list-select-cell input')?.getClientRects().length > 0`) {
		t.Fatal("selection control became inaccessible on hover")
	}
}

func TestClientRowActionsKeyboard(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	waitVisible(t, tab, ".list-view-table tbody .list-actions-cell summary")
	run(t, tab, chromedp.Focus(".list-view-table tbody .list-actions-cell summary"), chromedp.KeyEvent("\r"))
	eventually(t, tab, `document.querySelector('.list-view-table tbody .list-actions-cell details').open`, "keyboard did not open row actions")
}

func TestClientsSortableHeaderCoversCell(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	header := `.list-view-table th[data-column="displayName"]`
	waitVisible(t, tab, header+` > a`)
	run(t, tab, chromedp.Focus(header+` > a`), chromedp.KeyEvent("\r"))
	eventually(t, tab, `document.querySelector('.list-view-table th[data-column="displayName"]').getAttribute('aria-sort') === 'ascending'`, "keyboard sorting did not activate ascending order")
	run(t, tab, chromedp.Focus(header+` > a`), chromedp.KeyEvent("\r"))
	eventually(t, tab, `document.querySelector('.list-view-table th[data-column="displayName"]').getAttribute('aria-sort') === 'descending'`, "keyboard sorting did not activate descending order")
}

func TestClientSearchRefreshesSavedViewContext(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	name := fmt.Sprintf("Search context %d", time.Now().UnixNano())
	click(t, tab, "#list-view-menu > summary")
	if !eval[bool](t, tab, `document.querySelector(".list-views-save").open`) {
		click(t, tab, ".list-views-save > summary")
	}
	fill(t, tab, "#list-view-save-name", name)
	click(t, tab, `.list-views-save button[type="submit"]`)
	eventually(t, tab, fmt.Sprintf(`document.querySelector("#list-view-menu")?.textContent.includes(%s)`, jsString(name)), "saved view did not appear")

	eval[any](t, tab, `window.__searchRequests = 0; document.addEventListener("htmx:before:request", event => {
		if (event.detail?.ctx?.sourceElement?.matches(".list-search")) window.__searchRequests++;
	})`)
	fill(t, tab, "#list-search", "zz-no-client-matches-9841")
	eventually(t, tab, `document.querySelector("#client-empty-state") !== null`, "search results did not arrive")
	eventually(t, tab, `document.querySelector(".list-view-apply input[name=q]")?.value === "zz-no-client-matches-9841"`, "saved view did not receive the current search")
	if got := eval[int](t, tab, `window.__searchRequests`); got != 1 {
		t.Fatalf("search sent %d requests, want 1", got)
	}
	click(t, tab, "#list-view-menu > summary")
	click(t, tab, ".list-view-apply button")
	eventually(t, tab, `new URLSearchParams(location.search).get("q") === "zz-no-client-matches-9841"`, "applying saved view lost the search")
}

func TestClientSearchCanceledSwapKeepsViewDraft(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	click(t, tab, "#list-view-menu > summary")
	if !eval[bool](t, tab, `document.querySelector(".list-views-save").open`) {
		click(t, tab, ".list-views-save > summary")
	}
	fill(t, tab, "#list-view-save-name", "Unfinished view")
	eval[any](t, tab, `window.__discardPrompted = false; window.confirm = () => { window.__discardPrompted = true; return false; }`)
	fill(t, tab, "#list-search", "zz-no-client-matches-9841")
	eventually(t, tab, `window.__discardPrompted`, "search did not warn about the saved view draft")
	if !eval[bool](t, tab, `document.querySelector("#list-view-save-name")?.value === "Unfinished view" && document.querySelector(".list-view-table tbody tr") !== null`) {
		t.Fatal("canceling the swap did not preserve the draft and previous results")
	}
}
func TestClientSearchKeepsLiveSort(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	click(t, tab, `.list-view-table th[data-column="displayName"] > a`)
	eventually(t, tab, `new URLSearchParams(location.search).has("sort")`, "sort did not update the URL")
	sort := eval[string](t, tab, `new URLSearchParams(location.search).get("sort")`)
	order := eval[string](t, tab, `new URLSearchParams(location.search).get("order") || ""`)
	fill(t, tab, "#list-search", "zz-no-client-matches-9841")
	eventually(t, tab, `document.querySelector("#client-empty-state") !== null`, "search results did not arrive")
	eventually(t, tab, fmt.Sprintf(`new URLSearchParams(location.search).get("q") === "zz-no-client-matches-9841" && new URLSearchParams(location.search).get("sort") === %s && (new URLSearchParams(location.search).get("order") || "") === %s`, jsString(sort), jsString(order)), "search lost the current sort or order")
}

func TestClientSearchSupersedesPendingSort(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	if eval[bool](t, tab, `document.querySelector(".toasts .alert-error") !== null`) {
		t.Fatal("unexpected failure toast before the race")
	}
	eval[any](t, tab, `document.addEventListener("htmx:finally:request", event => {
		if (event.detail?.ctx?.request?.signal?.aborted) window.__listRequestAborted = true;
	})`)

	held := make(chan struct{}, 1)
	release := make(chan struct{})
	continued := make(chan struct{}, 1)
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*part=results*", RequestStage: fetch.RequestStageResponse}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			isSort := strings.Contains(paused.Request.URL, "sort=")
			if isSort {
				held <- struct{}{}
				<-release
			}
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
			if isSort {
				continued <- struct{}{}
			}
		}()
	})

	click(t, tab, `.list-view-table th[data-column="displayName"] > a`)
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("sort response was not held")
	}
	fill(t, tab, "#list-search", "zz-no-client-matches-9841")
	eventually(t, tab, `document.querySelector("#client-empty-state") !== null`, "search results did not arrive")
	close(release)
	released = true
	select {
	case <-continued:
	case <-time.After(actionWait):
		t.Fatal("held sort response was not released")
	}
	eventually(t, tab, `window.__listRequestAborted === true`, "superseded request did not finish cancellation")
	if !eval[bool](t, tab, `document.querySelector("#client-empty-state") !== null && document.querySelector(".list-view-table tbody tr") === null`) {
		t.Fatal("older sort response replaced the newer search results")
	}
	if eval[bool](t, tab, `document.querySelector(".toasts .alert-error") !== null`) {
		t.Fatal("superseded sort showed a failure toast")
	}
}

func TestClientSearchFailureKeepsResultsAndRetries(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*part=results*", RequestStage: fetch.RequestStageRequest}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
		}()
	})
	fill(t, tab, "#list-search", "zz-no-client-matches-9841")
	eventually(t, tab, `!document.querySelector(".list-search-status").hidden`, "search failure was not shown")
	if !eval[bool](t, tab, `Boolean(document.querySelector(".list-view-table tbody tr"))`) {
		t.Fatal("failed search replaced the previous results")
	}
	call(t, tab, fetch.Disable, cdp.Empty{})
	run(t, tab, chromedp.Focus("#list-search"), chromedp.KeyEvent("\r"))
	eventually(t, tab, `document.querySelector("#client-empty-state") !== null && document.querySelector(".list-search-status").hidden`, "search retry did not update results")
}

func TestClientCreateFailureKeepsDraft(t *testing.T) {
	fixture := newFixture(t)
	for _, failure := range []string{"server", "forbidden", "network"} {
		t.Run(failure, func(t *testing.T) {
			tab := fixture.newTab(t, 1280, 900, "")
			openClients(t, tab)
			click(t, tab, "[data-client-create]")
			waitVisible(t, tab, "[data-client-dialog]:modal")
			fill(t, tab, "#client-display-name", "Preserved client draft")
			eval[bool](t, tab, `(() => { htmx.config.noSwap = [204, 304]; return true; })()`)
			call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/clients/new", RequestStage: fetch.RequestStageRequest}}})
			_ = chromedp.Listen(tab, func(ev any) {
				paused, ok := ev.(*fetch.EventRequestPaused)
				if !ok {
					return
				}
				go func() {
					_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
						if failure == "network" {
							return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
						}
						status := int64(503)
						if failure == "forbidden" {
							status = 403
						}
						return cdp.Call(ctx, target, fetch.FulfillRequest, fetch.FulfillRequestParams{
							RequestID: paused.RequestID, ResponseCode: status,
							ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}},
							Body:            []byte("<p>Server unavailable</p>"),
						})
					})
				}()
			})
			click(t, tab, `form.create button[type="submit"]`)
			eventually(t, tab, `document.querySelector(".toasts .alert-error") !== null`, "request failure was not reported")
			if !eval[bool](t, tab, `document.querySelector("[data-client-dialog]:modal") !== null && document.querySelector("#client-display-name")?.value === "Preserved client draft" && !document.querySelector('form.create button[type="submit"]').disabled`) {
				t.Fatal("failed client creation did not preserve an editable draft")
			}
		})
	}
}

func TestClientCreateValidationKeepsDraft(t *testing.T) {
	fixture := newFixture(t)
	for _, realtime := range []bool{true, false} {
		t.Run(fmt.Sprintf("realtime_%t", realtime), func(t *testing.T) {
			tab := fixture.newTab(t, 1280, 900, "")
			if !realtime {
				call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: `window.EventSource = undefined`})
			}
			openClients(t, tab)
			click(t, tab, "[data-client-create]")
			waitVisible(t, tab, "[data-client-dialog]:modal")
			fill(t, tab, "#client-display-name", "Validation draft")
			call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/clients/new", RequestStage: fetch.RequestStageRequest}}})
			_ = chromedp.Listen(tab, func(ev any) {
				paused, ok := ev.(*fetch.EventRequestPaused)
				if !ok {
					return
				}
				go func() {
					_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
						return cdp.Call(ctx, target, fetch.FulfillRequest, fetch.FulfillRequestParams{
							RequestID: paused.RequestID, ResponseCode: 422,
							ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}},
							Body:            []byte(`<p role="alert">Validation rejected</p><form><input id="client-display-name" value="Validation draft"></form>`),
						})
					})
				}()
			})
			click(t, tab, `form.create button[type="submit"]`)
			eventually(t, tab, `document.querySelector("#client-create-content [role=alert]")?.textContent === "Validation rejected"`, "validation response was not shown")
			if !eval[bool](t, tab, `document.querySelector("[data-client-dialog]:modal") !== null && document.querySelector("#client-create-content #client-display-name")?.value === "Validation draft"`) {
				t.Fatal("validation response did not preserve the draft")
			}
		})
	}
}

func TestClientCreateDialogFocus(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	click(t, tab, "[data-client-create]")
	eventually(t, tab, `document.querySelector('[data-client-dialog]').matches(':modal') && document.activeElement.matches('[data-client-close]')`, "client dialog did not focus its close button")
	if !eval[bool](t, tab, `document.querySelector('#client-display-name').required && document.querySelector('form.create button[type=submit]').disabled`) {
		t.Fatal("empty display name must prevent client creation")
	}
	fill(t, tab, "#client-display-name", "Focus regression client")
	eventually(t, tab, `!document.querySelector('form.create button[type=submit]').disabled`, "valid display name did not enable client creation")
}

func TestClientTimelineDialog(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	click(t, tab, `a[href$="/clients/new"]`)
	fillByLabel(t, tab, "Display name", fmt.Sprintf("Timeline %d", time.Now().UnixMilli()))
	clickByText(t, tab, "Create client")
	waitVisible(t, tab, "[data-timeline-open]")
	click(t, tab, "[data-timeline-open]")
	eventually(t, tab, `document.querySelector('[data-timeline-dialog]').matches(':modal')`, "timeline dialog did not open")
	click(t, tab, "#timeline-text")
	call(t, tab, input.InsertText, input.InsertTextParams{Text: strings.Repeat("x", 2001)})
	click(t, tab, `[data-timeline-dialog] .modal-action button[type="submit"]`)
	eventually(t, tab, `document.querySelector('[data-timeline-dialog]').matches(':modal') && document.querySelector('#timeline-text').value.length === 2001 && document.querySelector('[data-timeline-composer] [role=alert]') !== null`, "rejected draft did not reopen with error")
	click(t, tab, "[data-timeline-close]")
	eventually(t, tab, `!document.querySelector('[data-timeline-dialog]').open && document.activeElement.matches('[data-timeline-open]')`, "rejected dialog close did not restore focus")
	click(t, tab, "[data-timeline-open]")
	fill(t, tab, "#timeline-text", "Followed up by phone")
	click(t, tab, `[data-timeline-dialog] .modal-action button[type="submit"]`)
	eventually(t, tab, `document.querySelector('.timeline').textContent.includes('Followed up by phone')`, "saved timeline entry missing")
	click(t, tab, "[data-timeline-open]")
	click(t, tab, "[data-timeline-close]")
	eventually(t, tab, `!document.querySelector('[data-timeline-dialog]').open && document.activeElement.matches('[data-timeline-open]')`, "dialog close did not restore focus")
	path := eval[string](t, tab, `location.pathname`)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, path)
	waitVisible(t, tab, "#timeline-text")
	click(t, tab, "#timeline-text")
	call(t, tab, input.InsertText, input.InsertTextParams{Text: strings.Repeat("x", 2001)})
	click(t, tab, `[data-timeline-composer] .modal-action button[type="submit"]`)
	eventually(t, tab, `document.querySelector('[data-timeline-error-summary] [role=alert]') && document.querySelector('[data-timeline-error-summary] a').getAttribute('href') === '#timeline-text' && document.querySelector('#timeline-text').value.length === 2001`, "no-JavaScript error summary or draft missing")
	fill(t, tab, "#timeline-text", "No JavaScript entry")
	click(t, tab, `[data-timeline-composer] .modal-action button[type="submit"]`)
	eventually(t, tab, `document.querySelector('.timeline').textContent.includes('No JavaScript entry')`, "no-JavaScript submission failed")
}

// TestClientDetailLifecycle ports the detail editing, custom value and lifecycle test.
func TestClientDetailLifecycle(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	name := fmt.Sprintf("Lifecycle %d", time.Now().UnixMilli())
	click(t, tab, `a[href$="/clients/new"]`)
	fillByLabel(t, tab, "Display name", name)
	clickByText(t, tab, "Create client")
	eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "create did not open the client detail")
	detailPath := eval[string](t, tab, "location.pathname")

	click(t, tab, `#client-detail details:has(#inline-display_name) > summary`)
	fill(t, tab, "#inline-display_name", name+" updated")
	click(t, tab, `#inline-display_name ~ div button[aria-label="Save value"]`)
	eventually(t, tab, fmt.Sprintf(`[...document.querySelectorAll("h1, h2")].some((h) => h.textContent.trim() === %s)`, jsString(name+" updated")), "updated heading not shown")

	click(t, tab, `#detail-main details.list-menu > summary`)
	clickByText(t, tab, "Manage custom fields")
	click(t, tab, "[data-client-field-create]")
	waitVisible(t, tab, "[data-client-field-dialog]:modal")
	fillByLabel(t, tab, "Field label", "Lifecycle note")
	clickByText(t, tab, "Add field")
	eventually(t, tab, `document.querySelector('#client-field-list')?.textContent.includes("Lifecycle note")`, "custom field was not created")
	navigate(t, tab, detailPath)
	eval[any](t, tab, `(() => { const label = [...document.querySelectorAll("#client-values dt")].find(el => el.textContent.trim() === "Lifecycle note"); label.nextElementSibling.querySelector("details > summary").click(); })()`)
	fillByLabel(t, tab, "Lifecycle note (optional)", "Follow up")
	click(t, tab, `#client-values details[open] button[aria-label="Save value"]`)
	eventually(t, tab, `([...document.querySelectorAll("#client-values dt")].find(el => el.textContent.trim() === "Lifecycle note")?.nextElementSibling.textContent || "").includes("Follow up")`, "saved custom value not shown")
	eval[any](t, tab, `(() => { const label = [...document.querySelectorAll("#client-values dt")].find(el => el.textContent.trim() === "Lifecycle note"); label.nextElementSibling.querySelector("details > summary").click(); })()`)
	click(t, tab, `#client-values details[open] button[aria-label="Clear value"]`)
	eventually(t, tab, fmt.Sprintf(`!%s.closest("form").querySelector('button[aria-label="Clear value"]')`, labelledControl("Lifecycle note (optional)")), "cleared value control still shown")

	click(t, tab, `#detail-main details.list-menu > summary`)
	clickByText(t, tab, "Archive")
	waitVisible(t, tab, "[data-client-archive-dialog]:modal")
	click(t, tab, "[data-client-archive-confirm]")
	eventually(t, tab, `document.body.textContent.includes("This client is archived. It is hidden from the default list.")`, "archived notice not shown")
	click(t, tab, `#detail-main details.list-menu > summary`)
	clickByText(t, tab, "Restore")
	eventually(t, tab, `document.querySelector('#detail-main details.list-menu > summary') !== null && document.body.textContent.includes("Archive")`, "archive control not restored")

	click(t, tab, `#detail-main details.list-menu > summary`)
	clickByText(t, tab, "Delete permanently")
	waitVisible(t, tab, "[data-client-delete-dialog]:modal")
	click(t, tab, "[data-client-delete-confirm]")
	eventually(t, tab, `/\/clients$/.test(location.pathname)`, "delete did not return to the clients list")
	if count := eval[int](t, tab, fmt.Sprintf(`[...document.querySelectorAll("#client-list *")].filter((el) => el.childElementCount === 0 && el.textContent.trim() === %s).length`, jsString(name+" updated"))); count != 0 {
		t.Fatalf("deleted client still listed %d times", count)
	}
}

// TestClientsListAdaptsAcrossViewports ports the layout, theme and live-status checks.
// Screenshot comparisons are not ported here; see the consolidation PR body.
func TestClientsListAdaptsAcrossViewports(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	ensureClient(t, tab)
	for _, width := range []int64{1280, 390} {
		run(t, tab, chromedp.EmulateViewport(width, 900))
		mobile := width <= 608
		layout := eval[struct {
			Table    string `json:"table"`
			Cards    string `json:"cards"`
			Overflow bool   `json:"overflow"`
		}](t, tab, `({
			table: getComputedStyle(document.querySelector(".list-view-table")).display,
			cards: getComputedStyle(document.querySelector(".list-view-cards")).display,
			overflow: document.documentElement.scrollWidth > document.documentElement.clientWidth
		})`)
		wantTable, wantCards := "block", "none"
		if mobile {
			wantTable, wantCards = "none", "grid"
		}
		if layout.Table != wantTable || layout.Cards != wantCards {
			t.Fatalf("width %d: table %s cards %s, want %s and %s", width, layout.Table, layout.Cards, wantTable, wantCards)
		}
		if layout.Overflow {
			t.Fatalf("width %d overflows horizontally", width)
		}
		expectRealtime(t, tab, "Live updates connected")
	}
}

// TestClientsListKeepsServerDraftDuringRefresh checks a rejected draft while another user creates a client.
func TestClientsListKeepsServerDraftDuringRefresh(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	waitVisible(t, tab, "#client-list")
	expectAxeClean(t, tab)

	listPath := eval[string](t, tab, "location.pathname")
	navigate(t, tab, listPath+"/new")
	fillByLabel(t, tab, "Display name", "Server draft survives refresh")
	fillByLabel(t, tab, "Email", "Ada <ada@example.com>")

	statuses := make(chan int64, 4)
	call(t, tab, network.Enable, network.EnableParams{})
	_ = chromedp.Listen(tab, func(ev any) {
		if response, ok := ev.(*network.EventResponseReceived); ok && response.Type == network.ResourceTypeDocument &&
			strings.HasSuffix(response.Response.URL, "/clients/new") {
			select {
			case statuses <- response.Response.Status:
			default:
			}
		}
	})
	eval[any](t, tab, `(() => HTMLFormElement.prototype.submit.call(document.querySelector("#client-new-page form.create")))()`)
	select {
	case status := <-statuses:
		if status != 422 {
			t.Fatalf("invalid POST status %d, want 422", status)
		}
	case <-time.After(actionWait):
		t.Fatal("no response to the invalid POST")
	}
	waitVisible(t, tab, "[role=alert]")
	expectLabelValue(t, tab, "Email", "Ada <ada@example.com>")
	eventually(t, tab, `document.querySelector("#client-new-page form.create")?.getAttribute("data-dirty") === "true"`, "rejected draft was not marked dirty")
	expectLabelValue(t, tab, "Display name", "Server draft survives refresh")

	peer := newPeer(t, tab)
	navigate(t, peer, listPath)
	click(t, peer, `a[href$="/clients/new"]`)
	fillByLabel(t, peer, "Display name", "SSE refresh trigger")
	clickByText(t, peer, "Create client")
	eventually(t, peer, `/\/clients\/[^/?]+$/.test(location.pathname)`, "peer create did not open the client detail")
	expectLabelValue(t, tab, "Display name", "Server draft survives refresh")
}

// TestClientsListFollowsSpanishLocale ports the Spanish workspace locale test.
func TestClientsListFollowsSpanishLocale(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	here := eval[string](t, tab, "location.pathname + location.search")
	navigate(t, tab, "/language?locale=es&return_to="+url.QueryEscape(here))
	expectAttribute(t, tab, "html", "lang", "es")
	eventually(t, tab, `[...document.querySelectorAll("h1")].some((h) => h.textContent.trim() === "Clientes")`, "Spanish heading not shown")
	connected := eval[string](t, tab, `document.querySelector("#client-list")?.getAttribute("data-live-connected") ?? ""`)
	if connected == "" {
		t.Fatal("client list has no data-live-connected state")
	}
	eventually(t, tab, fmt.Sprintf(`document.querySelector("#realtime-status")?.textContent.trim() === %s`, jsString(connected)), "realtime status does not match the list state")
	click(t, tab, `a[href$="/clients/new"]`)
	eventually(t, tab, `Boolean(document.querySelector("#client-display-name"))`, "Spanish create form not shown")
	expectLabelValue(t, tab, "Nombre para mostrar", "")
}

// TestClientDetailAndFieldsResponsiveLayouts ports the accessible responsive layout test.
func TestClientDetailAndFieldsResponsiveLayouts(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	click(t, tab, `a[href$="/clients/new"]`)
	fillByLabel(t, tab, "Display name", fmt.Sprintf("Accessibility client %d", time.Now().UnixMilli()))
	clickByText(t, tab, "Create client")
	eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "create did not open the client detail")
	detailPath := eval[string](t, tab, "location.pathname")
	fieldsPath := regexp.MustCompile(`/clients/[^/]+$`).ReplaceAllString(detailPath, "/client-fields")
	for _, path := range []string{detailPath, fieldsPath} {
		navigate(t, tab, path)
		run(t, tab, chromedp.EmulateViewport(320, 900))
		if eval[bool](t, tab, `document.documentElement.scrollWidth > document.documentElement.clientWidth`) {
			t.Fatalf("%s overflows at 320px", path)
		}
		expectAxeClean(t, tab)
	}
}

// TestClientsListQueryOpenDoesNotBlockRealtime ports the query-open test onto the shipped
// add-filter disclosure. An open filter query must not stop the live refresh.
func TestClientsListQueryOpenDoesNotBlockRealtime(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	here := eval[string](t, tab, "location.pathname")
	click(t, tab, `a[href$="/clients/new"]`)
	fillByLabel(t, tab, "Display name", "Query disclosure fixture")
	clickByText(t, tab, "Create client")
	eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "fixture create did not open the client detail")
	navigate(t, tab, here+"?filter_field=displayName")
	eventually(t, tab, `Boolean(document.querySelector(".list-menu[open]"))`, "add-filter disclosure is not open for a query")
	expectRealtime(t, tab, "connected|connecting")

	peer := newPeer(t, tab)
	navigate(t, peer, here+"?filter_field=displayName")
	// Create a client in another tab while the list filter is open.
	click(t, peer, `a[href$="/clients/new"]`)
	name := fmt.Sprintf("Query disclosure refresh trigger %d", time.Now().UnixMilli())
	fillByLabel(t, peer, "Display name", name)
	clickByText(t, peer, "Create client")
	eventually(t, peer, `/\/clients\/[^/?]+$/.test(location.pathname)`, "peer create did not open the client detail")
	eventually(t, tab, fmt.Sprintf(`document.querySelector("#client-list tbody")?.textContent.includes(%s)`, jsString(name)), "open query disclosure blocked the realtime refresh")
	connected := eval[string](t, tab, `document.querySelector("#client-list")?.getAttribute("data-live-connected") ?? ""`)
	if connected == "" {
		t.Fatal("client list has no data-live-connected state")
	}
	eventually(t, tab, fmt.Sprintf(`document.querySelector("#realtime-status")?.textContent.trim() === %s`, jsString(connected)), "realtime status does not match the list state")
}

// TestClientFieldLifecycleSurvivesRefresh keeps the custom-field lifecycle that shared the
// deleted multi-select test. The multi-select filter itself is not part of the shipped design.
func TestClientFieldLifecycleSurvivesRefresh(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	click(t, tab, `summary[aria-label="Manage"]`)
	clickByText(t, tab, "Manage custom fields")
	click(t, tab, `[data-client-field-create]`)
	fieldLabel := fmt.Sprintf("Browser multi-select %d", time.Now().UnixNano())
	fillByLabel(t, tab, "Field label", fieldLabel)
	eval[any](t, tab, `(() => { const select = document.querySelector("#client-field-type"); select.value = "single_choice"; select.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	clickByText(t, tab, "Add field")
	for _, label := range []string{"First", "Second", "Third"} {
		inputID := eval[string](t, tab, fmt.Sprintf(`(() => {
			const row = [...document.querySelectorAll("#client-field-list tbody tr")].find((row) => row.querySelector("th")?.textContent.includes(%s));
			const details = row?.nextElementSibling.querySelector("details.client-field-options");
			details.querySelector("summary").click();
			return details.querySelector('input[name="label"]').id;
		})()`, jsString(fieldLabel)))
		waitVisible(t, tab, "#"+inputID)
		fill(t, tab, "#"+inputID, label)
		click(t, tab, fmt.Sprintf(`form:has(#%s) button[type="submit"]`, inputID))
		eventually(t, tab, fmt.Sprintf(`[...document.querySelectorAll(".client-field-option-list li")].some((li) => li.textContent.includes(%s))`, jsString(label)), "option "+label+" not added")
	}
	path := eval[string](t, tab, "location.pathname")
	navigate(t, tab, path)
	for _, label := range []string{"First", "Second", "Third"} {
		eventually(t, tab, fmt.Sprintf(`(() => {
			const row = [...document.querySelectorAll("#client-field-list tbody tr")].find((row) => row.querySelector("th")?.textContent.includes(%s));
			return row && [...row.nextElementSibling.querySelectorAll(".client-field-option-list li")].some((li) => li.textContent.includes(%s));
		})()`, jsString(fieldLabel), jsString(label)), "option "+label+" missing after refresh")
	}
	clickByText(t, tab, "Back to clients")
	eventually(t, tab, `/\/clients$/.test(location.pathname)`, "back link did not return to clients")
}

// newPeer opens a second tab in the same browser, so it shares the session. Its root
// context starts the tab before any per-action timeout is derived from it.
func newPeer(t *testing.T, tab context.Context) context.Context {
	t.Helper()
	peer, cancel := chromedp.NewContext(tab)
	t.Cleanup(cancel)
	if err := chromedp.Do(peer); err != nil {
		t.Fatalf("start peer tab: %v", err)
	}
	return peer
}

func TestClientCreateEntryFieldKeepsDraftOnDeselect(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	path := eval[string](t, tab, "location.pathname")
	navigate(t, tab, path+"/new")
	waitVisible(t, tab, "#client-display-name")
	click(t, tab, "#client-display-name")
	fill(t, tab, "#client-display-name", "Draft client")
	click(t, tab, "#client-new-page")
	if got := eval[string](t, tab, `document.querySelector("#client-display-name").value`); got != "Draft client" {
		t.Fatalf("deselect lost draft: %q", got)
	}
}

func TestEntryLabelsAndNativeSelectFallback(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	click(t, tab, `summary[aria-label="Manage"]`)
	clickByText(t, tab, "Manage custom fields")
	click(t, tab, `[data-client-field-create]`)
	click(t, tab, `label[for="client-field-label"]`)
	eventually(t, tab, `document.activeElement.id === "client-field-label"`, "entry label did not focus its input")
	click(t, tab, `label[for="client-field-type"]`)
	press(t, tab, kb.ArrowDown)
	press(t, tab, "\r")
	eventually(t, tab, `document.querySelector("#client-field-type").value === "number"`, "entry label did not allow keyboard selection")

	path := eval[string](t, tab, "location.pathname")
	tab = fixture.newTab(t, 1280, 900, "")
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	signIn(t, tab)
	navigate(t, tab, path)
	click(t, tab, `details:has(#fallback-client-field-type) > summary`)
	if !eval[bool](t, tab, `document.querySelector("#fallback-client-field-type").value === "text"`) {
		t.Fatal("native select did not retain its default value")
	}
	eval[any](t, tab, `document.querySelector('label[for="fallback-client-field-type"]').scrollIntoView({block: "center"})`)
	state := eval[struct {
		Enhanced, Associated, Visible, LabelHit bool
		SelectCount                             int
		Hit                                     string
	}](t, tab, `(() => {
		const label = document.querySelector('label[for="fallback-client-field-type"]');
		const select = document.querySelector("#fallback-client-field-type");
		const r = label.getBoundingClientRect();
		const target = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
		return {enhanced: document.documentElement.classList.contains("js-enhanced"),
			selectCount: document.querySelectorAll("#fallback-client-field-type").length,
			associated: label.control === select, visible: select.getClientRects().length > 0,
			hit: target?.outerHTML?.slice(0, 300) || "", labelHit: target === label || label.contains(target)};
	})()`)
	if state.Enhanced || state.SelectCount != 1 || !state.Associated || !state.Visible || !state.LabelHit {
		t.Fatalf("native label preconditions: %+v", state)
	}
	click(t, tab, `label[for="fallback-client-field-type"]`)
	press(t, tab, kb.ArrowDown)
	press(t, tab, "\r")
	eventually(t, tab, `document.querySelector("#fallback-client-field-type").value === "number"`, "native select label did not allow keyboard selection")
}
