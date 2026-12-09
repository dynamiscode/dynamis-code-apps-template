//go:build browser

package browsertest

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

func TestUXWebhookCreateShowsPendingUntilResponse(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	workspace := openWorkspaceSettings(t, tab, "/settings/tokens")
	fill(t, tab, "#token-name", "Pending webhook authority")
	click(t, tab, `input[name="scope"][value="clients:read"]`)
	click(t, tab, `form[action$="/settings/tokens"] button[name="action"][value="create"]`)
	waitVisible(t, tab, ".success code")
	navigate(t, tab, workspace+"/settings/webhooks")
	tokenID := eval[string](t, tab, `[...document.querySelectorAll('#webhook-token option')].find(option => option.textContent.includes('Pending webhook authority'))?.value ?? ''`)
	if tokenID == "" {
		t.Fatal("webhook authority token missing")
	}
	fill(t, tab, "#webhook-name", "Pending webhook fixture")
	fill(t, tab, "#webhook-url", "http://127.0.0.1:1/hook")
	selectByLabelID(t, tab, "webhook-token", tokenID)
	click(t, tab, `input[name="events"][value="client.created"]`)

	release := make(chan struct{})
	paused := make(chan struct{}, 1)
	pending := make(chan struct{}, 1)
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/settings/webhooks", RequestStage: fetch.RequestStageRequest}}})
	call(t, tab, runtime.Enable, cdp.Empty{})
	_ = chromedp.Listen(tab, func(event any) {
		if message, ok := event.(*runtime.EventConsoleAPICalled); ok && len(message.Args) == 1 && string(message.Args[0].Value) == `"webhook-pending-observed"` {
			select {
			case pending <- struct{}{}:
			default:
			}
		}
		request, ok := event.(*fetch.EventRequestPaused)
		if !ok || request.Request.Method != http.MethodPost {
			return
		}
		select {
		case paused <- struct{}{}:
		default:
		}
		go func() {
			<-release
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: request.RequestID})
			})
		}()
	})
	eval[any](t, tab, `(() => {
		const form = document.querySelector('form:has(#webhook-name)');
		const button = form.querySelector('button[name="action"][value="create"]');
		const observer = new MutationObserver(() => {
			if (form.getAttribute('aria-busy') === 'true' && button.disabled && button.textContent.trim() !== '' && button.textContent.trim() !== 'Create webhook') {
				observer.disconnect();
				console.log('webhook-pending-observed');
			}
		});
		observer.observe(form, {attributes: true, childList: true, characterData: true, subtree: true});
	})()`)
	run(t, tab, chromedp.Click(`form:has(#webhook-name) button[name="action"][value="create"]`))
	select {
	case <-paused:
	case <-time.After(actionWait):
		t.Fatal("webhook submission was not paused")
	}
	select {
	case <-pending:
	case <-time.After(actionWait):
		t.Fatal("pending webhook creation did not show feedback")
	}
	unblock()
	waitVisible(t, tab, ".webhook-secret")
	call(t, tab, fetch.Disable, cdp.Empty{})
	navigate(t, tab, workspace+"/settings/webhooks")
	deleteWebhook(t, tab, "Pending webhook fixture")
}
