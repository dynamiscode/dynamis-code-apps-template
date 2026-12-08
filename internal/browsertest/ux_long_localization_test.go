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
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp/kb"
)

func TestSpanishLongWorkspaceAndClientAt320(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "localization.db")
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
	const workspaceName = "Asociación de profesionales para el desarrollo comunitario sostenible"
	const clientName = "Fundación para la integración y el desarrollo de comunidades rurales"
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: workspaceName}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 50)
	if _, err := clientService.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: clientName}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(clientService, nil)
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/clients"
	navigate(t, tab, "/language?locale=es&return_to="+urlQuery(path))
	eventually(t, tab, fmt.Sprintf(`document.documentElement.lang === 'es' && document.querySelector('h1')?.textContent.trim() === 'Clientes' && document.querySelector('.list-view-table tbody')?.textContent.includes(%s)`, jsString(clientName)), "Spanish client list or long client name missing")
	eventually(t, tab, fmt.Sprintf(`document.querySelector('header')?.textContent.includes(%s)`, jsString(workspaceName)), "long workspace name missing from mobile header")
	expectNoOverflow(t, tab, 320)

	found := false
	for range 100 {
		press(t, tab, kb.Tab)
		if eval[bool](t, tab, `document.activeElement === document.querySelector('#app-drawer-button')`) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("keyboard did not reach the navigation button")
	}
	press(t, tab, kb.Enter)
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#app-drawer').checked && document.querySelector('#app-drawer-navigation').contains(document.activeElement) && document.querySelector('#app-drawer-navigation').textContent.includes(%s)`, jsString(workspaceName)), "keyboard did not open navigation with the long workspace name")
	expectNoOverflow(t, tab, 320)
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('#app-drawer').checked && document.activeElement === document.querySelector('#app-drawer-button')`, "Escape did not close navigation and restore focus")

	found = false
	for range 100 {
		press(t, tab, kb.Tab)
		if eval[bool](t, tab, `document.activeElement === document.querySelector('#list-search')`) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("keyboard did not reach client search")
	}
	press(t, tab, "integración")
	eventually(t, tab, fmt.Sprintf(`document.querySelector('#list-search').value === 'integración' && document.querySelector('.list-view-table tbody')?.textContent.includes(%s)`, jsString(clientName)), "keyboard search did not retain the long client")
	expectNoOverflow(t, tab, 320)
}
