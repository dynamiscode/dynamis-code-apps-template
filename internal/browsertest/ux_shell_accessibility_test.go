//go:build browser

package browsertest

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp/kb"
)

func TestUXShellSkipLinkVisibleDesktop(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1200, 800, "")
	signIn(t, tab)
	openWorkspaceSettings(t, tab, "")

	press(t, tab, kb.Tab)
	expectFocused(t, tab, ".skip-link")
	if !eval[bool](t, tab, `(() => {
		const link = document.querySelector('.skip-link');
		const rect = link.getBoundingClientRect();
		return document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2) === link;
	})()`) {
		t.Fatal("focused skip link is obscured")
	}
	press(t, tab, kb.Enter)
	eventually(t, tab, `location.hash === '#main'`, "skip link did not navigate to main content")
}

func TestUXShellAccessibilityMobile(t *testing.T) {
	fixture := newFixture(t)
	for _, user := range []struct {
		name, email, password string
		canSeeFiles           bool
	}{
		{"owner", fixtureOwnerEmail, fixturePassword, true},
		{"member", fixtureMemberEmail, fixtureMemberPass, false},
	} {
		t.Run(user.name, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			signInAs(t, tab, user.email, user.password)
			workspace := openWorkspaceSettings(t, tab, "")

			press(t, tab, kb.Tab)
			expectFocused(t, tab, ".skip-link")
			press(t, tab, kb.Enter)
			eventually(t, tab, `location.hash === '#main'`, "skip link did not navigate to main content")
			press(t, tab, kb.Tab)
			eventually(t, tab, `document.querySelector('main#main').contains(document.activeElement)`, "Tab after skip link did not reach main content")

			grantKeyboardActivate(t, tab, "#app-drawer-button", kb.Enter)
			eventually(t, tab, `document.querySelector('#app-drawer').checked && document.querySelector('#app-drawer-button').getAttribute('aria-expanded') === 'true' && document.querySelector('#app-drawer-content').inert && document.querySelector('#app-drawer-navigation').contains(document.activeElement)`, "keyboard did not open the drawer and move focus into navigation")

			filesSelector := fmt.Sprintf(`#app-drawer-navigation a[href=%q]`, workspace+"/files")
			if got := eval[bool](t, tab, fmt.Sprintf(`!!document.querySelector(%q)`, filesSelector)); got != user.canSeeFiles {
				t.Fatalf("files navigation visible = %t, want %t", got, user.canSeeFiles)
			}

			press(t, tab, kb.Escape)
			eventually(t, tab, `!document.querySelector('#app-drawer').checked && !document.querySelector('#app-drawer-content').inert && document.querySelector('#app-drawer-button').getAttribute('aria-expanded') === 'false' && document.activeElement === document.querySelector('#app-drawer-button')`, "Escape did not close the drawer and restore focus")

			press(t, tab, kb.Enter)
			eventually(t, tab, `document.querySelector('#app-drawer').checked && document.querySelector('#app-drawer-navigation').contains(document.activeElement)`, "keyboard did not reopen the drawer")
			clientsSelector := fmt.Sprintf(`#app-drawer-navigation a[href=%q]`, workspace+"/clients")
			grantKeyboardActivate(t, tab, clientsSelector, kb.Enter)
			eventually(t, tab, fmt.Sprintf(`location.pathname === %q`, workspace+"/clients"), "drawer link did not navigate to clients")
			waitVisible(t, tab, "#client-list")
		})
	}
}
