//go:build browser

package browsertest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

type interruptedExportBody struct {
	io.ReadCloser
	remaining int64
}

func (b *interruptedExportBody) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		return 0, errors.New("fixture interrupted export")
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.ReadCloser.Read(p)
	b.remaining -= int64(n)
	return n, err
}

func TestExportInterruptedDownloadRetry(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "export.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	cfg.Storage.LocalPath = t.TempDir()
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := appfiles.NewStore(ctx, cfg.Storage, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	files := appfiles.NewService(db, cfg.Database.Driver, auth, store, cfg.Storage.MaxObjectBytes, cfg.Storage.MaxWorkspaceBytes, cfg.Storage.SignedURLTTL, "")
	principal, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "files:create")
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("export content\n", 4096)
	if _, err := files.Upload(ctx, principal, owner.WorkspaceID, "export-retry.txt", strings.NewReader(content), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(db, cfg.Database.Driver, auth, 10000, 10<<20, nil)
	handler, err := web.NewHandlerWithServicesAndFiles(auth, exporter, nil, cfg.HTTP, files, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(handler.Routes())
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.FlushInterval = -1
	var interrupt atomic.Bool
	interrupt.Store(true)
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.URL.Query().Get("export") == "1" {
			t.Logf("export response: status=%d range=%q content-length=%d", response.StatusCode, response.Request.Header.Get("Range"), response.ContentLength)
		}
		if interrupt.Load() && response.StatusCode == http.StatusOK {
			switch {
			case response.Request.URL.Query().Get("export") == "1":
				response.Body = &interruptedExportBody{ReadCloser: response.Body, remaining: 4096}
			case strings.HasSuffix(response.Request.URL.Path, "/settings/export/download"):
				response.Body = &interruptedExportBody{ReadCloser: response.Body, remaining: 128}
			}
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 1024, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/management/features/files")
	waitVisible(t, tab, `a[href*="export=1"]`)
	downloads := t.TempDir()
	events := make(chan *browser.EventDownloadProgress, 128)
	if err := chromedp.Listen(tab, func(event any) {
		if progress, ok := event.(*browser.EventDownloadProgress); ok {
			select {
			case events <- progress:
			default:
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	enabled := true
	call(t, tab, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow, DownloadPath: downloads, EventsEnabled: &enabled})
	grantKeyboardActivate(t, tab, `a[href*="export=1"]`, kb.Enter)
	var received float64
	var observed []string
	waitDownload := func(state browser.DownloadProgressState) *browser.EventDownloadProgress {
		t.Helper()
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for {
			select {
			case event := <-events:
				observed = append(observed, fmt.Sprintf("%s:%.0f/%.0f", event.State, event.ReceivedBytes, event.TotalBytes))
				if event.ReceivedBytes > received {
					received = event.ReceivedBytes
				}
				if event.State == state {
					return event
				}
			case <-timer.C:
				t.Fatalf("download did not reach %s; progress events: %v", state, observed)
			}
		}
	}
	waitDownload(browser.DownloadProgressStateCanceled)
	if received <= 0 || received >= float64(len(content)) {
		t.Errorf("interrupted download received %v bytes, expected a partial transfer", received)
	}
	if _, err := os.Stat(filepath.Join(downloads, "export-retry.txt")); !os.IsNotExist(err) {
		t.Errorf("interrupted export left a completed file: %v", err)
	}
	interrupt.Store(false)
	grantKeyboardActivate(t, tab, `a[href*="export=1"]`, kb.Enter)
	waitDownload(browser.DownloadProgressStateCompleted)
	data, err := os.ReadFile(filepath.Join(downloads, "export-retry.txt"))
	if err != nil || string(data) != content {
		t.Errorf("retried export differs from original: %v", err)
	}

	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/export")
	waitVisible(t, tab, `a[href$="/settings/export/download"]`)
	interrupt.Store(true)
	received = 0
	observed = nil
	grantKeyboardActivate(t, tab, `a[href$="/settings/export/download"]`, kb.Enter)
	workspaceDownload := waitDownload(browser.DownloadProgressStateCanceled)
	if received <= 0 || (workspaceDownload.TotalBytes > 0 && received >= workspaceDownload.TotalBytes) {
		t.Errorf("interrupted workspace export received %v of %v bytes", received, workspaceDownload.TotalBytes)
	}
	if _, err := os.Stat(filepath.Join(downloads, "workspace-export.json")); !os.IsNotExist(err) {
		t.Errorf("interrupted workspace export left a completed file: %v", err)
	}
	interrupt.Store(false)
	grantKeyboardActivate(t, tab, `a[href$="/settings/export/download"]`, kb.Enter)
	waitDownload(browser.DownloadProgressStateCompleted)
	workspaceData, err := os.ReadFile(filepath.Join(downloads, "workspace-export.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exported portability.Export
	if err := json.Unmarshal(workspaceData, &exported); err != nil {
		t.Fatalf("retried workspace export is not valid JSON: %v", err)
	}
	if exported.FormatVersion != portability.FormatVersion || exported.Workspace.ID != owner.WorkspaceID.String() {
		t.Errorf("retried workspace export has wrong workspace or format")
	}
}
