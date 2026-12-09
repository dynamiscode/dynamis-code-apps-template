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
	"github.com/chromedp/chromedp/kb"
)

func TestHistoryTablesOnNarrowScreensWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "history.db")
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
	longActor := strings.Repeat("a", 60) + "@example.test"
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: longActor, Password: fixturePassword, WorkspaceName: "History fixture"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	longEvent := strings.Repeat("event", 50)
	longTarget := strings.Repeat("target", 40)
	if _, err := db.Exec(`INSERT INTO audit_events (event_type, actor_user_id, auth_method, workspace_id, target_type, action, outcome, metadata, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, longEvent, owner.UserID, "local", owner.WorkspaceID, longTarget, "update", "success", "{}", now); err != nil {
		t.Fatal(err)
	}
	var webhookID, eventID int64
	longName := strings.Repeat("webhook", 14)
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
	signInAs(t, tab, longActor, fixturePassword)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	workspace := "/workspaces/" + owner.WorkspaceID.String()

	for _, tc := range []struct{ path, region, help, value string }{
		{workspace + "/settings/audit?all=1", "#audit-table [role=region]", "#audit-table-scroll-help", longTarget},
		{workspace + "/settings/webhooks/" + webhooks.WebhookID(webhookID).String() + "/deliveries", ".table-scroll[role=region]", "#webhook-deliveries-scroll-help", longEvent},
	} {
		navigate(t, tab, tc.path)
		expectNoOverflow(t, tab, 320)
		if !eval[bool](t, tab, fmt.Sprintf(`(() => { const r = document.querySelector(%s), help = document.querySelector(%s); return r && help && help.getClientRects().length > 0 && r.getAttribute('aria-describedby') === help.id && r.tabIndex === 0 && r.innerText.includes(%s) && r.scrollWidth > r.clientWidth; })()`, jsString(tc.region), jsString(tc.help), jsString(tc.value))) {
			t.Fatalf("history table missing scroll guidance, data, or keyboard access: %s", tc.path)
		}
		if tc.value == longTarget && !eval[bool](t, tab, fmt.Sprintf(`(() => { const row = [...document.querySelectorAll("#audit-table tbody tr")].find(r => r.innerText.includes(%s)); return row && row.innerText.includes(%s) && row.innerText.includes(%s) && [...row.querySelectorAll("td")].every(cell => cell.getBoundingClientRect().width <= 280); })()`, jsString(longEvent), jsString(longTarget), jsString(longActor))) {
			t.Fatal("audit row lost or failed to wrap long event, actor, or target")
		}
		eval[any](t, tab, fmt.Sprintf(`document.querySelector(%s).focus()`, jsString(tc.region)))
		press(t, tab, kb.ArrowRight)
		eventually(t, tab, fmt.Sprintf(`document.querySelector(%s).scrollLeft > 0`, jsString(tc.region)), "keyboard did not scroll history table")
	}
	if !eval[bool](t, tab, `document.querySelector('main').innerText.includes('Could not reach the endpoint.')`) {
		t.Fatal("delivery error explanation missing")
	}
}
