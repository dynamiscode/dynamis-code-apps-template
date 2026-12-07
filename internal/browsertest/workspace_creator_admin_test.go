//go:build browser

package browsertest

import (
	"database/sql"
	"fmt"
	"regexp"
	"testing"
)

func TestWorkspaceCreatorAllowanceJourney(t *testing.T) {
	fixture := newFixture(t)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var ownerID int64
	var allowance sql.NullInt64
	if err := db.QueryRow(`SELECT u.id, a.workspace_limit FROM users u LEFT JOIN workspace_creation_allowances a ON a.user_id = u.id WHERE u.email = ?`, fixtureOwnerEmail).Scan(&ownerID, &allowance); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		var err error
		if allowance.Valid {
			_, err = db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, ?) ON CONFLICT (user_id) DO UPDATE SET workspace_limit = excluded.workspace_limit`, ownerID, allowance.Int64)
		} else {
			_, err = db.Exec(`DELETE FROM workspace_creation_allowances WHERE user_id = ?`, ownerID)
		}
		if err != nil {
			t.Errorf("restore workspace creation allowance: %v", err)
		}
	})
	tab := fixture.newTab(t, 390, 844, "")
	signInOn(t, tab, fixture.baseURL)
	navigateTo(t, tab, fixture.baseURL+"/?workspaces=1")
	click(t, tab, `a[href="/instance/workspace-allowances"]`)
	expectText(t, tab, "h1", regexp.MustCompile("Workspace creation allowances"))
	ownerInput := "#" + eval[string](t, tab, fmt.Sprintf(`[...document.querySelectorAll('section')].find(s => s.querySelector('h2')?.textContent.trim() === %s).querySelector('input[name="limit"]').id`, jsString(fixtureOwnerEmail)))
	waitVisible(t, tab, ownerInput)
	for i := 0; i < 30 && !eval[bool](t, tab, fmt.Sprintf(`document.activeElement === document.querySelector(%s)`, jsString(ownerInput))); i++ {
		press(t, tab, "\t")
	}
	expectFocused(t, tab, ownerInput)
	press(t, tab, "0")
	press(t, tab, "\t")
	expectFocused(t, tab, ownerInput+` + button`)
	press(t, tab, "\r")
	eventually(t, tab, `document.body.textContent.includes("Review this allowance")`, "warning was not shown before saving")
	click(t, tab, `a[href="/instance/workspace-allowances"]`)
	if got := eval[string](t, tab, fmt.Sprintf(`document.querySelector(%s).value`, jsString(ownerInput))); got != "" {
		t.Fatalf("cancel changed allowance to %q", got)
	}
	fill(t, tab, ownerInput, "0")
	click(t, tab, ownerInput+` + button`)
	eventually(t, tab, `document.body.textContent.includes("Review this allowance")`, "warning was not shown on retry")
	click(t, tab, `button[name="action"][value="confirm_allowance"]`)
	eventually(t, tab, `document.body.textContent.includes("Allowance saved")`, "confirmed allowance was not saved")
	navigateTo(t, tab, fixture.baseURL+"/?workspaces=1")
	click(t, tab, "details.collapse summary")
	fill(t, tab, `input[name="name"]`, "Blocked workspace")
	click(t, tab, `form[action="/workspaces"] button[type="submit"]`)
	eventually(t, tab, `document.body.textContent.includes("allowance")`, "allowance error not visible")
	navigateTo(t, tab, fixture.baseURL+"/language?locale=es&return_to="+urlQuery("/instance/workspace-allowances"))
	expectAttribute(t, tab, "html", "lang", "es")
	expectText(t, tab, "h1", regexp.MustCompile("Límites de creación"))
	expectText(t, tab, `label[for^="limit-"]`, regexp.MustCompile("vacío significa ilimitado"))
}
