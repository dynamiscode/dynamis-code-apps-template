//go:build browser

package browsertest

import (
	"context"
	"sync"
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

func TestUXPendingClientCreateShowsPendingUntilFailure(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	click(t, tab, "[data-client-create]")
	waitVisible(t, tab, "[data-client-dialog]:modal")
	fill(t, tab, "#client-display-name", "Pending synthetic client")
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/clients/new", RequestStage: fetch.RequestStageRequest}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			<-release
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FulfillRequest, fetch.FulfillRequestParams{
					RequestID: paused.RequestID, ResponseCode: 503,
					ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}},
					Body:            []byte("<p>Unavailable</p>"),
				})
			})
		}()
	})
	click(t, tab, `form.create button[type="submit"]`)
	eventually(t, tab, `(() => { const status = document.querySelector('#client-create-pending'); return status && getComputedStyle(status).visibility === 'visible' && status.textContent.trim() !== ''; })()`, "pending client creation was not announced")
	if !eval[bool](t, tab, `document.querySelector('#client-display-name').value === 'Pending synthetic client' && document.querySelector('[data-client-dialog]:modal') !== null`) {
		t.Fatal("pending creation lost its draft or dialog")
	}
	unblock()
	eventually(t, tab, `document.querySelector(".toasts .alert-error") !== null && document.querySelector('#client-display-name')?.value === 'Pending synthetic client'`, "failed creation did not preserve its draft")
}
