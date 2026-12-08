//go:build browser

package browsertest

import (
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestWorkspaceRoleDeletionKeyboardCancellationAndServerConfirmation(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := t.Context()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "role-confirm.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Role confirmation"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'confirmation-role', 1, 'Confirmation role', '[]', '[]')`, owner.WorkspaceID); err != nil {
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
	roles := "/workspaces/" + owner.WorkspaceID.String() + "/settings/roles"
	path := roles + "/confirmation-role"
	navigate(t, tab, path)
	const deleteButton = `form input[name="kind"][value="delete"] + p + button`
	run(t, tab, chromedp.Focus(deleteButton), chromedp.KeyEvent(kb.Enter))
	const form = `form[data-dirty-track]`
	const checkbox = form + ` input[name="confirm"]`
	waitVisible(t, tab, checkbox)
	run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
	if !eval[bool](t, tab, `document.querySelector('`+checkbox+`').checked`) {
		t.Fatal("keyboard did not select role deletion confirmation")
	}
	run(t, tab, chromedp.KeyEvent(" "), chromedp.Focus(form+` button[value="apply"]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `!document.querySelector('`+checkbox+`').checked && !document.querySelector('`+checkbox+`').validity.valid`, "keyboard cancellation did not prevent role deletion")
	csrf := inputValue(t, tab, form+` input[name="csrf"]`)
	version := inputValue(t, tab, form+` input[name="version"]`)
	token := inputValue(t, tab, form+` input[name="preview_token"]`)
	if status := postStatus(t, tab, path, map[string]string{"csrf": csrf, "kind": "delete", "role_id": "confirmation-role", "version": version, "preview_token": token, "action": "apply"}); status != 200 {
		t.Fatalf("unconfirmed role deletion status = %d, want 200", status)
	}
	check := fixture.newTab(t, 320, 800, "")
	signInAs(t, check, fixtureOwnerEmail, fixturePassword)
	navigate(t, check, roles)
	eventually(t, check, `document.querySelector('a[href="`+path+`"]')?.textContent.includes('Confirmation role')`, "canceled or unconfirmed deletion removed the role")
}
