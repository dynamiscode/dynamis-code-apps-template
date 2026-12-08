//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

func TestMemberFilteredHistoryProtectsPendingRoleAndPermissions(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "members.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Member history"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'reader',1,'Reader','[]','[{"Permission":"members:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var target, reader identity.UserID
	for _, item := range []struct {
		email string
		user  *identity.UserID
	}{{"state-target@example.com", &target}, {"state-reader@example.com", &reader}} {
		if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES (?,?) RETURNING id`, item.email, now).Scan(item.user); err != nil {
			t.Fatal(err)
		}
		if err := auth.AddMember(ctx, actor, *item.user, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID("reader")); err != nil {
			t.Fatal(err)
		}
	}
	var targetMember identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, target).Scan(&targetMember); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, reader, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/members"

	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, path)
	fill(t, tab, "#list-search", "state-")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'state-' && document.querySelector('.list-view-table tbody')?.textContent.includes('state-target@example.com') && !document.querySelector('.list-view-table tbody')?.textContent.includes('playwright')`, "member search did not filter results")
	roleID := "role-" + targetMember.String() + "-table"
	click(t, tab, fmt.Sprintf(`tr:has(#%s) details > summary`, roleID))
	selectByLabelID(t, tab, roleID, "admin")
	eventually(t, tab, fmt.Sprintf(`document.getElementById(%s)?.value === 'admin'`, jsString(roleID)), "role selection was not changed")

	decisions := make(chan bool, 2)
	dialogs := make(chan struct{}, 2)
	if err := chromedp.Listen(tab, func(event any) {
		if _, ok := event.(*page.EventJavascriptDialogOpening); !ok {
			return
		}
		go func() {
			accept := <-decisions
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: accept})
			})
			dialogs <- struct{}{}
		}()
	}); err != nil {
		t.Fatal(err)
	}
	chooseSize := func(accept bool) {
		t.Helper()
		if !eval[bool](t, tab, `document.querySelector('.list-page-size')?.open`) {
			click(t, tab, `.list-page-size summary`)
		}
		decisions <- accept
		click(t, tab, `.list-page-size a[href*="limit=10"]`)
		select {
		case <-dialogs:
		case <-time.After(actionWait):
			t.Fatal("changing page size did not warn about the pending role")
		}
	}
	chooseSize(false)
	if !eval[bool](t, tab, fmt.Sprintf(`document.getElementById(%s)?.value === 'admin' && new URLSearchParams(location.search).get('q') === 'state-' && !new URLSearchParams(location.search).has('limit')`, jsString(roleID))) {
		t.Fatal("canceling page-size change lost the role draft or changed the list address")
	}
	chooseSize(true)
	assertState := func(limit bool) {
		t.Helper()
		eventually(t, tab, fmt.Sprintf(`(() => {
			const query = new URLSearchParams(location.search);
			const rows = document.querySelector('.list-view-table tbody')?.textContent || '';
			return query.get('q') === 'state-' && (query.get('limit') === '10') === %t &&
				document.querySelector('#list-search')?.value === 'state-' && rows.includes('state-target@example.com') && rows.includes('state-reader@example.com');
		})()`, limit), "history did not restore the filtered member list and page size")
	}
	assertState(true)
	eval[any](t, tab, `history.back()`)
	assertState(false)
	eval[any](t, tab, `history.forward()`)
	assertState(true)
	if eval[string](t, tab, fmt.Sprintf(`document.getElementById(%s)?.value`, jsString(roleID))) != "member" {
		t.Fatal("discarded role selection was saved")
	}

	readerTab := fixture.newTab(t, 1280, 900, "")
	call(t, readerTab, network.SetCookie, network.SetCookieParams{Name: "session", Value: session.Secret, URL: fixture.baseURL, Path: "/"})
	call(t, readerTab, network.SetCookie, network.SetCookieParams{Name: "csrf", Value: session.CSRFSecret, URL: fixture.baseURL, Path: "/"})
	sharedURL := eval[string](t, tab, `location.pathname + location.search`)
	navigate(t, readerTab, sharedURL)
	eventually(t, readerTab, `document.querySelector('.list-view-table tbody')?.textContent.includes('state-target@example.com') && new URLSearchParams(location.search).get('limit') === '10'`, "reader could not open the filtered list")
	if eval[bool](t, readerTab, `!!document.querySelector('form[data-webmcp-actions="member-role-update"], form[data-webmcp-actions="member-remove"]')`) {
		t.Fatal("read-only member saw member mutation controls")
	}
	csrf := inputValue(t, readerTab, `form.list-view-column input[name=csrf]`)
	if status := postStatus(t, readerTab, path, map[string]string{"csrf": csrf, "member_id": targetMember.String(), "action": "role", "role": "admin", "confirm_role": "yes"}); status != 403 {
		t.Fatalf("read-only role change status %d, want 403", status)
	}
}
