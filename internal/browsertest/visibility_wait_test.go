//go:build browser

package browsertest

import "testing"

func TestWaitVisibleFindsDynamicallyInsertedElement(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	eval[any](t, tab, `setTimeout(() => {
		const element = document.createElement("p");
		element.id = "delayed-result";
		element.textContent = "Ready";
		document.body.append(element);
	}, 100)`)
	waitVisible(t, tab, "#delayed-result")
}
