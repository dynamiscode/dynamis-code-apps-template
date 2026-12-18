//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRSupplierReadOnlyAndDenied(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "generated-finance", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	defer db.Close()
	_, err = db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"suppliers:read"}]' WHERE workspace_id = ? AND id = 'browser-member'`, workspace)
	must(t, err)
	var supplier int64
	must(t, db.QueryRow(`INSERT INTO suppliers (workspace_id, name, email) VALUES (?, 'Read-only supplier', 'supplier@example.com') RETURNING id`, workspace).Scan(&supplier))
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var denied int64
	must(t, db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT 'supplier-denied@example.com', password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, now, fixtureOwnerEmail).Scan(&denied))
	_, err = db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, workspace, denied, now)
	must(t, err)
	_, err = db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'supplier-denied', 1, 'Denied', '[]', '[{"Permission":"workspace:read"}]')`, workspace)
	must(t, err)
	_, err = db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'supplier-denied' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, denied)
	must(t, err)
	signIn := func(tab playwright.Page, email string) {
		navigate(t, tab, origin+"/login")
		waitVisible(t, tab, "#email")
		fill(t, tab, "#email", email)
		fill(t, tab, "#password", fixturePassword)
		click(t, tab, `form:has(#email) button[type="submit"]`)
		eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
	}
	list := fmt.Sprintf("%s/workspaces/%d/finance/suppliers", origin, workspace)
	detail := list + "/" + finance.SupplierID(supplier).String()
	t.Run("read-only-mobile-no-javascript", func(t *testing.T) {
		tab := fixture.newTab(t, 390, 844, "")
		disableJS(t, tab)
		signIn(tab, fixtureMemberEmail)
		navigate(t, tab, list)
		waitVisible(t, tab, `a[href="`+detail[len(origin):]+`"]`)
		if n, err := tab.Locator(`a:has-text("Create supplier")`).Count(); err != nil || n != 0 {
			t.Fatalf("create control visible: %d %v", n, err)
		}
		click(t, tab, `a:has-text("Read-only supplier")`)
		waitVisible(t, tab, `h1`)
		if n, err := tab.Locator(`form`).Count(); err != nil || n != 0 {
			t.Fatalf("mutation forms present: %d %v", n, err)
		}
		if text, err := tab.Locator("body").InnerText(); err != nil || !strings.Contains(text, "supplier@example.com") {
			t.Fatalf("detail not visible: %q %v", text, err)
		}
		navigate(t, tab, list+"/new")
		if text, err := tab.Locator("body").InnerText(); err != nil || !strings.Contains(text, "do not have permission") {
			t.Fatalf("creation not denied: %q %v", text, err)
		}
	})
	t.Run("denied-desktop", func(t *testing.T) {
		tab := fixture.newTab(t, 1280, 900, "")
		disableJS(t, tab)
		signIn(tab, "supplier-denied@example.com")
		for _, path := range []string{list, detail, list + "/new"} {
			navigate(t, tab, path)
			if text, err := tab.Locator("body").InnerText(); err != nil || strings.Contains(text, "Read-only supplier") || strings.Contains(text, "supplier@example.com") {
				t.Fatalf("denied page leaked supplier data: %q %v", text, err)
			}
			if n, err := tab.Locator(`form`).Count(); err != nil || n != 0 {
				t.Fatalf("denied page exposed a form: %d %v", n, err)
			}
		}
	})
}
