//go:build browser

package browsertest

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestManagedFeatureJourney(t *testing.T) {
	isolateFixtures(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "features.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var child identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, child, owner.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, owner.WorkspaceID, now, `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	var grandchild identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Grandchild", now).Scan(&grandchild); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, grandchild, child, now, `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	cfg.Storage.LocalPath = t.TempDir()
	store, err := appfiles.NewStore(ctx, cfg.Storage, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	fileService := appfiles.NewService(db, cfg.Database.Driver, auth, store, cfg.Storage.MaxObjectBytes, cfg.Storage.MaxWorkspaceBytes, cfg.Storage.SignedURLTTL, "")
	childOwner, err := auth.Authorize(ctx, owner.UserID, child, "files:create")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fileService.Upload(ctx, childOwner, child, "retained.txt", strings.NewReader("retained content"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandlerWithServicesAndFiles(auth, nil, nil, cfg.HTTP, fileService, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()
	old := baseURL
	baseURL = server.URL
	defer func() { baseURL = old }()
	tab := newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/managed-workspaces/"+child.String()+"/grants")
	grantKeyboardActivate(t, tab, `a[href$="/features"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("Workspace: Child.")`, "direct target workspace missing")
	grantKeyboardActivate(t, tab, `button[value="restrict"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("Restricted by Manager")`, "restriction source missing")
	eventually(t, tab, `document.body.textContent.includes("Workspace: Child.")`, "target workspace missing after saving restriction")
	grantKeyboardActivate(t, tab, `form:has(input[value="files"]) button[value="restrict"]`, kb.Enter)
	eventually(t, tab, `document.querySelector('form:has(input[value="files"]) button[value="allow"]') !== null`, "file restriction not saved")
	if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("features overflow on mobile")
	}
	expectNoCriticalOrSeriousAxe(t, tab)
	run(t, tab, chromedp.Focus("h1"), chromedp.KeyEvent(kb.Tab))
	if eval[string](t, tab, `document.activeElement.tagName`) == "BODY" {
		t.Fatal("keyboard focus did not reach a control")
	}
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/managed-workspaces/"+grandchild.String()+"/features")
	eventually(t, tab, `document.body.textContent.includes("Workspace: Grandchild.")`, "indirect target workspace missing")
	if eval[bool](t, tab, `!!document.querySelector('button[value="allow"],button[value="restrict"]')`) {
		t.Fatal("indirect manager can edit restrictions")
	}
	navigate(t, tab, "/workspaces/"+child.String()+"/settings/managed-workspaces/"+grandchild.String()+"/features")
	eventually(t, tab, `document.body.textContent.includes("Workspace: Grandchild.")`, "child manager target workspace missing")
	eventually(t, tab, `document.body.textContent.includes("inherited, read-only")`, "inherited source not labeled read-only")
	grantKeyboardActivate(t, tab, `button[value="restrict"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("Restricted by Child")`, "direct restriction source missing")
	grantKeyboardActivate(t, tab, `button[value="allow"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("inherited, read-only") && !document.body.textContent.includes("Restricted by Child")`, "removing direct restriction removed inherited restriction")
	navigate(t, tab, "/workspaces/"+child.String()+"/settings/management/features")
	eventually(t, tab, `document.body.textContent.includes("Workspace: Child.")`, "owner target workspace missing")
	eventually(t, tab, `document.body.textContent.includes("Restricted by Manager")`, "owner did not see restriction source")
	if eval[bool](t, tab, `!!document.querySelector('button[value="allow"],button[value="restrict"]')`) {
		t.Fatal("owner can edit manager restriction")
	}
	grantKeyboardActivate(t, tab, `a[href$="/features/files"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("retained.txt")`, "retained file not listed")
	expectNoCriticalOrSeriousAxe(t, tab)
	downloads := t.TempDir()
	call(t, tab, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow, DownloadPath: downloads})
	grantKeyboardActivate(t, tab, `a[href*="export=1"]`, kb.Enter)
	deadline := time.Now().Add(actionWait)
	for {
		if content, err := os.ReadFile(filepath.Join(downloads, "retained.txt")); err == nil && string(content) == "retained content" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("owner export download did not arrive")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
