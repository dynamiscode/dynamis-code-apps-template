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

func TestWorkspaceHomeCardsAndClientBreadcrumbAt320(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "home-cards.db")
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
	const workspaceName = "Association for the sustainable development of communities and local businesses"
	const clientName = "Foundation for the advancement of community services and neighbourhood partnerships"
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: workspaceName}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := clients.NewService(db, config.SQLite, auth, 50)
	client, err := service.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: clientName}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(service, nil)
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	eventually(t, tab, `Boolean(document.querySelector('a[href="/recoverable-workspaces"]') && document.querySelector('a[href="/instance/workspace-allowances"]'))`, "workspace administration links missing")
	expectNoOverflow(t, tab, 320)
	workspace := "/workspaces/" + owner.WorkspaceID.String()
	navigate(t, tab, workspace)
	waitVisible(t, tab, "[data-workspace-home]")
	eventually(t, tab, fmt.Sprintf(`document.querySelector('main h1')?.textContent.trim() === %s`, jsString(workspaceName)), "long workspace name missing from home")
	expectNoOverflow(t, tab, 320)

	card := fmt.Sprintf(`.workspace-cards a[href=%q]`, workspace+"/clients")
	eventually(t, tab, fmt.Sprintf(`(() => { const a = document.querySelector(%s); return !!a && a.innerText.includes('Clients') && a.getBoundingClientRect().width > 0; })()`, jsString(card)), "Clients home card is missing its visible label")
	grantKeyboardActivate(t, tab, card, kb.Enter)
	eventually(t, tab, fmt.Sprintf(`location.pathname === %s && document.querySelector('main h1')?.textContent.trim() === 'Clients'`, jsString(workspace+"/clients")), "keyboard activation of Clients card did not open clients")
	expectNoOverflow(t, tab, 320)

	navigate(t, tab, workspace+"/clients/"+client.ID.String())
	waitVisible(t, tab, "#client-detail")
	eventually(t, tab, fmt.Sprintf(`document.querySelector('main h1')?.textContent.trim() === %s`, jsString(clientName)), "long client name missing from detail")
	breadcrumb := `main nav[aria-label="Clients"] .breadcrumbs a`
	eventually(t, tab, fmt.Sprintf(`(() => { const nav = document.querySelector('main nav[aria-label="Clients"]'); const link = nav?.querySelector('.breadcrumbs a'); const current = nav?.querySelector('[aria-current="page"]'); return link?.textContent.trim() === 'Clients' && current?.textContent.trim() === %s; })()`, jsString(clientName)), "client breadcrumbs lack useful labels or current page")
	expectNoOverflow(t, tab, 320)
	grantKeyboardActivate(t, tab, breadcrumb, kb.Enter)
	eventually(t, tab, fmt.Sprintf(`location.pathname === %s && document.querySelector('main h1')?.textContent.trim() === 'Clients'`, jsString(workspace+"/clients")), "keyboard activation of breadcrumb did not return to clients")
	expectNoOverflow(t, tab, 320)
}
