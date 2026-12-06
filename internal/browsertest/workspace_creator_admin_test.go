//go:build browser

package browsertest

import (
	"regexp"
	"testing"
)

func TestWorkspaceCreatorAllowanceJourney(t *testing.T) {
	tab := newTab(t, 390, 844, "")
	signInOn(t, tab, baseURL)
	navigateTo(t, tab, baseURL+"/?workspaces=1")
	click(t, tab, `a[href="/instance/workspace-allowances"]`)
	expectText(t, tab, "h1", regexp.MustCompile("Workspace creation allowances"))
	waitVisible(t, tab, `input[name="limit"]`)
	fill(t, tab, `input[name="limit"]`, "0")
	click(t, tab, `form[action="/instance/workspace-allowances"] button`)
	expectText(t, tab, `[role="status"]`, regexp.MustCompile("Allowance saved"))
	navigateTo(t, tab, baseURL+"/?workspaces=1")
	click(t, tab, "details.collapse summary")
	fill(t, tab, `input[name="name"]`, "Blocked workspace")
	click(t, tab, `form[action="/workspaces"] button[type="submit"]`)
	eventually(t, tab, `document.body.textContent.includes("allowance")`, "allowance error not visible")
}
