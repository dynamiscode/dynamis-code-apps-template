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
	for i := 0; i < 30 && !eval[bool](t, tab, `document.activeElement.matches('input[name="limit"]')`); i++ {
		press(t, tab, "\t")
	}
	expectFocused(t, tab, `input[name="limit"]`)
	press(t, tab, "0")
	press(t, tab, "\t")
	expectFocused(t, tab, `form[action="/instance/workspace-allowances"] button`)
	press(t, tab, "\r")
	eventually(t, tab, `document.body.textContent.includes("Allowance saved")`, "keyboard submission did not save")
	navigateTo(t, tab, baseURL+"/?workspaces=1")
	click(t, tab, "details.collapse summary")
	fill(t, tab, `input[name="name"]`, "Blocked workspace")
	click(t, tab, `form[action="/workspaces"] button[type="submit"]`)
	eventually(t, tab, `document.body.textContent.includes("allowance")`, "allowance error not visible")
	navigateTo(t, tab, baseURL+"/language?locale=es&return_to="+urlQuery("/instance/workspace-allowances"))
	expectAttribute(t, tab, "html", "lang", "es")
	expectText(t, tab, "h1", regexp.MustCompile("Límites de creación"))
	expectText(t, tab, `label[for^="limit-"]`, regexp.MustCompile("vacío significa ilimitado"))
}
