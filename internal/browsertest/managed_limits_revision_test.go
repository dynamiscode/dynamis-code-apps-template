//go:build browser

package browsertest

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/chromedp/cdproto/emulation"
)

func TestManagedLimitsRejectLegacyABAInBrowser(t *testing.T) {
	fixture := newFixture(t)
	for _, javascript := range []bool{true, false} {
		t.Run(fmt.Sprintf("javascript-%t", javascript), func(t *testing.T) {
			tab := fixture.newTab(t, 1024, 800, "")
			if !javascript {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
			workspacePath := openWorkspaceSettings(t, tab, "/settings/general")
			navigate(t, tab, workspacePath+"/settings/managed-workspaces")
			fill(t, tab, "#managed-email", fixtureOwnerEmail)
			click(t, tab, `input[name="limits_exercise"]`)
			click(t, tab, `button[value="review"]`)
			click(t, tab, `button[value="send"]`)
			waitVisible(t, tab, "#managed-invitation-link")
			link := eval[string](t, tab, `document.querySelector('#managed-invitation-link').value`)
			navigate(t, tab, link)
			name := fmt.Sprintf("Limits ABA %d", time.Now().UnixNano())
			fill(t, tab, "#managed-name", name)
			click(t, tab, `button[value="accept"]`)
			eventually(t, tab, `!location.pathname.startsWith('/managed-invitations')`, "acceptance did not navigate")

			db, err := sql.Open("sqlite", fixture.appDBFile)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var target identity.WorkspaceID
			if err := db.QueryRow(`SELECT id FROM workspaces WHERE name = ?`, name).Scan(&target); err != nil {
				t.Fatal(err)
			}
			navigate(t, tab, workspacePath+"/settings/managed-workspaces/"+target.String()+"/limits")
			waitVisible(t, tab, "#memberships")
			fill(t, tab, "#memberships", "8")
			click(t, tab, `button[value="review"]`)
			waitVisible(t, tab, `button[value="save"]`)
			if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7) ON CONFLICT (workspace_id) DO UPDATE SET membership_limit = 7`, target); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = NULL WHERE workspace_id = ?`, target); err != nil {
				t.Fatal(err)
			}
			click(t, tab, `button[value="save"]`)
			eventually(t, tab, `document.body.textContent.includes('Review this update again') && document.querySelector('#memberships').value === '8'`, "ABA save did not preserve the draft with a stale warning")
			var membership sql.NullInt64
			if err := db.QueryRow(`SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&membership); err != nil || membership.Valid {
				t.Fatalf("stale save changed the limit: %v, %v", membership, err)
			}
		})
	}
}
