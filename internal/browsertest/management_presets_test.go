//go:build browser

package browsertest

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	_ "modernc.org/sqlite"
)

func TestManagementPresetKeyboardAndResponsive(t *testing.T) {
	fixture := newFixture(t)
	fixture.managementPresetJourney(t, "", "")
}

func (fixture *browserFixture) managementPresetJourney(t *testing.T, smtpPort, mailboxURL string) {
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var filesInstalled bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '14a7899d-32f3-4281-b572-b8b1f4040613')`).Scan(&filesInstalled); err != nil {
		t.Fatal(err)
	}
	workspacePath := openBaselineWorkspaceSettings(t, tab)
	if smtpPort != "" {
		navigate(t, tab, workspacePath+"/settings/email")
		fill(t, tab, "#email-sender-address", "sender@example.com")
		fill(t, tab, "#email-host", os.Getenv("DCS_SMTP_HOST"))
		fill(t, tab, "#email-port", smtpPort)
		click(t, tab, `form[action$="/settings/email"] button[type="submit"]`)
		eventually(t, tab, `document.body.textContent.includes("Email settings saved.")`, "SMTP settings were not saved")
	}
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
	if smtpPort != "" {
		run(t, tab, chromedp.Focus(`input[name="connections_exercise"]`), chromedp.KeyEvent(" "))
	}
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
	fill(t, tab, "#preset-email", fixtureMemberEmail)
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
	owner := fixture.newTab(t, 320, 800, "")
	navigate(t, owner, strings.TrimPrefix(link, fixture.baseURL))
	click(t, owner, `a[href^="/login?return_to="]`)
	fill(t, owner, "#email", fixtureMemberEmail)
	fill(t, owner, "#password", fixtureMemberPass)
	click(t, owner, `button[type="submit"]`)
	waitVisible(t, owner, "#managed-name")
	fill(t, owner, "#managed-name", "Preset child")
	click(t, owner, `button[value="accept"]`)
	eventually(t, owner, `!location.pathname.startsWith('/managed-invitations')`, "invitation was not accepted")
	childPath := eval[string](t, owner, "location.pathname")
	if filesInstalled {
		navigate(t, owner, childPath+"/files")
		waitVisible(t, owner, "#file-upload")
		eventually(t, owner, `!document.querySelector("#file-upload").disabled`, "file recovery did not finish")
		dir := t.TempDir()
		oversized := filepath.Join(dir, "over-limit.txt")
		withinLimit := filepath.Join(dir, "within-limit.txt")
		if err := os.WriteFile(oversized, []byte(strings.Repeat("x", 1025)), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(withinLimit, []byte(strings.Repeat("x", 512)), 0600); err != nil {
			t.Fatal(err)
		}
		run(t, owner, chromedp.SetUploadFiles("#file-upload", []string{oversized}))
		click(t, owner, `.file-upload-form button[type="submit"]`)
		eventually(t, owner, `document.querySelector("[data-upload-status]").textContent.includes("file storage limit")`, "file quota rejection was not explained")
		expectNoOverflow(t, owner, 320)
		if screenshot := os.Getenv("DCS_JOURNEY_SCREENSHOT"); screenshot != "" {
			image, err := chromedp.Run(owner, chromedp.CaptureScreenshot())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(screenshot, image, 0600); err != nil {
				t.Fatal(err)
			}
		}
		run(t, owner, chromedp.SetUploadFiles("#file-upload", []string{withinLimit}))
		click(t, owner, `.file-upload-form button[type="submit"]`)
		waitVisible(t, owner, "[data-upload-ack]")
		click(t, owner, "[data-upload-ack]")
		eventuallyWithin(t, owner, `Array.from(document.querySelectorAll("a")).some(a => a.getClientRects().length > 0 && a.textContent.trim().endsWith("within-limit.txt"))`, "upload did not recover after quota rejection", 15*time.Second)
	}
	if smtpPort != "" {
		connectionPath := workspacePath + "/settings/managed-workspaces/" + childPath[len("/workspaces/"):] + "/connections"
		navigate(t, tab, connectionPath)
		click(t, tab, `button[value="review_apply"]`)
		waitVisible(t, tab, `button[value="apply"]`)
		click(t, tab, `button[value="apply"]`)
		waitVisible(t, tab, `button[value="review_remove"]`)
		navigate(t, owner, childPath+"/settings/email")
		eventually(t, owner, `document.body.textContent.includes("sender@example.com") && document.body.textContent.includes("Locked")`, "managed SMTP connection was not visible to the owner")
	}
	navigate(t, owner, childPath+"/settings/managed-workspaces")
	fill(t, owner, "#managed-email", fixtureOwnerEmail)
	click(t, owner, `button[value="review"]`)
	click(t, owner, `button[value="send"]`)
	waitVisible(t, owner, "#managed-invitation-link")
	nestedLink := eval[string](t, owner, `document.querySelector("#managed-invitation-link").value`)
	if smtpPort != "" {
		resp, err := http.Get(mailboxURL + "/api/v1/messages")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var inbox struct {
			Messages []struct {
				ID      string
				From    struct{ Address string }
				Bcc     []struct{ Address string }
				Subject string
			}
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("SMTP inbox status = %d", resp.StatusCode)
		}
		if err := json.NewDecoder(resp.Body).Decode(&inbox); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, message := range inbox.Messages {
			for _, recipient := range message.Bcc {
				if message.From.Address != "sender@example.com" || recipient.Address != fixtureOwnerEmail || message.Subject != "Invitation to create a managed workspace" {
					continue
				}
				detail, err := http.Get(mailboxURL + "/api/v1/message/" + message.ID)
				if err != nil {
					t.Fatal(err)
				}
				var body struct{ Text string }
				err = json.NewDecoder(detail.Body).Decode(&body)
				detail.Body.Close()
				if err != nil {
					t.Fatal(err)
				}
				if detail.StatusCode == http.StatusOK && strings.Contains(body.Text, nestedLink) {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("local SMTP service did not receive the managed invitation")
		}
	}
	navigate(t, tab, strings.TrimPrefix(nestedLink, fixture.baseURL))
	waitVisible(t, tab, "#managed-name")
	fill(t, tab, "#managed-name", "Preset grandchild")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes("Preset grandchild")`, "nested workspace was not created")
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
	navigate(t, owner, childPath+"/settings/management")
	waitVisible(t, owner, `button[value="reject"]`)
	if !eval[bool](t, owner, `document.body.textContent.includes("Memberships") && document.body.textContent.includes("Set 0")`) {
		t.Fatal("owner review omitted zero membership limit")
	}
	if filesInstalled && !eval[bool](t, owner, `document.body.textContent.includes("Retained file storage (bytes)") && document.body.textContent.includes("Reset my control")`) {
		t.Fatal("owner review omitted file-byte reset")
	}
	expectNoOverflow(t, owner, 320)
	expectAxeClean(t, owner)
	click(t, owner, `button[value="reject"]`)
	eventually(t, owner, `document.body.textContent.includes("requested grants were rejected")`, "approval was not rejected")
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
	if smtpPort == "" {
		if _, err := db.Exec(`UPDATE management_preset_proposals SET expires_at = '2000-01-01T00:00:00Z' WHERE proposal_id = (SELECT id FROM managed_workspace_grant_proposals WHERE workspace_id = ? AND resolved_at IS NULL)`, identity.ParseWorkspaceIDOrZero(strings.TrimPrefix(childPath, "/workspaces/"))); err != nil {
			t.Fatal(err)
		}
		navigate(t, owner, childPath+"/settings/management")
		eventually(t, owner, `document.body.textContent.includes("This request expired") || document.body.textContent.includes("Management request expired")`, "expired proposal was not explained")
		if eval[bool](t, owner, `!!document.querySelector('button[value="approve"]')`) {
			t.Fatal("expired proposal remained approvable")
		}
	} else {
		navigate(t, owner, childPath+"/settings/management")
		click(t, owner, `button[value="reject"]`)
		eventually(t, owner, `document.body.textContent.includes("requested grants were rejected")`, "second approval was not rejected")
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
	navigate(t, owner, childPath+"/settings/management")
	waitVisible(t, owner, `button[value="approve"]`)
	click(t, owner, `button[value="approve"]`)
	eventually(t, owner, `document.body.textContent.includes("requested grants were approved")`, "request was not approved")
	navigate(t, owner, childPath+"/settings/management/limits")
	eventually(t, owner, `/Active memberships:\s*0/.test(document.body.textContent)`, "approved zero membership limit was not applied")
	navigate(t, owner, childPath+"/settings/deletion")
	eventually(t, owner, `document.querySelector("#deletion-preview")?.parentElement.textContent.includes("Preset grandchild")`, "deletion preview omitted the nested workspace")
	click(t, owner, `input[name="confirm"]`)
	click(t, owner, `button[value="delete"]`)
	waitVisible(t, owner, `section[aria-label="Preset child"] form button`)
	navigate(t, tab, workspacePath+"/settings/managed-workspaces")
	eventually(t, tab, `document.body.textContent.includes("Preset grandchild")`, "nested workspace was not promoted")
	click(t, owner, `section[aria-label="Preset child"] form button`)
	eventually(t, owner, `location.pathname === "/" && document.body.textContent.includes("Preset child")`, "preset child was not restored")
}
