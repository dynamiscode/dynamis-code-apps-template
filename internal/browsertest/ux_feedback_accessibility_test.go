//go:build browser

package browsertest

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

func holdFeedbackResponse(t *testing.T, tab context.Context, pattern string) (<-chan struct{}, chan<- struct{}) {
	t.Helper()
	held := make(chan struct{}, 1)
	release := make(chan struct{})
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: pattern, RequestStage: fetch.RequestStageResponse}}})
	_ = chromedp.Listen(tab, func(event any) {
		paused, ok := event.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			held <- struct{}{}
			select {
			case <-release:
			case <-tab.Done():
				return
			}
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
		}()
	})
	t.Cleanup(func() { close(release) })
	return held, release
}

func TestFeedbackAuditLoadingStatusDuringDelayedResponse(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	held, release := holdFeedbackResponse(t, tab, "*/settings/audit?part=table")
	navigate(t, tab, workspace+"/settings/audit")
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("audit response was not held")
	}
	eventually(t, tab, `(() => { const table = document.querySelector('#audit-table'); const status = table?.querySelector('[role="status"]'); return table?.getAttribute('aria-busy') === 'true' && status?.getClientRects().length > 0 && status.textContent.trim().length > 0; })()`, "audit loading status was not visible and busy")
	expectNoOverflow(t, tab, 320)
	release <- struct{}{}
	eventually(t, tab, `document.querySelector('#audit-table:not([data-lazy-src])') !== null && !document.querySelector('#audit-table [role="status"]')`, "audit results did not replace the loading status")
}

func TestFeedbackUploadProgressAccessibleValue(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	fixture.openIsolatedFiles(t, tab)
	pattern := eval[string](t, tab, `location.origin + document.querySelector('form[data-file-upload]').dataset.operationBase + '/*/operation'`)
	held, release := holdFeedbackResponse(t, tab, pattern)
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "feedback-progress.txt", []byte(strings.Repeat("x", 1024*1024)))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("upload response was not held")
	}
	eventually(t, tab, `(() => { const p = document.querySelector('[data-upload-progress]'); return p && !p.hidden && p.value > 0; })()`, "native upload progress was not shown")
	value := eval[float64](t, tab, `document.querySelector('[data-upload-progress]').value`)
	tree := call(t, tab, accessibility.GetFullAXTree, accessibility.GetFullAXTreeParams{})
	matched := false
	for _, node := range tree.Nodes {
		if node.Role == nil || string(node.Role.Value) != `"progressbar"` || node.Name == nil || string(node.Name.Value) == `""` || node.Value == nil {
			continue
		}
		got, err := strconv.ParseFloat(string(node.Value.Value), 64)
		if err == nil && got == value {
			matched = true
		}
	}
	if !matched {
		t.Fatalf("accessibility tree did not expose upload progress value %v", value)
	}
	if !eval[bool](t, tab, `(() => { const p = document.querySelector('[data-upload-progress]'), s = document.querySelector('[data-upload-status]'); return p.max === 100 && s?.getAttribute('role') === 'status' && !s.hidden; })()`) {
		t.Fatal("upload progress maximum or status is missing")
	}
	release <- struct{}{}
	waitVisible(t, tab, "[data-upload-ack]")
}
