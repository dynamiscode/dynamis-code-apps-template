//go:build browser

package browsertest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/web"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXWebhookStatusAndRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "webhook-status.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Webhook status"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "Status authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	queue := jobs.NewQueue(db, config.SQLite, nil)
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	service := webhooks.NewService(db, config.SQLite, auth, keys, queue)
	if err := queue.Register(webhooks.JobKind, service.HandleJob); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "", nil, service)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	var reject atomic.Bool
	reject.Store(true)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reject.Load() {
			http.Error(w, "private receiver detail", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/webhooks"
	navigate(t, tab, path)
	eventually(t, tab, `document.querySelector('main').textContent.includes('No webhooks yet.') && !document.querySelector('.webhook-card')`, "empty webhook list not shown")
	fill(t, tab, "#webhook-name", "Status fixture")
	fill(t, tab, "#webhook-url", receiver.URL)
	selectByLabelID(t, tab, "webhook-token", token.ID.String())
	click(t, tab, `input[name="events"][value="client.created"]`)
	click(t, tab, `form:has(#webhook-name) button[name="action"][value="create"]`)
	waitVisible(t, tab, ".webhook-secret")
	navigate(t, tab, path)
	click(t, tab, ".webhook-history-link")
	eventually(t, tab, `document.querySelector('main').textContent.includes('No deliveries yet.') && !document.querySelector('main table')`, "empty delivery history not shown")
	deliveryPath := eval[string](t, tab, `location.pathname`)

	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	var clientID int64
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, "private status client", stamp, stamp).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]string{"id": id.EncodeKey(id.TypeClient, clientID), "displayName": "private status client"})
	if err != nil {
		t.Fatal(err)
	}
	publish := func() {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := service.PublishInTx(ctx, tx, owner.WorkspaceID, "client.created", payload, time.Now().UTC(), 0); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	process := func() {
		t.Helper()
		if _, err := db.Exec(`UPDATE background_jobs SET available_at = ? WHERE kind = ?`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), webhooks.JobKind); err != nil {
			t.Fatal(err)
		}
		if count, err := service.DeliverPending(ctx, 1); err != nil || count != 1 {
			t.Fatalf("process delivery: count %d, error %v", count, err)
		}
	}
	publish()
	process()
	navigate(t, tab, deliveryPath)
	eventually(t, tab, `(() => { const row = document.querySelector('main table tbody tr'); return row && row.textContent.includes('client.created') && row.textContent.includes('Pending') && row.textContent.includes('502') && row.textContent.includes('The endpoint rejected delivery.'); })()`, "failed attempt and recovery guidance not shown")
	if eval[bool](t, tab, `document.querySelector('main').textContent.includes('private receiver detail') || document.querySelector('main').textContent.includes('private status client')`) {
		t.Fatal("delivery history exposes private data")
	}
	expectAxeClean(t, tab)
	reject.Store(false)
	process()
	navigate(t, tab, deliveryPath)
	eventually(t, tab, `(() => { const row = document.querySelector('main table tbody tr'); return row && row.textContent.includes('Delivered') && row.textContent.includes('204') && !row.textContent.includes('The endpoint rejected delivery.'); })()`, "retry did not show delivered status")

	reject.Store(true)
	publish()
	for range jobs.MaxAttempts {
		process()
	}
	navigate(t, tab, deliveryPath)
	eventually(t, tab, `[...document.querySelectorAll('main table tbody tr')].some(row => row.textContent.includes('Failed') && row.textContent.includes('502') && row.textContent.includes('The endpoint rejected delivery.'))`, "exhausted delivery did not show failed status and guidance")
	run(t, tab, chromedp.Focus(`main a[href$="/settings/webhooks"]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `location.pathname.endsWith('/settings/webhooks') && !!document.querySelector('.webhook-card')`, "keyboard back link did not return to webhook settings")
}
