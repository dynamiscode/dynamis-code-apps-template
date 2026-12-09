//go:build browser

package browsertest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestUXOfflineEditorConflictRetry(t *testing.T) {
	peer, path := editDialogEngagementFixture(t)
	fixture := peer.Value(fixtureContextKey{}).(*browserFixture)
	upstream, err := url.Parse(fixture.baseURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.FlushInterval = -1
	var offline atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	tab := fixture.newTab(t, 1280, 900, "")
	signInOn(t, tab, server.URL)
	navigateTo(t, tab, server.URL+path)
	navigate(t, peer, path)
	for _, current := range []context.Context{tab, peer} {
		click(t, current, `[data-notes-editor] summary`)
		waitVisible(t, current, `[data-notes-rich] .ProseMirror`)
		click(t, current, `[data-notes-source-mode]`)
		waitVisible(t, current, `#engagement-notes`)
	}

	fill(t, tab, "#engagement-notes", "Offline editor draft")
	offline.Store(true)
	if !eval[bool](t, tab, `fetch(location.href, {cache: 'no-store'}).then(() => false, () => true)`, awaitPromise) {
		t.Fatal("offline browser request unexpectedly succeeded")
	}
	if !eval[bool](t, tab, `document.querySelector('[data-notes-editor]').open && document.querySelector('#engagement-notes').value === 'Offline editor draft'`) {
		t.Fatal("network interruption lost the open editor draft")
	}

	fill(t, peer, "#engagement-notes", "Saved while editor was offline")
	click(t, peer, `[data-notes-form] button[type=submit]`)
	eventually(t, peer, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Saved while editor was offline')`, "online editor did not save")

	offline.Store(false)
	if !eval[bool](t, tab, `fetch(location.href, {cache: 'no-store'}).then(response => response.ok, () => false)`, awaitPromise) {
		t.Fatal("browser did not reconnect")
	}
	if !eval[bool](t, tab, `document.querySelector('[data-notes-editor]').open && document.querySelector('#engagement-notes').value === 'Offline editor draft'`) {
		t.Fatal("reconnection lost the open editor draft")
	}
	click(t, tab, `[data-notes-form] button[type=submit]`)
	eventually(t, tab, `Boolean(document.querySelector('[data-notes-editor][data-notes-conflict]') && document.querySelector('#engagement-notes')?.value === 'Offline editor draft' && document.querySelector('[data-notes-form] [role=alert]'))`, "conflict did not retain the offline draft and show an error")
	click(t, tab, `[data-notes-form] button[type=submit]`)
	eventually(t, tab, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Offline editor draft')`, "retry did not save the offline draft")
	navigate(t, peer, path)
	eventually(t, peer, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Offline editor draft')`, "retried offline draft did not persist")
}
