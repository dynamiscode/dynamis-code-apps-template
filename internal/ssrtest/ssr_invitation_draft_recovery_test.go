//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

func TestSSRInvitationDraftRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated"} {
		t.Run(app, func(t *testing.T) {
			_, caFile := workspaceSMTP(t)
			origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, app, caFile)
			db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			setMemberRole := func(role string) {
				_, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = (SELECT id FROM users WHERE email = ?)`, role, workspace, fixtureMemberEmail)
				if err != nil {
					t.Fatal(err)
				}
			}
			setMemberRole("admin")
			auth, err := identity.NewService(db, config.SQLite)
			if err != nil {
				t.Fatal(err)
			}
			var owner identity.UserID
			if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureOwnerEmail).Scan(&owner); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 2) ON CONFLICT(user_id) DO UPDATE SET workspace_limit = 2`, owner); err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(context.Background(), owner, identity.WorkspaceID(workspace), identity.InvitationsManage)
			if err != nil {
				t.Fatal(err)
			}
			actor.AuthMethod = "session"
			second, err := auth.CreateWorkspace(context.Background(), actor, identity.WorkspaceCreateInput{Name: "Draft isolation", Locale: "en"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}

			tab := fixture.newTab(t, 1280, 900, "")
			acceptDialogs(tab)
			login := func(email string) {
				run(t, tab, chromedp.Navigate(origin+"/login"))
				waitVisible(t, tab, "#email")
				fill(t, tab, "#email", email)
				fill(t, tab, "#password", fixturePassword)
				click(t, tab, `form button[type="submit"]`)
				eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
			}
			// By label, not button[type="button"]: the SDK lifetime stepper
			// buttons are also type=button and precede Discard in the DOM, so
			// the old selector clicked increment instead of Discard.
			discardSel := `//section[@aria-labelledby="invitation-create-title"]//form//button[@type="button" and normalize-space(.)="Discard changes"]`
			waitDraft := func(value string) {
				eventually(t, tab, fmt.Sprintf(`document.querySelector('#invite-email')?.value === %q`, value), "typed invitation email was not retained")
				eventually(t, tab, fmt.Sprintf(`document.evaluate(%q, document, null, 9, null).singleNodeValue !== null`, discardSel), "invitation form did not become dirty")
				eventually(t, tab, fmt.Sprintf(`Array.from({length: sessionStorage.length}, (_, i) => sessionStorage.getItem(sessionStorage.key(i))).some(v => v && v.includes(%q))`, value), "draft was not saved")
			}
			waitEditable := func() {
				waitVisible(t, tab, "#invite-email")
				eventually(t, tab, `Object.keys(document.querySelector('#invite-email')).some(key => key.startsWith('__reactProps'))`, "invitation form did not hydrate")
			}
			first := fmt.Sprintf("/workspaces/%d/settings/invitations", workspace)
			other := fmt.Sprintf("/workspaces/%d/settings/invitations", second)
			login(fixtureOwnerEmail)
			releaseScripts := make(chan struct{})
			var releaseOnce sync.Once
			release := func() { releaseOnce.Do(func() { close(releaseScripts) }) }
			defer release()
			scriptPaused := make(chan struct{}, 1)
			_ = chromedp.Listen(tab, func(event any) {
				paused, ok := event.(*fetch.EventRequestPaused)
				if !ok {
					return
				}
				select {
				case scriptPaused <- struct{}{}:
				default:
				}
				go func() {
					<-releaseScripts
					_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
						return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
					})
				}()
			})
			call(t, tab, network.SetCacheDisabled, network.SetCacheDisabledParams{CacheDisabled: true})
			call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: origin + "/*", ResourceType: network.ResourceTypeScript}}})
			call(t, tab, page.Navigate, page.NavigateParams{URL: origin + first})
			waitVisible(t, tab, "#invite-email")
			select {
			case <-scriptPaused:
			case <-time.After(actionWait):
				t.Fatal("frontend script did not pause")
			}
			if eval[bool](t, tab, `Object.keys(document.querySelector('#invite-email')).some(key => key.startsWith('__reactProps'))`) {
				t.Fatal("invitation form hydrated before scripts were released")
			}
			fill(t, tab, "#invite-email", "before-hydration@example.com")
			release()
			waitEditable()
			waitDraft("before-hydration@example.com")
			call(t, tab, fetch.Disable, cdp.Empty{})
			run(t, tab, chromedp.Reload())
			eventually(t, tab, `document.querySelector('#invite-email')?.value === 'before-hydration@example.com'`, "pre-hydration draft was not restored")
			click(t, tab, discardSel)
			eventually(t, tab, `document.querySelector('#invite-email')?.value === ''`, "discard did not clear pre-hydration draft")
			waitEditable()
			fill(t, tab, "#invite-email", "owner-draft@example.com")
			waitDraft("owner-draft@example.com")
			run(t, tab, chromedp.Reload())
			eventually(t, tab, `document.querySelector('#invite-email')?.value === 'owner-draft@example.com'`, "draft was not restored")
			run(t, tab, chromedp.Navigate(origin+other))
			waitEditable()
			if got := eval[string](t, tab, `document.querySelector('#invite-email').value`); got != "" {
				t.Fatalf("another workspace received draft %q", got)
			}

			call(t, tab, network.ClearBrowserCookies, cdp.Empty{})
			login(fixtureMemberEmail)
			run(t, tab, chromedp.Navigate(origin+first))
			waitEditable()
			if got := eval[string](t, tab, `document.querySelector('#invite-email').value`); got != "" {
				t.Fatalf("another authorized user received draft %q", got)
			}
			fill(t, tab, "#invite-email", "member-draft@example.com")
			waitDraft("member-draft@example.com")
			run(t, tab, chromedp.Reload())
			eventually(t, tab, `document.querySelector('#invite-email')?.value === 'member-draft@example.com'`, "member draft was not restored")

			setMemberRole("member")
			run(t, tab, chromedp.Reload())
			eventually(t, tab, `document.querySelector('h1') && !document.querySelector('#invite-email')`, "draft form remained visible after permission loss")
			if eval[bool](t, tab, `document.body.textContent.includes('member-draft@example.com')`) {
				t.Fatal("draft exposed after permission loss")
			}
			setMemberRole("admin")
			run(t, tab, chromedp.Reload())
			eventually(t, tab, `document.querySelector('#invite-email')?.value === 'member-draft@example.com'`, "draft was lost after permission was restored")
			click(t, tab, discardSel)
			eventually(t, tab, `document.querySelector('#invite-email')?.value === ''`, "discard did not clear the draft")
			run(t, tab, chromedp.Reload())
			waitEditable()
			if got := eval[string](t, tab, `document.querySelector('#invite-email').value`); got != "" {
				t.Fatalf("discarded draft returned: %q", got)
			}

			call(t, tab, network.ClearBrowserCookies, cdp.Empty{})
			login(fixtureOwnerEmail)
			run(t, tab, chromedp.Navigate(origin+first))
			eventually(t, tab, `document.querySelector('#invite-email')?.value === 'owner-draft@example.com'`, "owner draft was lost after account change")
		})
	}
}
