//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
)

func TestManagedFeatureStaleABARecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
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
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, owner.WorkspaceID, now, `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/managed-workspaces/" + child.String() + "/features"
	const featureForm = `form:has(input[name="feature"][value="clients"])`

	for _, tc := range []struct {
		name string
		noJS bool
	}{{"javascript", false}, {"no_javascript", true}} {
		t.Run(tc.name, func(t *testing.T) {
			if err := auth.SetManagedFeatureRestriction(ctx, manager, child, "clients", false, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			tab := fixture.newTab(t, 1280, 900, "")
			signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
			if tc.noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
			}
			navigate(t, tab, path)
			waitVisible(t, tab, featureForm+` button[value="restrict"]`)

			for _, restricted := range []bool{true, false} {
				if err := auth.SetManagedFeatureRestriction(ctx, manager, child, "clients", restricted, identity.AuditContext{}); err != nil {
					t.Fatal(err)
				}
			}
			click(t, tab, featureForm+` button[value="restrict"]`)
			eventually(t, tab, `document.body.textContent.includes("The reviewed settings or your authority changed.") && document.querySelector('`+featureForm+` button[value="restrict"]') !== null`, "stale restriction did not show the current available state")
			available, err := auth.FeatureAvailable(ctx, child, "clients")
			if err != nil || !available {
				t.Fatalf("stale restriction changed availability: available=%v err=%v", available, err)
			}

			click(t, tab, featureForm+` button[value="restrict"]`)
			eventually(t, tab, `document.body.textContent.includes("Feature restriction updated.") && document.querySelector('`+featureForm+` button[value="allow"]') !== null`, "retry did not save the restriction")
		})
	}
}
