//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func TestCurrencySettingsABAConflictPreservesDraft(t *testing.T) {
	fixture := newFixture(t)
	for _, noJS := range []bool{false, true} {
		name := "javascript"
		if noJS {
			name = "no-javascript"
		}
		t.Run(name, func(t *testing.T) {
			tab := fixture.newTab(t, 1280, 900, "")
			signIn(t, tab)
			workspace := openWorkspaceSettings(t, tab, "/settings/currencies")
			if noJS {
				call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
				navigate(t, tab, workspace+"/settings/currencies")
			}
			codes := eval[[]string](t, tab, `[...document.querySelector('#currency-choice').options].map(option => option.value).filter(Boolean).slice(0, 2)`)
			if len(codes) != 2 {
				t.Fatal("two unused currencies are required")
			}
			original := eval[string](t, tab, `JSON.stringify([...document.querySelectorAll('input[name^="remove_"]')].map(input => input.name).sort())`)
			defaultCode := eval[string](t, tab, `document.querySelector('input[name="default"]:checked').value`)
			run(t, tab, chromedp.SetValue("#currency-choice", codes[1]))

			other := fixture.newTab(t, 1280, 900, "")
			signIn(t, other)
			navigate(t, other, workspace+"/settings/currencies")
			run(t, other, chromedp.SetValue("#currency-choice", codes[0]), chromedp.Click(`.settings-page form[method="post"] button[type="submit"]`))
			eventually(t, other, fmt.Sprintf(`document.querySelector('input[name="remove_%s"]') !== null`, codes[0]), "other writer did not add the currency")
			click(t, other, `input[name="remove_`+codes[0]+`"]`)
			click(t, other, `.settings-page form[method="post"] button[type="submit"]`)
			eventually(t, other, fmt.Sprintf(`!document.querySelector('input[name="remove_%s"]')`, codes[0]), "other writer did not restore the currency settings")

			click(t, tab, `.settings-page form[method="post"] button[type="submit"]`)
			eventually(t, tab, fmt.Sprintf(`document.querySelector('[role="alert"]')?.textContent.includes('The reviewed settings') && document.querySelector('#currency-choice')?.value === %s && document.querySelector('input[name="default"]:checked')?.value === %s`, jsString(codes[1]), jsString(defaultCode)), "stale save did not report a conflict and preserve the draft")
			navigate(t, other, workspace+"/settings/currencies")
			if got := eval[string](t, other, `JSON.stringify([...document.querySelectorAll('input[name^="remove_"]')].map(input => input.name).sort())`); got != original {
				t.Fatalf("stale save changed currencies: got %s, want %s", got, original)
			}
			if got := eval[string](t, other, `document.querySelector('input[name="default"]:checked').value`); got != defaultCode {
				t.Fatalf("stale save changed default: got %s, want %s", got, defaultCode)
			}
		})
	}
}

func TestCurrencyWriteOnlyABAConflictWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "currencies.db")
	cfg.HTTP.Secure = false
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Currencies"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'currency-writer', 1, 'Currency writer', '[]', '[{"Permission":"currencies:update"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('currency-writer@example.com','now') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, principal, user, identity.Member, identity.AuditContext{}, "currency-writer"); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.SetCurrencyService(currency.NewService(db, auth))
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 1280, 900, "")
	call(t, tab, network.SetCookie, network.SetCookieParams{Name: "session", Value: session.Secret, URL: fixture.baseURL, Path: "/"})
	call(t, tab, network.SetCookie, network.SetCookieParams{Name: "csrf", Value: session.CSRFSecret, URL: fixture.baseURL, Path: "/"})
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/currencies")
	waitVisible(t, tab, "#currency-choice")
	if eval[bool](t, tab, `!!document.querySelector('input[name^="remove_"], input[name="snapshot"]')`) {
		t.Fatal("write-only form exposed existing currencies")
	}
	run(t, tab, chromedp.SetValue("#currency-choice", "GBP"))
	click(t, tab, `input[name="default"][value="__new"]`)
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES ($1, 'EUR', 2, FALSE)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspace_currencies WHERE workspace_id = $1 AND code = 'EUR'`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `.settings-page form[method="post"] button[type="submit"]`)
	eventually(t, tab, `document.querySelector('[role="alert"]')?.textContent.includes('The reviewed settings') && document.querySelector('#currency-choice')?.value === 'GBP' && document.querySelector('input[name="default"][value="__new"]')?.checked && !document.querySelector('input[name^="remove_"], input[name="snapshot"]')`, "write-only stale save did not preserve the private draft")
	current, err := currency.List(ctx, db, owner.WorkspaceID)
	if err != nil || len(current) != 1 || current[0] != (currency.Currency{Code: "USD", Decimals: 2, Default: true}) {
		t.Fatalf("stale write-only save changed currencies: %+v, %v", current, err)
	}
}
