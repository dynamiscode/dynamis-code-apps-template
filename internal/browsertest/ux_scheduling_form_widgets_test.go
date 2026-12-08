//go:build browser

package browsertest

import (
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXFormWidgetsTimeRangeRecovery(t *testing.T) {
	fixture := newFixture(t)
	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			tab := fixture.newTab(t, 1280, 900, "")
			signIn(t, tab)
			workspace := openWorkspaceSettings(t, tab, "/scheduling")
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
				navigate(t, tab, workspace+"/scheduling")
			}
			name := fmt.Sprintf("Widget hours %s %d", tc.name, time.Now().UnixNano())
			fill(t, tab, "#scheduling-create-name", name)
			click(t, tab, `form:has(#scheduling-create-name) button[type="submit"]`)
			eventually(t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('li > strong')).some(e => e.textContent.trim() === %s)`, jsString(name)), "resource was not created")
			action := eval[string](t, tab, fmt.Sprintf(`Array.from(document.querySelectorAll('li > strong')).find(e => e.textContent.trim() === %s)?.parentElement.querySelector('form[action$="/working-hours"]')?.getAttribute('action') || ''`, jsString(name)))
			if action == "" {
				t.Fatal("working hours form missing")
			}
			form := `form[action=` + jsString(action) + `]`
			grantKeyboardActivate(t, tab, `details:has(`+form+`) > summary`, kb.Enter)
			start := form + ` input[name="start"]`
			end := form + ` input[name="end"]`
			id := eval[string](t, tab, `document.querySelector(`+jsString(start)+`).id`)
			run(t, tab, chromedp.SetValue(start, "09:00"))
			click(t, tab, `label[for=`+jsString(id)+`]`)
			if !eval[bool](t, tab, `document.activeElement === document.querySelector(`+jsString(start)+`) && document.activeElement.type === 'time'`) {
				t.Fatal("time label did not focus the native time input")
			}
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			if !eval[bool](t, tab, `document.querySelector(`+jsString(start)+`).value !== '09:00' && document.querySelector(`+jsString(start)+`).value !== ''`) {
				t.Fatal("ArrowUp did not change the focused time")
			}
			endID := eval[string](t, tab, `document.querySelector(`+jsString(end)+`).id`)
			run(t, tab, chromedp.SetValue(end, "17:00"))
			click(t, tab, `label[for=`+jsString(endID)+`]`)
			run(t, tab, chromedp.KeyEvent(kb.ArrowUp))
			if !eval[bool](t, tab, `document.activeElement === document.querySelector(`+jsString(end)+`) && document.activeElement.value !== '17:00' && document.activeElement.value !== ''`) {
				t.Fatal("end time label or keyboard interaction failed")
			}
			run(t, tab, chromedp.SetValue(start, "17:00"), chromedp.SetValue(end, "09:00"))
			grantKeyboardActivate(t, tab, form+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`(() => { const f = document.querySelector(%s); return document.querySelector('[role="alert"]') && f?.closest('details')?.open && f.querySelector('input[name="start"]').value === '17:00' && f.querySelector('input[name="end"]').value === '09:00'; })()`, jsString(form)), "invalid time range did not retain the draft")
			run(t, tab, chromedp.SetValue(start, "09:00"), chromedp.SetValue(end, "17:00"))
			grantKeyboardActivate(t, tab, form+` button[type="submit"]`, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`(() => { const row = document.querySelector(%s)?.closest('li'); return !document.querySelector('[role="alert"]') && row && row.textContent.includes('09:00') && row.textContent.includes('17:00'); })()`, jsString(form)), "corrected time range was not saved")
		})
	}
}
