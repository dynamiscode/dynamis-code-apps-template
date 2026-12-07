//go:build browser

package browsertest

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp/kb"
)

func TestManagedWorkspaceLimitsJourney(t *testing.T) {
	isolateFixtures(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "limits.db")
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
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit, membership_limit, retained_file_bytes_limit) VALUES (?, 3, 5, 1024)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	cfg.Storage.LocalPath = t.TempDir()
	store, err := appfiles.NewStore(ctx, cfg.Storage, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	files := appfiles.NewService(db, cfg.Database.Driver, auth, store, cfg.Storage.MaxObjectBytes, cfg.Storage.MaxWorkspaceBytes, cfg.Storage.SignedURLTTL, "")
	handler, err := web.NewHandlerWithServicesAndFiles(auth, nil, nil, cfg.HTTP, files, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()
	previousURL := baseURL
	baseURL = server.URL
	defer func() { baseURL = previousURL }()
	tab := newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	managerPath := "/workspaces/" + owner.WorkspaceID.String() + "/settings/managed-workspaces"
	navigate(t, tab, managerPath)
	fill(t, tab, "#managed-email", fixtureOwnerEmail)
	click(t, tab, `input[name="limits_exercise"]`)
	click(t, tab, `button[value="review"]`)
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, "#managed-invitation-link")
	link := eval[string](t, tab, `document.querySelector('#managed-invitation-link').value`)
	navigate(t, tab, link)
	fill(t, tab, "#managed-name", "Limited child")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `!location.pathname.startsWith('/managed-invitations')`, "acceptance did not navigate")
	navigate(t, tab, managerPath)
	click(t, tab, `a[href$="/grants"]`)
	click(t, tab, `a[href$="/limits"]`)
	waitVisible(t, tab, "#descendants")
	waitVisible(t, tab, "#retainedBytes")
	if !eval[bool](t, tab, `document.body.textContent.includes('Workspace: Limited child.')`) {
		t.Fatal("limits did not identify the managed workspace")
	}
	expectNoOverflow(t, tab, 320)
	expectNoCriticalOrSeriousAxe(t, tab)
	if !eval[bool](t, tab, `document.body.textContent.includes('Manager') && document.body.textContent.includes('Inherited limits and sources') && document.body.textContent.includes('3')`) {
		t.Fatal("inherited source and limit were not shown")
	}
	fill(t, tab, "#memberships", "-1")
	if eval[bool](t, tab, `document.querySelector('#memberships').checkValidity()`) {
		t.Fatal("negative membership limit was accepted")
	}
	fill(t, tab, "#memberships", "")
	fill(t, tab, "#descendants", "0")
	fill(t, tab, "#retainedBytes", "512")
	if !eval[bool](t, tab, `(() => { const e = new Event("beforeunload", {cancelable: true}); window.dispatchEvent(e); return e.defaultPrevented })()`) {
		t.Fatal("unsaved limits did not warn")
	}
	grantKeyboardActivate(t, tab, `button[value="review"]`, kb.Enter)
	waitVisible(t, tab, `button[value="save"]`)
	if !eval[bool](t, tab, `document.body.textContent.includes('existing resources remain')`) {
		t.Fatal("missing over-limit warning")
	}
	grantKeyboardActivate(t, tab, `button[value="save"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes('Limits saved.')`, "limits were not saved")
	if !eval[bool](t, tab, `document.querySelector('#descendants').value === '0' && document.querySelector('#memberships').value === '' && document.querySelector('#retainedBytes').value === '512'`) {
		t.Fatal("zero, unlimited, and retained-byte values were not preserved")
	}
	fill(t, tab, "#memberships", "2")
	if _, err := db.Exec(`UPDATE managed_workspace_relationships SET grants = '{}' WHERE managing_workspace_id = ?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	grantKeyboardActivate(t, tab, `button[value="review"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes('management authority may have changed')`, "authority change was not explained")
	if !eval[bool](t, tab, `document.querySelector('#memberships').value === '2'`) {
		t.Fatal("authority change discarded entered limit")
	}
}
