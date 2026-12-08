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

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

func TestNotificationsFullOfflineRecovery(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "notifications.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Notification recovery"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	routes := handler.Routes()
	var mu sync.Mutex
	offline := false
	var markGate chan struct{}
	failMark := false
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
		gate, fail := markGate, failMark
		if r.Method == http.MethodPost && gate != nil {
			mu.Unlock()
			<-gate
			if fail {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			routes.ServeHTTP(w, r)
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
	call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: `(() => {
		window.__notificationStreamOpened = 0;
		const NativeEventSource = window.EventSource;
		window.EventSource = class extends NativeEventSource {
			constructor(...args) { super(...args); this.addEventListener('open', () => window.__notificationStreamOpened++); }
		};
	})()`})
	signInOn(t, tab, server.URL)
	navigateTo(t, tab, server.URL+"/notifications")
	eventually(t, tab, `window.__notificationStreamOpened > 0`, "notification stream did not open")
	create := func(title string) {
		t.Helper()
		n, err := auth.CreateNotification(ctx, identity.Principal{AuthMethod: "system"}, identity.NotificationInput{
			RecipientUserID: owner.UserID, WorkspaceID: owner.WorkspaceID,
			NotificationType: "system", Title: title, Body: "Recovery fixture",
		}, identity.AuditContext{})
		if err != nil || n.ID == 0 {
			t.Fatalf("create notification: id=%v err=%v", n.ID, err)
		}
	}
	create("Before disconnection")
	eventually(t, tab, `Number(document.querySelector('[data-unread-count]').textContent) === 1`, "first notification was not received")

	mu.Lock()
	offline = true
	for _, cancel := range active {
		cancel()
	}
	mu.Unlock()
	eventuallyWithin(t, tab, `document.querySelector('[data-notification-live]').textContent.includes('Trying to reconnect')`, "offline stream did not report disconnection", 15*time.Second)
	eval[bool](t, tab, `(fetch('/notifications', {cache: 'no-store'}).then(() => window.__offlineProbe = 'unexpected response', () => window.__offlineProbe = 'blocked'), true)`)
	eventually(t, tab, `window.__offlineProbe === 'blocked'`, "ordinary requests were not blocked while offline")
	create("During disconnection")
	if !eval[bool](t, tab, `Number(document.querySelector('[data-unread-count]').textContent) === 1`) {
		t.Fatal("offline notification changed the existing unread count")
	}

	mu.Lock()
	offline = false
	mu.Unlock()
	eventuallyWithin(t, tab, `window.__notificationStreamOpened > 1 && Number(document.querySelector('[data-unread-count]').textContent) === 2 && document.querySelector('[data-notification-live]').textContent.includes('new notification')`, "notification was not replayed after reconnecting", 30*time.Second)
	click(t, tab, `.notification-center a[href='/notifications']`)
	eventually(t, tab, `document.querySelector('.notification-list')?.textContent.includes('Before disconnection') && document.querySelector('.notification-list')?.textContent.includes('During disconnection') && Number(document.querySelector('[data-unread-count]').textContent) === 2`, "refresh did not preserve both unread notifications")

	mu.Lock()
	markGate = make(chan struct{})
	failMark = true
	gate := markGate
	var release sync.Once
	defer release.Do(func() { close(gate) })
	mu.Unlock()
	click(t, tab, `.notification-list li:last-child form button`)
	eventually(t, tab, `(() => {
		const card = document.querySelector('.notification-list li:last-child');
		return card.querySelector('[data-notification-status]').textContent.trim() === 'read' &&
			Number(document.querySelector('[data-unread-count]').textContent) === 1 &&
			card.querySelector('button').disabled;
	})()`, "mark-read did not show optimistic state")
	release.Do(func() { close(gate) })
	eventually(t, tab, `(() => {
		const card = document.querySelector('.notification-list li:last-child');
		return card.querySelector('[data-notification-status]').textContent.trim() === 'Unread' &&
			Number(document.querySelector('[data-unread-count]').textContent) === 2 &&
			!card.querySelector('button').disabled &&
			card.querySelector('[role=alert]').textContent.trim().length > 0;
	})()`, "failed mark-read did not restore unread state")
	run(t, tab, chromedp.EmulateViewport(320, 800))
	eventually(t, tab, `(() => {
		const card = document.querySelector('.notification-list li:last-child');
		const heading = card.querySelector('h2').getBoundingClientRect();
		const form = card.querySelector('form').getBoundingClientRect();
		return heading.width >= 150 && form.top >= heading.bottom;
	})()`, "notification error controls compressed the title at narrow width")
	expectNoOverflow(t, tab, 320)

	mu.Lock()
	markGate = nil
	mu.Unlock()
	click(t, tab, `.notification-list li:last-child form button`)
	eventually(t, tab, `(() => {
		const card = document.querySelector('.notification-list li:last-child');
		return card.querySelector('[data-notification-status]').textContent.trim() === 'read' &&
			Number(document.querySelector('[data-unread-count]').textContent) === 1 &&
			!card.querySelector('form');
	})()`, "retry did not show server-confirmed read state")
}
