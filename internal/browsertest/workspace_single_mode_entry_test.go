//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
)

func TestSingleModeKeyboardEntryWithZeroAndOneMembership(t *testing.T) {
	isolateFixtures(t)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "entry.db")
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Member workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT 'no-memberships@example.com', password_hash, email_verified_at, created_at FROM users WHERE id = ?`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	var managedID identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Managed only workspace', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&managedID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, managedID, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.SetWorkspaceMode(config.WorkspaceModeSingle)
	server := httptest.NewServer(handler.Routes())
	defer server.Close()
	previousURL := baseURL
	baseURL = server.URL
	defer func() { baseURL = previousURL }()

	for _, width := range []int64{320, 1280} {
		t.Run(fmt.Sprintf("width-%d", width), func(t *testing.T) {
			ownerTab := newTab(t, width, 800, "")
			navigate(t, ownerTab, "/login")
			run(t, ownerTab, chromedp.SendKeys("#email", fixtureOwnerEmail), chromedp.SendKeys("#password", fixturePassword))
			grantKeyboardActivate(t, ownerTab, `button[type="submit"]`, kb.Enter)
			eventually(t, ownerTab, fmt.Sprintf(`location.pathname === %q`, "/workspaces/"+owner.WorkspaceID.String()), "one membership did not enter its workspace")
			waitVisible(t, ownerTab, "[data-workspace-home]")
			if eval[bool](t, ownerTab, `document.body.textContent.includes("Managed only workspace")`) {
				t.Fatal("management authority appeared as workspace membership")
			}
			expectNoOverflow(t, ownerTab, width)
			if status := navigateStatus(t, ownerTab, "/workspaces/"+managedID.String()); status != 404 {
				t.Fatalf("managed-only workspace access = %d, want 404", status)
			}

			emptyTab := newTab(t, width, 800, "")
			navigate(t, emptyTab, "/login")
			run(t, emptyTab, chromedp.SendKeys("#email", "no-memberships@example.com"), chromedp.SendKeys("#password", fixturePassword))
			grantKeyboardActivate(t, emptyTab, `button[type="submit"]`, kb.Enter)
			eventually(t, emptyTab, `location.pathname === "/" && document.body.textContent.includes("Ask a workspace owner to invite you.")`, "empty membership guidance was missing")
			if eval[bool](t, emptyTab, `document.body.textContent.includes("Managed only workspace") || !!document.querySelector('form[action="/workspaces"]')`) {
				t.Fatal("empty state exposed a managed workspace or creation")
			}
			expectNoOverflow(t, emptyTab, width)
			grantKeyboardActivate(t, emptyTab, `a[href="/recoverable-workspaces"]`, kb.Enter)
			eventually(t, emptyTab, `location.pathname === "/recoverable-workspaces"`, "keyboard could not open workspace recovery")
		})
	}
}
