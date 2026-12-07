//go:build browser

package browsertest

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	_ "modernc.org/sqlite"
)

func TestManagementPresetKeyboardAndResponsive(t *testing.T) {
	tab := newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	db, err := sql.Open("sqlite", appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var filesInstalled bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = 14)`).Scan(&filesInstalled); err != nil {
		t.Fatal(err)
	}
	workspacePath := openBaselineWorkspaceSettings(t, tab)
	navigate(t, tab, workspacePath+"/settings/managed-workspaces/presets")
	waitVisible(t, tab, "#preset-name")
	expectFocused(t, tab, "h1")
	press(t, tab, "\t")
	expectFocused(t, tab, `a[href$="/settings/managed-workspaces"]`)
	expectNoOverflow(t, tab, 320)
	expectAxeClean(t, tab)
	fill(t, tab, "#preset-name", "Browser preset")
	dialogs := make(chan string, 1)
	_ = chromedp.Listen(tab, func(ev any) {
		if dialog, ok := ev.(*page.EventJavascriptDialogOpening); ok {
			select {
			case dialogs <- string(dialog.Type):
			default:
			}
			go func() {
				_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
					return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: false})
				})
			}()
		}
	})
	click(t, tab, `a[href$="/settings/managed-workspaces"]`)
	select {
	case dialog := <-dialogs:
		if dialog != "beforeunload" {
			t.Fatalf("unexpected navigation dialog: %s", dialog)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("unsaved preset did not warn before navigation")
	}
	if !eval[bool](t, tab, `location.pathname.endsWith("/presets") && document.querySelector("#preset-name").value === "Browser preset"`) {
		t.Fatal("canceling navigation did not preserve the unsaved preset")
	}
	click(t, tab, "form details:first-of-type summary")
	run(t, tab, chromedp.Focus("#grants_action"), chromedp.KeyEvent("s"))
	run(t, tab, chromedp.Focus(`input[name="limits_exercise"]`), chromedp.KeyEvent(" "))
	if filesInstalled {
		click(t, tab, "form details:nth-of-type(2) summary")
		run(t, tab, chromedp.Focus("#file_bytes_action"), chromedp.KeyEvent("s"))
		fill(t, tab, "#file_bytes_value", "1024")
	}
	click(t, tab, `button[value="save"]`)
	eventually(t, tab, `document.body.textContent.includes("Preset changes saved.")`, "preset was not saved")
	click(t, tab, `a[href*="?preset="]`)
	waitVisible(t, tab, "#preset-name")
	if got := eval[string](t, tab, `document.querySelector("#preset-name").value`); got != "Browser preset" {
		t.Fatalf("saved preset name = %q", got)
	}
	navigate(t, tab, workspacePath+"/settings/managed-workspaces/presets/invite")
	waitVisible(t, tab, "#preset-email")
	fill(t, tab, "#preset-email", fixtureOwnerEmail)
	run(t, tab, chromedp.Focus("#selected_preset"), chromedp.KeyEvent("b"))
	eventually(t, tab, `document.querySelector("#selected_preset").value !== ""`, "preset was not selected")
	run(t, tab, chromedp.Focus(`input[name="confirm_replace"]`), chromedp.KeyEvent(" "))
	click(t, tab, `button[value="load"]`)
	eventually(t, tab, `document.querySelector('input[name="preset_id"]').value !== ""`, "invitation preset did not load")
	waitVisible(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="review"]`)
	waitVisible(t, tab, `button[value="send"]`)
	if filesInstalled && !eval[bool](t, tab, `document.body.textContent.includes("Retained file storage (bytes)") && document.body.textContent.includes("Set 1024")`) {
		t.Fatal("invitation review omitted file-byte limit")
	}
	expectNoOverflow(t, tab, 320)
	expectAxeClean(t, tab)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, "#preset-invitation-link")
	link := eval[string](t, tab, `document.querySelector("#preset-invitation-link").value`)
	navigate(t, tab, link)
	waitVisible(t, tab, "#managed-name")
	fill(t, tab, "#managed-name", "Preset child")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `!location.pathname.startsWith('/managed-invitations')`, "invitation was not accepted")
	childPath := eval[string](t, tab, "location.pathname")
	applySelector := `a[href="` + workspacePath + `/settings/managed-workspaces/presets/apply/` + childPath[len("/workspaces/"):] + `"]`
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	click(t, tab, applySelector)
	waitVisible(t, tab, "#selected_preset")
	run(t, tab, chromedp.Focus("#selected_preset"), chromedp.KeyEvent("b"))
	eventually(t, tab, `document.querySelector("#selected_preset").value !== ""`, "preset was not selected")
	run(t, tab, chromedp.Focus(`input[name="confirm_replace"]`), chromedp.KeyEvent(" "))
	click(t, tab, `button[value="load"]`)
	eventually(t, tab, `document.querySelector('input[name="preset_id"]').value !== ""`, "preset did not load")
	click(t, tab, "form details:first-of-type summary")
	run(t, tab, chromedp.Focus("#grants_action"), chromedp.KeyEvent("s"))
	run(t, tab, chromedp.Focus(`input[name="features_exercise"]`), chromedp.KeyEvent(" "))
	if got := eval[string](t, tab, `document.querySelector("#grants_action").value`); got != "set" {
		t.Fatalf("grant selection = %q", got)
	}
	if !eval[bool](t, tab, `document.querySelector('input[name="features_exercise"]').checked`) {
		t.Fatal("feature grant was not selected")
	}
	if got := eval[string](t, tab, `new FormData(document.querySelector('input[name="features_exercise"]').form).get("features_exercise") || ""`); got != "yes" {
		t.Fatalf("submitted feature grant = %q", got)
	}
	click(t, tab, "form details:nth-of-type(2) summary")
	run(t, tab, chromedp.Focus("#memberships_action"), chromedp.KeyEvent("s"))
	fill(t, tab, "#memberships_value", "0")
	if filesInstalled {
		run(t, tab, chromedp.Focus("#file_bytes_action"), chromedp.KeyEvent("r"))
		if got := eval[string](t, tab, `document.querySelector("#file_bytes_action").value`); got != "reset" {
			t.Fatalf("file limit selection = %q", got)
		}
	}
	click(t, tab, `button[value="review"]`)
	eventually(t, tab, `document.body.textContent.includes("entire update awaits owner approval")`, "grant expansion was not reviewed")
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("sent for owner approval")`, "approval was not requested")
	navigate(t, tab, childPath+"/settings/management")
	waitVisible(t, tab, `button[value="reject"]`)
	if !eval[bool](t, tab, `document.body.textContent.includes("Memberships") && document.body.textContent.includes("Set 0")`) {
		t.Fatal("owner review omitted zero membership limit")
	}
	if filesInstalled && !eval[bool](t, tab, `document.body.textContent.includes("Retained file storage (bytes)") && document.body.textContent.includes("Reset my control")`) {
		t.Fatal("owner review omitted file-byte reset")
	}
	expectNoOverflow(t, tab, 320)
	expectAxeClean(t, tab)
	click(t, tab, `button[value="reject"]`)
	eventually(t, tab, `document.body.textContent.includes("requested grants were rejected")`, "approval was not rejected")
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	click(t, tab, applySelector)
	run(t, tab, chromedp.Focus("#selected_preset"), chromedp.KeyEvent("b"))
	eventually(t, tab, `document.querySelector("#selected_preset").value !== ""`, "preset was not selected")
	run(t, tab, chromedp.Focus(`input[name="confirm_replace"]`), chromedp.KeyEvent(" "))
	click(t, tab, `button[value="load"]`)
	eventually(t, tab, `document.querySelector('input[name="preset_id"]').value !== ""`, "preset did not load")
	click(t, tab, "form details:first-of-type summary")
	run(t, tab, chromedp.Focus("#grants_action"), chromedp.KeyEvent("s"))
	run(t, tab, chromedp.Focus(`input[name="features_exercise"]`), chromedp.KeyEvent(" "))
	if filesInstalled {
		click(t, tab, "form details:nth-of-type(2) summary")
		run(t, tab, chromedp.Focus("#file_bytes_action"), chromedp.KeyEvent("r"))
	}
	click(t, tab, `button[value="review"]`)
	waitVisible(t, tab, `button[value="apply"]`)
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("sent for owner approval")`, "second approval was not requested")
	if _, err := db.Exec(`UPDATE management_preset_proposals SET expires_at = '2000-01-01T00:00:00Z' WHERE proposal_id = (SELECT MAX(proposal_id) FROM management_preset_proposals)`); err != nil {
		t.Fatal(err)
	}
	navigate(t, tab, childPath+"/settings/management")
	eventually(t, tab, `document.body.textContent.includes("This request expired") || document.body.textContent.includes("Management request expired")`, "expired proposal was not explained")
	if eval[bool](t, tab, `!!document.querySelector('button[value="approve"]')`) {
		t.Fatal("expired proposal remained approvable")
	}
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	click(t, tab, applySelector)
	run(t, tab, chromedp.Focus("#selected_preset"), chromedp.KeyEvent("b"))
	eventually(t, tab, `document.querySelector("#selected_preset").value !== ""`, "preset was not selected")
	run(t, tab, chromedp.Focus(`input[name="confirm_replace"]`), chromedp.KeyEvent(" "))
	click(t, tab, `button[value="load"]`)
	eventually(t, tab, `document.querySelector('input[name="preset_id"]').value !== ""`, "preset did not load")
	click(t, tab, "form details:first-of-type summary")
	run(t, tab, chromedp.Focus(`input[name="features_exercise"]`), chromedp.KeyEvent(" "))
	click(t, tab, "form details:nth-of-type(2) summary")
	run(t, tab, chromedp.Focus("#memberships_action"), chromedp.KeyEvent("s"))
	fill(t, tab, "#memberships_value", "0")
	click(t, tab, `button[value="review"]`)
	waitVisible(t, tab, `button[value="apply"]`)
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("sent for owner approval")`, "approval was not requested")
	navigate(t, tab, childPath+"/settings/management")
	waitVisible(t, tab, `button[value="approve"]`)
	click(t, tab, `button[value="approve"]`)
	eventually(t, tab, `document.body.textContent.includes("requested grants were approved")`, "request was not approved")
	navigate(t, tab, childPath+"/settings/management/limits")
	eventually(t, tab, `/Active memberships:\s*0/.test(document.body.textContent)`, "approved zero membership limit was not applied")
}
