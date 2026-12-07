//go:build browser

package browsertest

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp/kb"
)

func TestClientCapacityRecoveryJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	fixture.testClientCapacityRecoveryJourney(t, config.SQLite)
}

func TestClientCapacityPostgresRecoveryJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	fixture.testClientCapacityRecoveryJourney(t, config.Postgres)
}

func (fixture *browserFixture) testClientCapacityRecoveryJourney(t *testing.T, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = driver
	cfg.HTTP.Secure = false
	var db *sql.DB
	if driver == config.Postgres {
		db = testdb.Postgres(t)
	} else {
		cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "clients.db")
		cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
		db, err = database.Open(ctx, cfg.Database)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := database.Migrate(ctx, db, driver); err != nil {
			t.Fatal(err)
		}
	}
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES ($1, 0)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(clients.NewService(db, driver, auth, 50), nil)
	server := httptest.NewServer(handler.Routes())
	defer server.Close()
	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/clients/new")
	fillByLabel(t, tab, "Display name", "Retained draft")
	grantKeyboardActivate(t, tab, `form.create button[type="submit"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes('shared client limit has been reached')`, "client capacity feedback missing")
	if !eval[bool](t, tab, `document.querySelector('#client-display-name').value === 'Retained draft'`) {
		t.Fatal("quota error discarded draft")
	}
	expectNoOverflow(t, tab, 320)
	expectNoCriticalOrSeriousAxe(t, tab)
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET client_limit = 1 WHERE workspace_id = $1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	grantKeyboardActivate(t, tab, `form.create button[type="submit"]`, kb.Enter)
	eventually(t, tab, `!location.pathname.endsWith('/clients/new')`, "client creation did not recover")
}
