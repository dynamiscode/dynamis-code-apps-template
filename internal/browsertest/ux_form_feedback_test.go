//go:build browser

package browsertest

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

func TestUXPasswordResetKeyboardValidationAndStatus(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 390, 844, "")
	navigate(t, tab, "/password-reset")
	waitVisible(t, tab, "#reset-email")
	press(t, tab, "\t")
	press(t, tab, "\t")
	expectFocused(t, tab, "#reset-email")
	fill(t, tab, "#reset-email", "not-an-email")
	press(t, tab, "\t")
	expectFocused(t, tab, `form[action="/password-reset"] button[type="submit"]`)
	press(t, tab, "\r")
	eventually(t, tab, `(() => {
		const input = document.querySelector('#reset-email');
		const error = document.querySelector('#reset-email-error');
		const summary = document.querySelector('.error-summary[role="alert"]');
		return input.labels.length > 0 && input.labels[0].textContent.trim() &&
			input.getAttribute('aria-invalid') === 'true' &&
			(input.getAttribute('aria-describedby') || '').split(/\s+/).includes(error?.id) &&
			error?.getClientRects().length > 0 && error.textContent.trim() &&
			summary?.getClientRects().length > 0 && document.activeElement === summary;
	})()`, "invalid email did not show an associated error and focused alert")
	run(t, tab, chromedp.Focus("#reset-email"))
	fill(t, tab, "#reset-email", "nobody@example.invalid")
	eventually(t, tab, `!document.querySelector('#reset-email').hasAttribute('aria-invalid') && !document.querySelector('#reset-email-error')`, "correcting email did not clear its error")
	press(t, tab, "\r")
	eventually(t, tab, `(() => { const status = document.querySelector('.success[role="status"]'); return status?.getClientRects().length > 0 && status.textContent.trim().length > 0; })()`, "password reset did not announce its result")
}

func TestUXClientCreateEmailFeedbackWhileTyping(t *testing.T) {
	fixture := newFixture(t)

	for _, mode := range []string{"modal", "page"} {
		t.Run(mode, func(t *testing.T) {
			tab := fixture.newTab(t, 1280, 900, "")
			openClients(t, tab)
			if mode == "modal" {
				click(t, tab, "[data-client-create]")
				waitVisible(t, tab, "[data-client-dialog]:modal")
			} else {
				navigate(t, tab, eval[string](t, tab, "location.pathname")+"/new")
			}
			fill(t, tab, "#client-display-name", "Email feedback")
			click(t, tab, "[data-client-advanced] summary")
			fill(t, tab, "#client-email", "invalid")
			eventually(t, tab, `(() => {
				const email = document.querySelector('#client-email');
				const error = document.querySelector('#client-email-error');
				return document.activeElement === email && email.form.querySelector('[type=submit]').disabled &&
					email.getAttribute('aria-invalid') === 'true' &&
					(email.getAttribute('aria-describedby') || '').split(/\s+/).includes(error?.id) &&
					error?.getClientRects().length > 0 && error.textContent.trim().length > 0;
			})()`, "invalid email did not immediately explain why create is disabled")
			fill(t, tab, "#client-email", "person@example.com")
			eventually(t, tab, `(() => {
				const email = document.querySelector('#client-email');
				return !email.form.querySelector('[type=submit]').disabled &&
					!email.hasAttribute('aria-invalid') && !document.querySelector('#client-email-error') &&
					!(email.getAttribute('aria-describedby') || '').split(/\s+/).includes('client-email-error');
			})()`, "valid email did not clear feedback and enable create")
			eval[any](t, tab, `(() => {
				const email = document.querySelector('#client-email');
				email.value = '';
				email.dispatchEvent(new Event('input', { bubbles: true }));
			})()`)
			eventually(t, tab, `!document.querySelector('#client-email').form.querySelector('[type=submit]').disabled && !document.querySelector('#client-email').hasAttribute('aria-invalid')`, "empty optional email did not allow create")
		})
	}
}

func TestUXClientCreatePreventsDuplicateWhilePending(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	click(t, tab, "[data-client-create]")
	waitVisible(t, tab, "[data-client-dialog]:modal")
	fill(t, tab, "#client-display-name", "Pending feedback draft")

	release := make(chan struct{})
	paused := make(chan struct{}, 2)
	var once sync.Once
	var requests atomic.Int32
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/clients/new", RequestStage: fetch.RequestStageRequest}}})
	_ = chromedp.Listen(tab, func(event any) {
		request, ok := event.(*fetch.EventRequestPaused)
		if !ok || request.Request.Method != http.MethodPost {
			return
		}
		requests.Add(1)
		select {
		case paused <- struct{}{}:
		default:
		}
		go func() {
			<-release
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FulfillRequest, fetch.FulfillRequestParams{
					RequestID: request.RequestID, ResponseCode: 503,
					ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}},
					Body:            []byte("<p>Unavailable</p>"),
				})
			})
		}()
	})
	run(t, tab, chromedp.Focus("#client-display-name"))
	press(t, tab, "\r")
	select {
	case <-paused:
	case <-time.After(actionWait):
		t.Fatal("client creation request did not start")
	}
	eventually(t, tab, `(() => { const form = document.querySelector('form.create'); const status = document.querySelector('#client-create-pending'); return form?.getAttribute('aria-busy') === 'true' && form.querySelector('button[type=submit]').disabled && status?.getAttribute('role') === 'status' && status.getAttribute('aria-live') === 'polite' && getComputedStyle(status).visibility === 'visible' && status.textContent.trim().length > 0; })()`, "pending creation did not disable submit and announce status")
	run(t, tab, chromedp.Focus("#client-display-name"))
	press(t, tab, "\r")
	select {
	case <-paused:
		t.Fatal("second keyboard submission sent a duplicate request")
	case <-time.After(300 * time.Millisecond):
	}
	unblock()
	eventually(t, tab, `document.querySelector('.toasts[role=status][aria-live=polite] .alert-error') && document.querySelector('#client-display-name')?.value === 'Pending feedback draft' && !document.querySelector('form.create button[type=submit]').disabled`, "failure did not announce an error and restore the draft for retry")
	run(t, tab, chromedp.Focus("#client-display-name"))
	press(t, tab, "\r")
	select {
	case <-paused:
	case <-time.After(actionWait):
		t.Fatal("retry did not send a request")
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("creation requests = %d, want one initial request and one retry", got)
	}
}
