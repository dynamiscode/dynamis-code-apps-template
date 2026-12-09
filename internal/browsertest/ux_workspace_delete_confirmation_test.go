//go:build browser

package browsertest

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestWorkspaceDeletionKeyboardCancellationAndServerConfirmation(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := t.Context()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "workspace-deletion.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Deletion confirmation workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var manager identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('Deletion manager', 'now') RETURNING id`).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, 'now')`, owner.WorkspaceID, manager); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/deletion"
	navigate(t, tab, path)
	waitVisible(t, tab, "#deletion-preview")
	const checkbox = `input[name="confirm"]`
	run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
	if !eval[bool](t, tab, `document.querySelector('input[name="confirm"]').checked`) {
		t.Fatal("keyboard did not select workspace deletion confirmation")
	}
	run(t, tab, chromedp.KeyEvent(" "), chromedp.Focus(`button[value="delete"]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `!document.querySelector('input[name="confirm"]').checked && !document.querySelector('input[name="confirm"]').validity.valid`, "keyboard cancellation did not prevent workspace deletion")

	csrf := inputValue(t, tab, `form[data-unsaved-warning] input[name="csrf"]`)
	token := inputValue(t, tab, `input[name="consequence_token"]`)
	for _, action := range []string{"delete", "schedule"} {
		response := eval[string](t, tab, fmt.Sprintf(`(async () => {
			const body = new URLSearchParams({csrf: %s, consequence_token: %s, action: %s, date: "2100-01-01T00:00"});
			const response = await fetch(%s, {method: "POST", body, redirect: "manual", credentials: "same-origin"});
			return response.status + ":" + await response.text();
		})()`, jsString(csrf), jsString(token), jsString(action), jsString(path)), awaitPromise)
		if !strings.HasPrefix(response, "200:") || !strings.Contains(response, "Check the confirmation") {
			t.Fatalf("%s without confirmation was not rejected", action)
		}
	}
	navigate(t, tab, path)
	eventually(t, tab, `document.querySelector('#deletion-preview')?.textContent.includes('Deletion confirmation workspace') && !document.querySelector('button[value="cancel"]')`, "unconfirmed deletion removed or scheduled the workspace")
}
