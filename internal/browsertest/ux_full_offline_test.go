//go:build browser

package browsertest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/page"
)

func TestClientFullOfflineRecoveryPreservesDraft(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "offline.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	cfg.HTTP.SSEPollInterval = 100 * time.Millisecond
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Offline recovery"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := clients.NewService(db, config.SQLite, auth, 50)
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: "Initial client"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(service, nil)
	routes := handler.Routes()

	var mu sync.Mutex
	offline := false
	active := make(map[*http.Request]context.CancelFunc)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if offline {
			mu.Unlock()
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		requestCtx, cancel := context.WithCancel(r.Context())
		active[r] = cancel
		mu.Unlock()
		defer func() {
			mu.Lock()
			delete(active, r)
			mu.Unlock()
			cancel()
		}()
		routes.ServeHTTP(w, r.WithContext(requestCtx))
	}))
	t.Cleanup(server.Close)

	tab := fixture.newTab(t, 1280, 900, "")
	signInOn(t, tab, server.URL)
	call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: `
		document.addEventListener('htmx:after:swap', event => {
			if (event.detail?.ctx?.target?.id === 'client-list') window.__offlineInitialRefresh = true;
		});`})
	clientPath := "/workspaces/" + owner.WorkspaceID.String() + "/clients"
	navigateTo(t, tab, server.URL+clientPath)
	eventually(t, tab, `window.__offlineInitialRefresh && document.querySelector('#realtime-status')?.textContent.includes('Live')`, "initial client stream did not finish synchronizing")
	click(t, tab, "[data-client-create]")
	waitVisible(t, tab, "[data-client-dialog]:modal")
	fill(t, tab, "#client-display-name", "Offline draft")

	mu.Lock()
	offline = true
	for _, cancel := range active {
		cancel()
	}
	mu.Unlock()
	eventuallyWithin(t, tab, `document.querySelector('#realtime-status')?.textContent.toLowerCase().includes('reconnect')`, "offline stream did not report reconnection", 15*time.Second)
	click(t, tab, `form.create button[type="submit"]`)
	eventually(t, tab, `document.querySelector('.toasts .alert-error') !== null`, "offline submission did not show an error")
	if !eval[bool](t, tab, `document.querySelector('[data-client-dialog]:modal') && document.querySelector('#client-display-name')?.value === 'Offline draft' && !document.querySelector('form.create button[type="submit"]').disabled`) {
		t.Fatal("offline submission lost or disabled the draft")
	}

	if _, err := service.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: "Client created while offline"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	offline = false
	mu.Unlock()
	eventuallyWithin(t, tab, `document.querySelector('#realtime-status')?.textContent.includes('waiting')`, "reconnected stream did not report the deferred client update", 30*time.Second)
	if !eval[bool](t, tab, `document.querySelector('[data-client-dialog]:modal') && document.querySelector('#client-display-name')?.value === 'Offline draft'`) {
		t.Fatal("stream recovery replaced the unsaved draft")
	}
	click(t, tab, `form.create button[type="submit"]`)
	eventually(t, tab, `!location.pathname.endsWith('/clients') && document.body.textContent.includes('Offline draft')`, "restored connection did not save the draft")
	navigateTo(t, tab, server.URL+clientPath)
	eventually(t, tab, `document.querySelector('#client-list')?.textContent.includes('Client created while offline') && document.querySelector('#client-list')?.textContent.includes('Offline draft')`, "client list did not show the recovered update and saved draft")
}
