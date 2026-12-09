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
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestClientTimelineNarrowKeyboardAndLongEntries(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "timeline.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Timeline"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := clients.NewService(db, config.SQLite, auth, 50)
	client, err := service.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: "Timeline client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	longText := strings.Repeat("longunbrokenentry", 50) + " end"
	entry, err := service.AddTimelineEntry(ctx, actor, owner.WorkspaceID, client.ID, clients.TimelineInput{Type: "note", Text: longText}, identity.AuditContext{})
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
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/clients/"+client.ID.String())
	waitVisible(t, tab, "#timeline-"+entry.ID.String())
	expectNoOverflow(t, tab, 320)
	if !eval[bool](t, tab, `(() => { const section = document.querySelector('.client-timeline'); const heading = document.getElementById(section.getAttribute('aria-labelledby')); const p = document.querySelector('#timeline-`+entry.ID.String()+` .timeline-end > p'); return heading?.textContent.trim() === 'Timeline' && p?.textContent === `+jsString(longText)+` && p.scrollWidth <= p.clientWidth && p.scrollHeight <= p.clientHeight; })()`) {
		t.Fatal("timeline heading or long entry is missing, clipped, or does not wrap")
	}

	waitVisible(t, tab, "[data-timeline-open]")
	if !eval[bool](t, tab, `document.querySelector('[data-timeline-open]').textContent.trim() === 'Add entry'`) {
		t.Fatal("timeline disclosure has no accessible label")
	}
	run(t, tab, chromedp.Focus("[data-timeline-open]"), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('[data-timeline-dialog]').matches(':modal')`, "keyboard did not open timeline composer")
	if !eval[bool](t, tab, `(() => { const dialog = document.querySelector('[data-timeline-dialog]'); const heading = document.getElementById(dialog.getAttribute('aria-labelledby')); return heading?.textContent.trim() === 'Add entry' && ['timeline-text', 'timeline-type', 'timeline-channel'].every(id => [...document.getElementById(id).labels].some(label => label.textContent.trim().length > 0)); })()`) {
		t.Fatal("timeline dialog or entry fields lack accessible labels")
	}
	expectNoOverflow(t, tab, 320)
	const summary = `[data-timeline-dialog] details > summary`
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `document.querySelector('[data-timeline-dialog] details').open && document.querySelector('#timeline-search').getClientRects().length > 0`, "keyboard did not open correction disclosure")
	if !eval[bool](t, tab, `(() => { const summary = document.querySelector('[data-timeline-dialog] details > summary'); return summary.textContent.includes('Corrects entry') && ['timeline-search', 'timeline-corrects'].every(id => [...document.getElementById(id).labels].some(label => label.textContent.trim().length > 0)); })()`) {
		t.Fatal("correction disclosure or its fields lack accessible labels")
	}
	expectNoOverflow(t, tab, 320)
	press(t, tab, " ")
	eventually(t, tab, `!document.querySelector('[data-timeline-dialog] details').open`, "keyboard did not close correction disclosure")
	expectFocused(t, tab, summary)
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[data-timeline-dialog]').open && document.activeElement.matches('[data-timeline-open]')`, "closing composer did not restore focus")
}
