//go:build browser

package browsertest

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func catalogActionFixture(t *testing.T) (context.Context, string, *catalog.Service, *identity.Service, *sql.DB, identity.Principal, identity.WorkspaceID, catalog.Entry) {
	fixture := newFixture(t, fixtureNone)
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "catalog-actions.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Catalog actions"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "catalog_entries:create")
	if err != nil {
		t.Fatal(err)
	}
	service := catalog.NewService(db, auth, nil)
	entry, err := service.Create(ctx, actor, owner.WorkspaceID, "Original entry", nil, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableCatalog(service)
	handler.SetCurrencyService(currency.NewService(db, auth))
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/catalog?entry=" + entry.ID.String()
	return tab, path, service, auth, db, actor, owner.WorkspaceID, entry
}

func TestUXCatalogInlineKeyboardAndConflictRecovery(t *testing.T) {
	tab, path, service, _, _, actor, workspace, entry := catalogActionFixture(t)
	navigate(t, tab, path)
	summary := `details:has(#catalog-inline-name) > summary`
	run(t, tab, chromedp.Focus(summary), chromedp.KeyEvent(kb.Enter))
	expectFocused(t, tab, "#catalog-inline-name")
	press(t, tab, kb.Escape)
	expectFocused(t, tab, summary)
	if eval[bool](t, tab, `document.querySelector('details:has(#catalog-inline-name)').open`) {
		t.Fatal("Escape did not cancel the catalog name editor")
	}

	run(t, tab, chromedp.KeyEvent(kb.Enter))
	expectFocused(t, tab, "#catalog-inline-name")
	fill(t, tab, "#catalog-inline-name", "Recovered draft")
	if got := inputValue(t, tab, "#catalog-inline-name"); got != "Recovered draft" {
		t.Fatalf("catalog draft before conflict = %q, want %q", got, "Recovered draft")
	}
	if err := service.Update(context.Background(), actor, workspace, entry.ID, "Changed elsewhere", nil, entry.Revision); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `details:has(#catalog-inline-name) button[type=submit]`)
	eventually(t, tab, `document.querySelector('#catalog-inline-name')?.value === 'Recovered draft' && document.querySelector('#catalog-inline-name-error[role=alert]') && document.body.textContent.includes('Changed elsewhere')`, "conflict did not retain the draft and show the current name")
	click(t, tab, `details:has(#catalog-inline-name) button[type=submit]`)
	eventually(t, tab, `document.querySelector('details:has(#catalog-inline-name) > summary')?.textContent.includes('Recovered draft') && !document.querySelector('#catalog-inline-name-error')`, "retry did not save the recovered draft")
	navigate(t, tab, path)
	eventually(t, tab, `document.querySelector('details:has(#catalog-inline-name) > summary')?.textContent.includes('Recovered draft')`, "recovered draft did not persist")
}

func TestUXCatalogStaleArchiveAndDelete(t *testing.T) {
	for _, action := range []string{"archive", "delete"} {
		t.Run(action, func(t *testing.T) {
			tab, path, service, _, _, actor, workspace, entry := catalogActionFixture(t)
			navigate(t, tab, path)
			form := `form[action$="/catalog/` + entry.ID.String() + `/` + action + `"]`
			if action == "delete" {
				click(t, tab, `details:has(> details > `+form+`) > summary`)
			}
			click(t, tab, `details:has(> `+form+`) > summary`)
			if err := service.Delete(context.Background(), actor, workspace, entry.ID); err != nil {
				t.Fatal(err)
			}
			click(t, tab, form+` button[type=submit]`)
			eventually(t, tab, `location.pathname.endsWith('/`+action+`') && document.body.textContent.includes('Not Found')`, "stale action did not report the missing entry")
		})
	}
}

func TestUXCatalogActionsDeniedAfterPermissionLoss(t *testing.T) {
	for _, action := range []string{"field", "archive", "delete"} {
		t.Run(action, func(t *testing.T) {
			ownerTab, path, _, auth, db, actor, workspace, entry := catalogActionFixture(t)
			fixture := ownerTab.Value(fixtureContextKey{}).(*browserFixture)
			ctx := context.Background()
			change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
				Name: "Catalog editor",
				Grants: []identity.RoleGrant{
					{Permission: identity.WorkspaceRead},
					{Permission: "catalog_entries:read"},
					{Permission: "catalog_entries:update"},
					{Permission: "catalog_entries:archive"},
					{Permission: "catalog_entries:delete"},
				},
			}}
			preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
			if err != nil {
				t.Fatal(err)
			}
			if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			roles, err := auth.ListWorkspaceRoles(ctx, actor)
			if err != nil || len(roles) != 1 {
				t.Fatalf("catalog role: %v, %v", roles, err)
			}
			var user identity.UserID
			now := time.Now().UTC().Format(time.RFC3339Nano)
			if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at, email_verified_at) SELECT ?, password_hash, ?, ? FROM users WHERE id = ? RETURNING id`, "catalog-editor@example.com", now, now, actor.UserID).Scan(&user); err != nil {
				t.Fatal(err)
			}
			if err := auth.AddMember(ctx, actor, user, identity.Member, identity.AuditContext{}, roles[0].ID); err != nil {
				t.Fatal(err)
			}
			var member identity.MemberID
			if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, user).Scan(&member); err != nil {
				t.Fatal(err)
			}
			tab := fixture.newTab(t, 320, 800, "")
			signInAs(t, tab, "catalog-editor@example.com", fixturePassword)
			navigate(t, tab, path)
			form := `form[action$="/catalog/` + entry.ID.String() + `/` + action + `"]`
			if action == "field" {
				click(t, tab, `details:has(#catalog-inline-name) > summary`)
				fill(t, tab, "#catalog-inline-name", "Denied draft")
			} else {
				if action == "delete" {
					click(t, tab, `details:has(> details > `+form+`) > summary`)
				}
				click(t, tab, `details:has(> `+form+`) > summary`)
			}
			if err := auth.SetMemberWorkspaceRoles(ctx, actor, member, nil, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			if action == "field" {
				click(t, tab, `details:has(#catalog-inline-name) button[type=submit]`)
			} else {
				click(t, tab, form+` button[type=submit]`)
			}
			eventually(t, tab, `document.body.textContent.includes('Forbidden') && !document.body.textContent.includes('Denied draft')`, "revoked action did not show a safe denial")
			navigate(t, ownerTab, path)
			eventually(t, ownerTab, `document.querySelector('details:has(#catalog-inline-name) > summary')?.textContent.includes('Original entry') && !!document.querySelector('form[action$="/archive"]')`, "denied action changed the catalog entry")
		})
	}
}
