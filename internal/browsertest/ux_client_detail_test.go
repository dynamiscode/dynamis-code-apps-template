//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestClientDetailNarrowInlineConflictRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "client-detail.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Detail"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := clients.NewService(db, config.SQLite, auth, 50)
	name := strings.Repeat("LongClientName", 10)
	client, err := service.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: name}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(service, nil)
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: `window.EventSource = undefined`})
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/clients/" + client.ID.String()
	navigate(t, tab, path)
	waitVisible(t, tab, "#client-detail")
	eventually(t, tab, `document.querySelector('h1')?.textContent.trim() === `+jsString(name), "long client name not displayed")
	expectNoOverflow(t, tab, 320)
	if !eval[bool](t, tab, `(() => { const h = document.querySelector('h1'); return h.scrollWidth <= h.clientWidth && h.scrollHeight <= h.clientHeight && h.getBoundingClientRect().height > 40; })()`) {
		t.Fatal("long client name did not reflow without clipping")
	}

	summary := `#client-detail details:has(#inline-display_name) > summary`
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	expectFocused(t, tab, "#inline-display_name")
	expectNoOverflow(t, tab, 320)
	press(t, tab, kb.Escape)
	expectFocused(t, tab, summary)

	run(t, tab, chromedp.KeyEvent(kb.Enter))
	expectFocused(t, tab, "#inline-display_name")
	draft := "Name recovered after conflict"
	fill(t, tab, "#inline-display_name", draft)

	peer := fixture.newTab(t, 320, 800, "")
	signInAs(t, peer, fixtureOwnerEmail, fixturePassword)
	navigate(t, peer, path)
	click(t, peer, `#client-detail details:has(#inline-phone) > summary`)
	fill(t, peer, "#inline-phone", "123456789")
	click(t, peer, `#inline-phone ~ div button[aria-label="Save value"]`)
	eventually(t, peer, `document.querySelector('#client-detail')?.textContent.includes('123456789')`, "peer edit was not saved")

	click(t, tab, `#inline-display_name ~ div button[aria-label="Save value"]`)
	waitVisible(t, tab, "#inline-display_name-error")
	if !eval[bool](t, tab, `(() => { const input = document.querySelector('#inline-display_name'); const error = document.querySelector('#inline-display_name-error'); return input.value === `+jsString(draft)+` && input.getAttribute('aria-invalid') === 'true' && input.getAttribute('aria-describedby') === error.id && error.getAttribute('role') === 'alert' && error.textContent.trim().length > 0; })()`) {
		t.Fatal("conflict did not preserve and identify the rejected draft")
	}
	expectNoOverflow(t, tab, 320)
	click(t, tab, "#inline-display_name")
	expectFocused(t, tab, "#inline-display_name")
	click(t, tab, `#client-detail details:has(#inline-display_name) button[type=submit]`)
	eventually(t, tab, `document.querySelector('h1')?.textContent.trim() === `+jsString(draft), "retry did not save the draft")
	expectNoOverflow(t, tab, 320)
}
