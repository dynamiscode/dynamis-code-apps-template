//go:build browser

package browsertest

import (
	"database/sql"
	"regexp"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/chromedp/chromedp/kb"
	_ "modernc.org/sqlite"
)

func TestCreatorEvidenceKeyboardJourney(t *testing.T) {
	fixture := newFixture(t, fixtureMembers)
	db, err := sql.Open("sqlite", fixture.membersDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var workspaceID identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES ('Private legacy', 'en', '2026-01-01') RETURNING id`).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	tab := fixture.newTab(t, 390, 844, "")
	signInOn(t, tab, fixture.membersURL)
	navigateTo(t, tab, fixture.membersURL+"/instance/workspace-allowances")
	waitVisible(t, tab, "#evidence-workspace")
	fill(t, tab, "#evidence-workspace", "invalid")
	fill(t, tab, "#evidence-reference", "Archive 42")
	for i := 0; i < 40 && !eval[bool](t, tab, `document.activeElement.matches('#evidence-creator')`); i++ {
		press(t, tab, "\t")
	}
	expectFocused(t, tab, "#evidence-creator")
	click(t, tab, "#evidence-creator")
	press(t, tab, kb.ArrowDown)
	press(t, tab, kb.Enter)
	if eval[string](t, tab, `document.querySelector('#evidence-creator').value`) == "" {
		t.Fatal("keyboard did not choose a creator")
	}
	for i := 0; i < 40 && !eval[bool](t, tab, `document.activeElement.matches('#evidence-reference')`); i++ {
		press(t, tab, "\t")
	}
	expectFocused(t, tab, "#evidence-reference")
	press(t, tab, "\t")
	press(t, tab, " ")
	press(t, tab, "\t")
	press(t, tab, "\r")
	eventually(t, tab, `document.body.textContent.includes("Creator evidence was not recorded")`, "invalid evidence error not shown")
	if eval[string](t, tab, `document.querySelector('#evidence-reference').value`) != "Archive 42" {
		t.Fatal("evidence reference not retained")
	}
	fill(t, tab, "#evidence-workspace", workspaceID.String())
	for i := 0; i < 40 && !eval[bool](t, tab, `document.activeElement.matches('input[name="attest"]')`); i++ {
		press(t, tab, "\t")
	}
	expectFocused(t, tab, `input[name="attest"]`)
	press(t, tab, " ")
	press(t, tab, "\t")
	press(t, tab, "\r")
	eventually(t, tab, `document.body.textContent.includes("Creator evidence recorded")`, "attestation not saved")
	expectText(t, tab, "#creator-evidence-heading", regexp.MustCompile("unknown creator"))
	if eval[bool](t, tab, `document.body.textContent.includes('Private legacy')`) {
		t.Fatal("private workspace name exposed")
	}
}
