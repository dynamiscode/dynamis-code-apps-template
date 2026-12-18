//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRReceivableNativeJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated-finance"} {
		t.Run(app, func(t *testing.T) {
			_, caFile := workspaceSMTP(t)
			var dropCorrection atomic.Bool
			origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile, func(backend string) string {
				target, err := url.Parse(backend)
				if err != nil {
					t.Fatal(err)
				}
				proxy := httputil.NewSingleHostReverseProxy(target)
				proxy.ModifyResponse = func(response *http.Response) error {
					if response.Request.Method == http.MethodPost && strings.Contains(response.Request.URL.Path, "/finance/receivables/") && response.StatusCode == http.StatusOK && dropCorrection.CompareAndSwap(true, false) {
						return io.ErrUnexpectedEOF
					}
					return nil
				}
				server := httptest.NewServer(proxy)
				t.Cleanup(server.Close)
				return server.URL
			})
			db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			var client int64
			if err := db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Receivable client', 1, ?, ?) RETURNING id`, workspace, now, now).Scan(&client); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"finance_accounts:read"},{"Permission":"clients:read"},{"Permission":"engagements:read"},{"Permission":"currencies:read"}]`, workspace); err != nil {
				t.Fatal(err)
			}
			db.Close()
			tab := fixture.newTab(t, 320, 800, "")
			navigate(t, tab, origin+"/login")
			waitVisible(t, tab, "#email")
			fill(t, tab, "#email", fixtureOwnerEmail)
			fill(t, tab, "#password", fixturePassword)
			click(t, tab, `form:has(#email) button[type="submit"]`)
			eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
			disableJS(t, tab)
			if _, err := tab.Goto(fmt.Sprintf("%s/workspaces/%d/finance/receivables/new?clientId=%d", origin, workspace, client), playwright.PageGotoOptions{Timeout: playwright.Float(60000)}); err != nil {
				t.Fatal(err)
			}
			must(t, tab.Locator("#client").Focus())
			must(t, tab.Keyboard().Press("Tab"))
			if !eval[bool](t, tab, `document.activeElement?.id === 'engagement'`) {
				t.Fatal("Tab did not move from client to engagement")
			}
			must(t, tab.Keyboard().Press("Tab"))
			if !eval[bool](t, tab, `document.activeElement?.id === 'amount'`) {
				t.Fatal("Tab did not move from engagement to amount")
			}
			fill(t, tab, "#amount", "12.34")
			fill(t, tab, "#currency", "USD")
			fill(t, tab, "#issue", "2026-01-01")
			fill(t, tab, "#due", "2025-12-31")
			fill(t, tab, "#reason", "Historical agreement")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Check the client') && document.querySelector('input[name="amount"]').value === '12.34'`, "invalid draft was not retained")
			fill(t, tab, `input[name="dueOn"]`, "2026-01-02")
			click(t, tab, `button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Receivable saved.') && document.body.textContent.includes('12.34')`, "receivable was not created")
			detailURL := tab.URL()
			detailPath := eval[string](t, tab, `location.pathname`)
			fill(t, tab, "#amount", "90071992547409.93")
			fill(t, tab, "#reason", "Large correction")
			click(t, tab, `form:has(input[name="revision"]) button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('Proposed correction')`, "correction review missing")
			operationKey := eval[string](t, tab, `document.querySelector('input[name="operationKey"]').value`)
			dropCorrection.Store(true)
			click(t, tab, `form button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('The result is unknown')`, "lost response did not retain a retry")
			if eval[string](t, tab, `document.querySelector('input[name="operationKey"]').value`) != operationKey {
				t.Fatal("retry changed the operation key")
			}
			click(t, tab, `form button[type="submit"]`)
			eventually(t, tab, `document.body.textContent.includes('9007199254740993') && document.body.textContent.includes('Receivable saved.')`, "retry or exact revision amount missing")
			if eval[string](t, tab, `location.pathname`) != detailPath {
				t.Fatal("retry returned a different receivable")
			}
			if eval[bool](t, tab, `Array.from(document.querySelectorAll('section ul li')).filter(item => item.textContent.includes('Large correction')).length !== 1`) {
				t.Fatal("correction retry created duplicate history")
			}
			navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/finance/receivables?asOf=2026-01-03&clientId=%d", origin, workspace, client))
			eventually(t, tab, `document.body.textContent.includes('Overdue') && document.body.textContent.includes('2026-01-03')`, "overdue status or as-of date missing")
			if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
				t.Fatal("receivable list overflows at 320px")
			}

			reader := fixture.newTab(t, 320, 800, "")
			navigate(t, reader, origin+"/login")
			waitVisible(t, reader, "#email")
			fill(t, reader, "#email", fixtureMemberEmail)
			fill(t, reader, "#password", fixturePassword)
			click(t, reader, `form:has(#email) button[type="submit"]`)
			eventually(t, reader, `location.pathname !== '/login'`, "reader sign-in failed")
			disableJS(t, reader)
			navigate(t, reader, detailURL)
			eventually(t, reader, `document.body.textContent.includes('9007199254740993')`, "reader could not view exact revision amount")
			if eval[bool](t, reader, `!!document.querySelector('form input[name="revision"]')`) {
				t.Fatal("reader can see the correction form")
			}
			navigate(t, reader, fmt.Sprintf("%s/workspaces/%d/finance/receivables/new", origin, workspace))
			eventually(t, reader, `document.body.textContent.includes('do not have permission to create')`, "reader was not denied creation")
			if eval[bool](t, reader, `!!document.querySelector('input[name="amount"]')`) {
				t.Fatal("reader can see the create form")
			}
			db, err = database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'browser-member'`, `[{"Permission":"workspace:read"},{"Permission":"finance_accounts:create"}]`, workspace); err != nil {
				t.Fatal(err)
			}
			db.Close()
			navigate(t, reader, fmt.Sprintf("%s/workspaces/%d/finance/receivables/new", origin, workspace))
			eventually(t, reader, `document.body.textContent.includes('do not have permission to create')`, "create-only member was offered creation")
			if eval[bool](t, reader, `!!document.querySelector('input[name="amount"], aside a[href$="/finance/receivables"]')`) {
				t.Fatal("create-only member can see receivable creation or navigation")
			}
		})
	}
}
