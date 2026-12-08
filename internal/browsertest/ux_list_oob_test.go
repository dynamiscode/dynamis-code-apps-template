//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
)

func clientListOOBFixture(t *testing.T) (context.Context, string) {
	fixture := newFixture(t, fixtureNone)
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "client-list.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Client list"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := clients.NewService(db, config.SQLite, auth, 50)
	for i := range 2 {
		if _, err := service.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: fmt.Sprintf("Picker client %d", i)}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(service, listprefs.NewService(db, config.SQLite, auth))
	handler.EnableListViews(listviews.NewService(db, config.SQLite, auth))
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	return tab, "/workspaces/" + owner.WorkspaceID.String()
}

func TestClientFilterViewAndColumnsSurviveConcurrentRefresh(t *testing.T) {
	owner, workspace := clientListOOBFixture(t)
	path := workspace + "/clients"
	navigate(t, owner, path)
	waitVisible(t, owner, ".list-view-table tbody tr")

	click(t, owner, "#list-filter-add summary")
	click(t, owner, `#list-filter-add [data-filter-field="displayName"]`)
	waitVisible(t, owner, "#list-filter-value")
	click(t, owner, `.client-add-step input[name="filter_op"][value="contains"]`)
	fill(t, owner, "#list-filter-value", "0")
	click(t, owner, `.client-add-step button[type="submit"]`)
	eventually(t, owner, `document.querySelector('.list-filter-chip')?.textContent.includes('0') && document.querySelector('#list-results')?.textContent.includes('Picker client 0') && !document.querySelector('#list-results')?.textContent.includes('Picker client 1')`, "name filter did not restrict clients")

	click(t, owner, "#list-view-menu > summary")
	if !eval[bool](t, owner, `document.querySelector('.list-views-save').open`) {
		click(t, owner, ".list-views-save > summary")
	}
	fill(t, owner, "#list-view-save-name", "Filtered clients")
	click(t, owner, `.list-views-save button[type="submit"]`)
	eventually(t, owner, `document.querySelector('#list-view-menu')?.textContent.includes('Filtered clients')`, "filtered view was not saved")

	fill(t, owner, "#list-search", "Picker client")
	eventually(t, owner, `new URLSearchParams(location.search).get('q') === 'Picker client' && document.querySelector('.list-view-apply input[name=q]')?.value === 'Picker client' && document.querySelector('.list-filter-chip')?.textContent.includes('0') && document.querySelector('#list-results')?.textContent.includes('Picker client 0') && !document.querySelector('#list-results')?.textContent.includes('Picker client 1')`, "search did not update saved-view context while preserving the filter")

	click(t, owner, columnMenu)
	click(t, owner, `#list-column-switches [data-column-key="email"] input[type="checkbox"]`)
	eventually(t, owner, `document.querySelector('.list-columns-panel')?.closest('details')?.open && !document.querySelector('#list-column-switches [data-column-key="email"] input').checked && !document.querySelector('.list-view-table th[data-column="email"]') && document.querySelector('.list-filter-chip')?.textContent.includes('0') && document.querySelector('.list-view-apply input[name=q]')?.value === 'Picker client' && document.querySelector('#list-results')?.textContent.includes('Picker client 0') && !document.querySelector('#list-results')?.textContent.includes('Picker client 1')`, "column update lost the open menu, filtered results, or view context")

	peer := newPeer(t, owner)
	navigate(t, peer, path+"/new")
	fillByLabel(t, peer, "Display name", "Picker client 0 concurrent")
	clickByText(t, peer, "Create client")
	eventually(t, peer, `/\/clients\/[^/?]+$/.test(location.pathname)`, "peer did not create client")
	eventually(t, owner, `(() => {
		const list = document.querySelector('#client-list');
		const results = document.querySelector('#list-results')?.textContent || '';
		return document.querySelector('#realtime-status')?.textContent.trim() === list?.dataset.liveWaiting &&
			document.querySelector('.list-columns-panel')?.closest('details')?.open &&
			!document.querySelector('#list-column-switches [data-column-key="email"] input').checked &&
			document.querySelector('.list-filter-chip')?.textContent.includes('0') &&
			document.querySelector('.list-view-apply input[name=q]')?.value === 'Picker client' &&
			results.includes('Picker client 0') && !results.includes('Picker client 0 concurrent');
	})()`, "concurrent change was not deferred while the columns menu was open")
	click(t, owner, columnMenu)
	click(t, owner, "#client-list .workspace-heading")
	eventually(t, owner, `(() => {
		const params = new URLSearchParams(location.search);
		const results = document.querySelector('#list-results')?.textContent || '';
		return params.get('q') === 'Picker client' && document.querySelector('#list-search')?.value === 'Picker client' &&
			document.querySelector('.list-filter-chip')?.textContent.includes('0') &&
			document.querySelector('.list-view-apply input[name=q]')?.value === 'Picker client' &&
			document.querySelector('#list-view-menu')?.textContent.includes('Filtered clients') &&
			!document.querySelector('.list-columns-panel')?.closest('details')?.open &&
			!document.querySelector('#list-column-switches [data-column-key="email"] input').checked &&
			!document.querySelector('.list-view-table th[data-column="email"]') &&
			results.includes('Picker client 0 concurrent') && !results.includes('Picker client 1');
	})()`, "concurrent refresh lost the filter, view, columns, search, or matching client")
}
