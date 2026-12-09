//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXDialogNativeFallback(t *testing.T) {
	fixture := newFixture(t)
	for _, mode := range []string{"unsupported", "no-javascript"} {
		for _, consumer := range []string{"client", "catalog"} {
			t.Run(mode+"/"+consumer, func(t *testing.T) {
				tab := fixture.newTab(t, 1280, 900, "")
				openClients(t, tab)
				listPath := eval[string](t, tab, "location.pathname")
				if mode == "unsupported" {
					call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: `HTMLDialogElement.prototype.showModal = undefined`})
				} else {
					call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
				}
				name := fmt.Sprintf("Fallback %s %d", consumer, time.Now().UnixNano())
				if consumer == "client" {
					navigate(t, tab, listPath)
					run(t, tab, chromedp.Click("[data-client-create]"))
					run(t, tab, chromedp.Click("#client-new-page details > summary"), chromedp.SendKeys("#client-notes", "Keep this draft"), chromedp.SendKeys("#client-display-name", name), chromedp.Click(`#client-new-page button[type="submit"]`))
					eventually(t, tab, fmt.Sprintf(`document.body.textContent.includes(%s) && document.body.textContent.includes('Keep this draft')`, jsString(name)), "corrected client draft was not saved")
					return
				}
				catalogPath := strings.TrimSuffix(listPath, "/clients") + "/catalog"
				navigate(t, tab, catalogPath)
				run(t, tab, chromedp.Click("[data-catalog-create]"))
				waitVisible(t, tab, "#catalog-create-name")
				invalid := "0.123456789012345678"
				run(t, tab, chromedp.SendKeys("#catalog-create-name", name), chromedp.SendKeys("#catalog-create-amount", invalid), chromedp.Click(`[data-catalog-dialog] button[type="submit"]:not([formnovalidate])`))
				eventually(t, tab, fmt.Sprintf(`document.querySelector('[role=alert]') && document.querySelector('#catalog-create-name')?.value === %s && document.querySelector('#catalog-create-amount')?.value === %s`, jsString(name), jsString(invalid)), "native catalog validation lost the error or draft")
				run(t, tab, chromedp.Focus("#catalog-create-amount"), chromedp.KeyEvent(kb.End+strings.Repeat(kb.Backspace, len(invalid))+"10"), chromedp.Click(`[data-catalog-dialog] button[type="submit"]:not([formnovalidate])`))
				eventually(t, tab, fmt.Sprintf(`document.body.textContent.includes(%s) && !document.querySelector('[data-catalog-dialog][open]')`, jsString(name)), "corrected catalog draft was not saved")
			})
		}
	}
}

func TestUXClientDialogRejectsDiscardAndReturnsFocus(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openClients(t, tab)
	var confirmations atomic.Int32
	_ = chromedp.Listen(tab, func(event any) {
		if _, ok := event.(*page.EventJavascriptDialogOpening); !ok {
			return
		}
		accept := confirmations.Add(1) > 1
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: accept})
			})
		}()
	})
	run(t, tab, chromedp.Click("[data-client-create]"))
	waitVisible(t, tab, "[data-client-dialog]:modal")
	run(t, tab, chromedp.SendKeys("#client-display-name", "Unsaved client"), chromedp.Click("[data-client-close]"))
	eventually(t, tab, `document.querySelector('[data-client-dialog]:modal') && document.querySelector('#client-display-name').value === 'Unsaved client'`, "rejecting discard lost the client draft")
	if confirmations.Load() != 1 {
		t.Fatal("dirty client close did not request confirmation")
	}
	run(t, tab, chromedp.KeyEvent("\u001b"))
	eventually(t, tab, `!document.querySelector('[data-client-dialog]').open && document.activeElement.matches('[data-client-create]')`, "accepting discard did not close the client dialog and return focus")
	if confirmations.Load() != 2 {
		t.Fatal("Escape did not confirm discarding the client draft")
	}
}

func TestUXCatalogDialogEscapeReturnsFocus(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	signIn(t, tab)
	openWorkspaceSettings(t, tab, "/catalog")
	run(t, tab, chromedp.Focus("[data-catalog-create]"))
	pressDialogEnter(t, tab)
	waitVisible(t, tab, "[data-catalog-dialog]:modal")
	run(t, tab, chromedp.KeyEvent("\u001b"))
	eventually(t, tab, `!document.querySelector('[data-catalog-dialog]').open && document.activeElement.matches('[data-catalog-create]')`, "Escape did not close the catalog dialog and return focus")
}

func TestUXCatalogDialogProtectsDraft(t *testing.T) {
	fixture := newFixture(t)
	for _, route := range []string{"cancel", "backdrop", "escape"} {
		t.Run(route, func(t *testing.T) {
			tab := fixture.newTab(t, 1280, 900, "")
			signIn(t, tab)
			openWorkspaceSettings(t, tab, "/catalog")
			var confirmations atomic.Int32
			_ = chromedp.Listen(tab, func(event any) {
				if _, ok := event.(*page.EventJavascriptDialogOpening); !ok {
					return
				}
				accept := confirmations.Add(1) > 1
				go func() {
					_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
						return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: accept})
					})
				}()
			})
			run(t, tab, chromedp.Click("[data-catalog-create]"))
			waitVisible(t, tab, "[data-catalog-dialog]:modal")
			run(t, tab, chromedp.SendKeys("#catalog-create-name", "Unsaved catalog entry"))
			dismiss := func() {
				switch route {
				case "cancel":
					run(t, tab, chromedp.Click("[data-catalog-cancel]"))
				case "backdrop":
					run(t, tab, chromedp.MouseClickXY(5, 5))
				case "escape":
					run(t, tab, chromedp.KeyEvent("\u001b"))
				}
			}
			dismiss()
			eventually(t, tab, `document.querySelector('[data-catalog-dialog]:modal') && document.querySelector('#catalog-create-name').value === 'Unsaved catalog entry' && document.activeElement.matches('#catalog-create-name')`, "rejecting discard lost the catalog draft or focus")
			if confirmations.Load() != 1 {
				t.Fatal("dirty catalog dismissal did not request one confirmation")
			}
			dismiss()
			eventually(t, tab, `!document.querySelector('[data-catalog-dialog]').open && document.activeElement.matches('[data-catalog-create]')`, "accepting discard did not close the catalog dialog and return focus")
			if confirmations.Load() != 2 {
				t.Fatal("catalog dismissal did not request one confirmation per attempt")
			}
		})
	}
}
