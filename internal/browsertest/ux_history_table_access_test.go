//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/web"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestWebhookHistoryKeyboardAccessWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "history-access.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "History access"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	longName := strings.Repeat("history", 14)
	longEvent := "client.created"
	var webhookID, eventID int64
	if err := db.QueryRow(`INSERT INTO webhooks (workspace_id, name, url, secret_ciphertext, events, created_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, owner.WorkspaceID, longName, "https://example.com/hook", "unused", `["client.created"]`, now).Scan(&webhookID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO webhook_events (workspace_id, event_type, created_at) VALUES (?, ?, ?) RETURNING id`, owner.WorkspaceID, longEvent, now).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO webhook_deliveries (webhook_id, event_id, event_type, payload, attempt_count, status, last_status_code, last_error, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, webhookID, eventID, longEvent, `{}`, 3, "failed", 500, "network-error", now); err != nil {
		t.Fatal(err)
	}
	service := webhooks.NewService(db, cfg.Database.Driver, auth, secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion), nil)
	handler, err := web.NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "", nil, service)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	registry := "/workspaces/" + owner.WorkspaceID.String() + "/settings/webhooks"
	history := registry + "/" + webhooks.WebhookID(webhookID).String() + "/deliveries"
	navigate(t, tab, registry)
	run(t, tab, chromedp.Focus(`a[href$="/deliveries"]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`location.pathname === %s`, jsString(history)), "history link did not navigate without JavaScript")
	expectNoOverflow(t, tab, 320)

	const region = `[role="region"][aria-label="Delivery history"]`
	if !eval[bool](t, tab, fmt.Sprintf(`(() => {
		const r = document.querySelector(%s), help = document.getElementById('webhook-deliveries-scroll-help');
		const table = r && r.querySelector('table');
		const row = table && table.querySelector('tbody tr');
		return r && r.tabIndex === 0 && r.scrollWidth > r.clientWidth &&
			help && help.getClientRects().length > 0 && r.getAttribute('aria-describedby') === help.id &&
			table && table.querySelector('caption')?.textContent.trim() === 'Delivery history' &&
			row && row.textContent.includes(%s) && row.textContent.includes('500') &&
			row.textContent.includes('Could not reach the endpoint.');
	})()`, jsString(region), jsString(longEvent))) {
		t.Fatal("history region, table name, guidance, or delivery details are missing")
	}
	if !eval[bool](t, tab, fmt.Sprintf(`(() => {
		const code = document.querySelector(%s).querySelector('tbody td:first-child code');
		const range = document.createRange();
		range.selectNodeContents(code);
		return range.getClientRects().length === 1;
	})()`, jsString(region))) {
		t.Fatal("delivery event wraps at a narrow viewport")
	}
	if !eval[bool](t, tab, fmt.Sprintf(`document.querySelector('h1').textContent.includes(%s)`, jsString(longName))) {
		t.Fatal("long webhook name is missing")
	}

	run(t, tab, chromedp.Focus(`main a[href$="/settings/webhooks"]`), chromedp.KeyEvent(kb.Tab))
	expectFocused(t, tab, region)
	press(t, tab, kb.ArrowRight)
	eventually(t, tab, fmt.Sprintf(`document.querySelector(%s).scrollLeft > 0`, jsString(region)), "arrow key did not scroll history table")

	run(t, tab, chromedp.Focus(`main a[href$="/settings/webhooks"]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, fmt.Sprintf(`location.pathname === %s`, jsString(registry)), "back link did not navigate without JavaScript")
}
