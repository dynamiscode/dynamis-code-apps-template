//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestEngagementMobileControls(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "engagements.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Mobile"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 50)
	client, err := clientService.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: strings.Repeat("Client", 20)}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := engagement.NewService(db, config.SQLite, auth)
	first, err := service.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "First", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "Second", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("LongName", 20)
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: name, ClientID: client.ID, StageID: first.ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(clientService, nil)
	handler.EnableEngagement(service)
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/engagements"
	navigate(t, tab, path)
	waitVisible(t, tab, ".card input[data-bulk-row]")
	expectNoOverflow(t, tab, 320)
	filter := `details:has(#engagement-stage-filter) > summary`
	run(t, tab, chromedp.Focus(filter), chromedp.KeyEvent(kb.Enter))
	waitVisible(t, tab, "#engagement-stage-filter")
	expectNoOverflow(t, tab, 320)
	selectByLabelID(t, tab, "engagement-stage-filter", first.ID.String())
	eventually(t, tab, `document.querySelector('#engagement-stage-filter').value === `+jsString(first.ID.String()), "stage filter selection did not change")
	run(t, tab, chromedp.Focus(`details:has(#engagement-stage-filter) button[type=submit]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `new URLSearchParams(location.search).get('stage') === `+jsString(first.ID.String()), "filter was not applied")
	click(t, tab, ".card input[data-bulk-row]")
	waitVisible(t, tab, "#bulk-engagement-stage")
	selectByLabelID(t, tab, "bulk-engagement-stage", second.ID.String())
	if !eval[bool](t, tab, `document.querySelector('#client-bulk input[name=confirm]').required`) {
		t.Fatal("bulk move lost its confirmation")
	}

	navigate(t, tab, path+"?view=board")
	move := `[aria-labelledby^="stage-"] details > summary`
	waitVisible(t, tab, move)
	run(t, tab, chromedp.Focus(move), chromedp.KeyEvent(kb.Enter))
	waitVisible(t, tab, `[aria-labelledby^="stage-"] details select`)
	expectNoOverflow(t, tab, 320)
	if !eval[bool](t, tab, `(() => { const e = document.querySelector('[aria-labelledby^="stage-"] details > summary'); return e.scrollWidth <= e.clientWidth && e.scrollHeight <= e.clientHeight; })()`) {
		t.Fatal("long move label is clipped")
	}

	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, path)
	click(t, tab, ".card input[data-bulk-row]")
	waitVisible(t, tab, "#bulk-engagement-stage")
	selectByLabelID(t, tab, "bulk-engagement-stage", second.ID.String())
	click(t, tab, `#client-bulk input[name=confirm]`)
	click(t, tab, `#client-bulk button[type=submit]`)
	eventually(t, tab, `document.querySelector('.card')?.textContent.includes('Second')`, "native bulk move did not persist")
}
