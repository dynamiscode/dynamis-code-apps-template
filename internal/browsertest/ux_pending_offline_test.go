//go:build browser

package browsertest

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/page"
)

func interruptibleStream(t *testing.T, fixture *browserFixture, pathSuffix string) (*httptest.Server, *atomic.Bool, func()) {
	t.Helper()
	upstream, err := url.Parse(fixture.baseURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.FlushInterval = -1
	var offline atomic.Bool
	var mu sync.Mutex
	var stopStream context.CancelFunc
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, pathSuffix) {
			proxy.ServeHTTP(w, r)
			return
		}
		if offline.Load() {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		mu.Lock()
		stopStream = cancel
		mu.Unlock()
		defer cancel()
		proxy.ServeHTTP(w, r.WithContext(ctx))
	}))
	t.Cleanup(server.Close)
	interrupt := func() {
		offline.Store(true)
		mu.Lock()
		cancel := stopStream
		mu.Unlock()
		if cancel == nil {
			t.Fatal("event stream was not active")
		}
		cancel()
	}
	return server, &offline, interrupt
}

func TestNotificationsRecoverAfterNetworkInterruption(t *testing.T) {
	fixture := newFixture(t)
	server, offline, interrupt := interruptibleStream(t, fixture, "/notifications/events")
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
	before := eval[int](t, tab, `Number(document.querySelector('[data-unread-count]').textContent)`)
	interrupt()
	eventuallyWithin(t, tab, `document.querySelector('[data-notification-live]').textContent.includes('Trying to reconnect')`, "notification stream did not report disconnection", 15*time.Second)
	db, err := sql.Open("sqlite", fixture.appDBFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO notifications (user_id, workspace_id, notification_type, title, body, created_at)
		SELECT u.id, wm.workspace_id, 'system', 'Offline recovery fixture', 'Synthetic notification', strftime('%Y-%m-%dT%H:%M:%fZ','now')
		FROM users u JOIN workspace_members wm ON wm.user_id=u.id WHERE u.email=? LIMIT 1`, fixtureOwnerEmail); err != nil {
		t.Fatal(err)
	}
	offline.Store(false)
	eventuallyWithin(t, tab, fmt.Sprintf(`Number(document.querySelector('[data-unread-count]').textContent) === %d && document.querySelector('[data-notification-live]').textContent.includes('new notification')`, before+1), "notification was not replayed after reconnection", 30*time.Second)
}

func TestClientsRecoverAfterNetworkInterruption(t *testing.T) {
	fixture := newFixture(t)
	server, offline, interrupt := interruptibleStream(t, fixture, "/clients/events")
	tab := fixture.newTab(t, 1280, 900, "")
	call(t, tab, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: `(() => {
		window.__clientStreamOpened = 0;
		const NativeEventSource = window.EventSource;
		window.EventSource = class extends NativeEventSource {
			constructor(...args) {
				super(...args);
				if (String(args[0]).includes('/clients/events')) this.addEventListener('open', () => window.__clientStreamOpened++);
			}
		};
	})()`})
	signInOn(t, tab, server.URL)
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, ".cards a")
	}
	waitVisible(t, tab, "[data-workspace-home]")
	click(t, tab, ".workspace-cards a[href$='/clients']")
	eventually(t, tab, `window.__clientStreamOpened > 0 && document.querySelector('#realtime-status')?.textContent.includes('Live')`, "client stream did not connect")
	clientPath := eval[string](t, tab, "location.pathname")
	interrupt()
	eventuallyWithin(t, tab, `document.querySelector('#realtime-status')?.textContent.toLowerCase().includes('reconnect')`, "client stream did not report disconnection", 15*time.Second)
	peer := fixture.newTab(t, 1280, 900, "")
	signInOn(t, peer, server.URL)
	navigateTo(t, peer, server.URL+clientPath+"/new")
	fillByLabel(t, peer, "Display name", "Offline client fixture")
	clickByText(t, peer, "Create client")
	eventually(t, peer, `/\/clients\/(?!new$)[^/?]+$/.test(location.pathname)`, "peer did not create client")
	offline.Store(false)
	eventuallyWithin(t, tab, `document.querySelector('#client-list')?.textContent.includes('Offline client fixture')`, "client change did not appear after reconnection", 30*time.Second)
}
