//go:build browser

package browsertest

import (
	"context"
	"testing"
)

func coreWorkspaceFixture(t *testing.T) (context.Context, string) {
	t.Helper()
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	return tab, fixture.openIsolatedWorkspace(t, tab)
}
