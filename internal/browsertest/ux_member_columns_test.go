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
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestMemberColumnsAndSavedViewProtectRoleDraft(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "member-columns.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Member columns"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'column-reader',1,'Column reader','[]','[]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES (?,?) RETURNING id`, "column-target@example.com", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, actor, user, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID("column-reader")); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, user).Scan(&member); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableListPreferences(listprefs.NewService(db, config.SQLite, auth))
	handler.EnableListViews(listviews.NewService(db, config.SQLite, auth))
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/members")
	fill(t, tab, "#list-search", "column-target")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'column-target' && document.querySelector('.list-view-table tbody')?.textContent.includes('column-target@example.com')`, "member search did not filter results")
	grantKeyboardActivate(t, tab, "#list-view-menu > summary", kb.Enter)
	if !eval[bool](t, tab, `document.querySelector('.list-views-save').open`) {
		grantKeyboardActivate(t, tab, ".list-views-save > summary", kb.Enter)
	}
	fill(t, tab, "#list-view-save-name", "Member baseline")
	grantKeyboardActivate(t, tab, `.list-views-save button[type="submit"]`, kb.Enter)
	eventually(t, tab, `document.querySelector('#list-view-menu')?.textContent.includes('Member baseline')`, "member view was not saved")
	fill(t, tab, "#list-search", "column-target")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'column-target' && document.querySelector('.list-view-table tbody')?.textContent.includes('column-target@example.com')`, "member search was not restored after saving the view")
	grantKeyboardActivate(t, tab, ".list-page-size summary", kb.Enter)
	grantKeyboardActivate(t, tab, `.list-page-size a[href*="limit=10"]`, kb.Enter)
	eventually(t, tab, `new URLSearchParams(location.search).get('limit') === '10' && document.querySelector('.list-view-table tbody')?.textContent.includes('column-target@example.com')`, "page size did not update the filtered member list")

	roleID := "role-" + member.String() + "-table"
	role := fmt.Sprintf(`document.getElementById(%s)`, jsString(roleID))
	makeDraft := func() {
		t.Helper()
		click(t, tab, fmt.Sprintf(`tr:has(#%s) details > summary`, roleID))
		selectByLabelID(t, tab, roleID, "admin")
		eventually(t, tab, role+`?.value === 'admin' && `+role+`.form.dataset.dirty === 'true'`, "role draft was not tracked")
	}
	decisions := make(chan bool, 4)
	dialogs := make(chan error, 4)
	if err := chromedp.Listen(tab, func(event any) {
		dialog, ok := event.(*page.EventJavascriptDialogOpening)
		if !ok {
			return
		}
		go func() {
			var accept bool
			var unexpected error
			select {
			case accept = <-decisions:
			default:
				unexpected = fmt.Errorf("unexpected %s dialog", dialog.Type)
			}
			ctx, cancel := context.WithTimeout(tab, actionWait)
			defer cancel()
			_, err := chromedp.Run[cdp.Empty](ctx, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: accept})
			})
			if err != nil {
				dialogs <- fmt.Errorf("handling %s dialog: %w", dialog.Type, err)
			} else {
				dialogs <- unexpected
			}
		}()
	}); err != nil {
		t.Fatal(err)
	}
	waitDialog := func() {
		t.Helper()
		select {
		case err := <-dialogs:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(actionWait):
			t.Fatal("changing the member list did not warn about the pending role")
		}
	}

	makeDraft()
	grantKeyboardActivate(t, tab, columnMenu, kb.Enter)
	decisions <- false
	grantKeyboardActivate(t, tab, `#list-column-switches [data-column-key="created_at"] input[type="checkbox"]`, " ")
	waitDialog()
	if !eval[bool](t, tab, role+`?.value === 'admin' && !document.querySelector('.list-view-table th[data-column="created_at"]') && new URLSearchParams(location.search).get('q') === 'column-target'`) {
		t.Fatal("canceling the column refresh lost the role draft or changed the displayed results")
	}
	decisions <- true
	grantKeyboardActivate(t, tab, `#list-column-switches [data-column-key="role"] .list-column-move button`, kb.Enter)
	waitDialog()
	eventually(t, tab, role+`?.value === 'member' && !!document.querySelector('.list-view-table th[data-column="created_at"]') && document.querySelector('.list-view-table tbody')?.textContent.includes('column-target@example.com')`, "accepted column refresh did not discard the draft and show the updated columns")

	makeDraft()
	grantKeyboardActivate(t, tab, "#list-view-menu > summary", kb.Enter)
	decisions <- false
	t.Log("canceling saved view")
	grantKeyboardActivate(t, tab, ".list-view-apply button", kb.Enter)
	waitDialog()
	if !eval[bool](t, tab, role+`?.value === 'admin' && !!document.querySelector('.list-view-table th[data-column="created_at"]')`) {
		t.Fatal("canceling the saved view lost the role draft or current columns")
	}
	decisions <- true
	t.Log("accepting saved view")
	grantKeyboardActivate(t, tab, ".list-view-apply button", kb.Enter)
	waitDialog()
	deadline := time.Now().Add(actionWait)
	for {
		select {
		case err := <-dialogs:
			if err != nil {
				t.Fatal(err)
			}
		default:
		}
		if eval[bool](t, tab, role+`?.value === 'member' && !document.querySelector('.list-view-table th[data-column="created_at"]') && document.querySelector('#list-view-menu')?.textContent.includes('Member baseline') && new URLSearchParams(location.search).get('q') === 'column-target' && !new URLSearchParams(location.search).has('limit')`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("saved view did not restore member state: %s", eval[string](t, tab, fmt.Sprintf(`JSON.stringify({role: %s?.value, created: !!document.querySelector('.list-view-table th[data-column="created_at"]'), view: document.querySelector('#list-view-menu')?.textContent, q: new URLSearchParams(location.search).get('q'), limit: new URLSearchParams(location.search).get('limit'), submitting: document.querySelector('.list-view-apply')?.dataset.submitting, busy: document.querySelector('.list-view-apply')?.getAttribute('aria-busy')})`, role)))
		}
		time.Sleep(100 * time.Millisecond)
	}

	eval[any](t, tab, `history.back()`)
	eventually(t, tab, `document.querySelector('.list-view-table tbody')?.textContent.includes('column-target@example.com') && new URLSearchParams(location.search).get('q') === 'column-target' && new URLSearchParams(location.search).get('limit') === '10'`, "back did not restore the member search and page size")
	eval[any](t, tab, `history.forward()`)
	eventually(t, tab, role+`?.value === 'member' && !document.querySelector('.list-view-table th[data-column="created_at"]') && document.querySelector('#list-view-menu')?.textContent.includes('Member baseline') && new URLSearchParams(location.search).get('q') === 'column-target' && !new URLSearchParams(location.search).has('limit')`, "forward did not restore the saved member view")
}
