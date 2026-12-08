//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func pendingEngagementFixture(t *testing.T, boardItems ...int) (context.Context, string) {
	fixture := newFixture(t, fixtureNone)
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "pending-engagement.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Pending engagement"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 50)
	service := engagement.NewService(db, config.SQLite, auth)
	stage, err := service.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "Second", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		client, err := clientService.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: fmt.Sprintf("Picker client %d", i)}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := service.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: "History engagement", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			if len(boardItems) > 0 {
				for n := range boardItems[0] {
					if _, err := service.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: fmt.Sprintf("Board item %02d", n), ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if len(boardItems) > 0 {
		change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Board reader", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}, {Permission: "clients:read"}, {Permission: "engagements:read"}, {Permission: "engagement_stages:read"}}}}
		preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		roles, err := auth.ListWorkspaceRoles(ctx, actor)
		if err != nil {
			t.Fatal(err)
		}
		var role identity.WorkspaceRoleID
		for _, candidate := range roles {
			if candidate.Name == "Board reader" {
				role = candidate.ID
			}
		}
		if role == "" {
			t.Fatal("board reader role not created")
		}
		invitation, err := auth.CreateInvitation(ctx, actor, "board-reader@example.com", identity.Member, time.Hour, identity.AuditContext{}, role)
		if err != nil {
			t.Fatal(err)
		}
		proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, fixturePassword, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	intakeService := intake.NewService(db, config.SQLite, auth)
	intakeService.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	if _, err := intakeService.Create(ctx, actor, owner.WorkspaceID, "I agree", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(clientService, nil)
	handler.EnableEngagement(service)
	handler.EnableIntake(intakeService)
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	return tab, "/workspaces/" + owner.WorkspaceID.String()
}

func TestPendingEngagementViewHistoryPreservesSearch(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/engagements")
	fill(t, tab, "#engagement-search", "History engagement")
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'History engagement' && document.querySelector('#engagement-view')?.textContent.includes('History engagement')`, "search did not update")
	click(t, tab, `.list-toolbar details:has([data-engagement-view="board"]) > summary`)
	click(t, tab, `[data-engagement-view="board"]`)
	eventually(t, tab, `new URLSearchParams(location.search).get('view') === 'board' && new URLSearchParams(location.search).get('q') === 'History engagement' && document.querySelector('#engagement-view')?.textContent.includes('History engagement')`, "board lost search")
	eval[any](t, tab, `history.back()`)
	eventually(t, tab, `new URLSearchParams(location.search).get('view') !== 'board' && new URLSearchParams(location.search).get('q') === 'History engagement' && document.querySelector('#engagement-search')?.value === 'History engagement'`, "Back lost table search")
	eval[any](t, tab, `history.forward()`)
	eventually(t, tab, `new URLSearchParams(location.search).get('view') === 'board' && new URLSearchParams(location.search).get('q') === 'History engagement' && document.querySelector('#engagement-search')?.value === 'History engagement'`, "Forward lost board search")
}

func TestPendingEngagementPickerSlowFailureRetainsDraft(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/engagements/new")
	fill(t, tab, "#engagement-name", "Draft survives")
	click(t, tab, "#engagement-client-picker")
	held := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/engagements/new?*", RequestStage: fetch.RequestStageRequest}}})
	if err := chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			held <- struct{}{}
			select {
			case <-release:
			case <-tab.Done():
				return
			}
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
		}()
	}); err != nil {
		t.Fatal(err)
	}
	fill(t, tab, "#client-search", "Picker client 1")
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("client search did not start")
	}
	eventually(t, tab, `getComputedStyle(document.querySelector('#engagement-client-search-loading')).visibility === 'visible' && document.querySelector('#engagement-name').value === 'Draft survives'`, "pending search lost loading state or draft")
	release <- struct{}{}
	eventually(t, tab, `getComputedStyle(document.querySelector('#engagement-client-search-loading')).visibility === 'hidden' && document.querySelector('#engagement-name').value === 'Draft survives'`, "failed search lost draft or remained pending")
	call(t, tab, fetch.Disable, cdp.Empty{})
	fill(t, tab, "#client-search", "Picker client 2")
	eventually(t, tab, `(() => { const options = [...document.querySelectorAll('#engagement-client-results [data-client-option]')]; return options.length === 1 && options[0].textContent.trim() === 'Picker client 2' && document.querySelector('#engagement-name').value === 'Draft survives'; })()`, "search did not recover")
	click(t, tab, `#engagement-client-results [data-client-option]`)
	eventually(t, tab, `document.querySelector('[data-client-current]')?.textContent.includes('Picker client 2') && document.querySelector('#engagement-name').value === 'Draft survives'`, "selection lost draft")
}

func TestPendingStageKeyboardReorderWithoutJavaScript(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/engagement-stages")
	button := `[data-stage-group="open"] [data-stage-card] button[aria-label="Move up Second"]`
	run(t, tab, chromedp.Focus(button), chromedp.KeyEvent("\r"))
	eventually(t, tab, `(() => { const cards = [...document.querySelectorAll('[data-stage-group="open"] [data-stage-card] strong')]; return cards.length === 2 && cards[0].textContent.trim() === 'Second' && cards[1].textContent.trim() === 'Open'; })()`, "keyboard reorder did not save")
	navigate(t, tab, workspace+"/engagement-stages")
	eventually(t, tab, `document.querySelector('[data-stage-group="open"] [data-stage-card] strong')?.textContent.trim() === 'Second'`, "keyboard order did not persist")
}

func TestPendingEngagementDetailReturnFromListAndBoard(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	for _, view := range []string{"list", "board"} {
		t.Run(view, func(t *testing.T) {
			navigate(t, tab, workspace+"/engagements?view="+view+"&q=History")
			link := `.list-view-table a.list-row-link[href*="/engagements/"]`
			if view == "board" {
				link = `section[aria-labelledby^="stage-"] a[href*="/engagements/"]`
			}
			waitVisible(t, tab, link)
			click(t, tab, link)
			eventually(t, tab, `document.querySelector('h1')?.textContent.includes('History engagement')`, "detail did not open")
			back := eval[string](t, tab, `([...document.querySelectorAll('a[href]')].find(a => { const u = new URL(a.href); return u.pathname.endsWith('/engagements') && u.searchParams.get('q') === 'History'; }) || {}).href || ''`)
			if back == "" {
				t.Fatal("detail lost the filtered return link")
			}
			run(t, tab, chromedp.Navigate(back))
			eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'History' && new URLSearchParams(location.search).get('view') === `+jsString(view)+` && document.querySelector('#engagement-view')?.textContent.includes('History engagement')`, "return lost list context")
		})
	}
}

func TestPendingEngagementSearchFailureCanRetry(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	navigate(t, tab, workspace+"/engagements")
	failed := make(chan struct{}, 1)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/engagements?*", RequestStage: fetch.RequestStageRequest}}})
	if err := chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
			})
			failed <- struct{}{}
		}()
	}); err != nil {
		t.Fatal(err)
	}
	fill(t, tab, "#engagement-search", "History")
	select {
	case <-failed:
	case <-time.After(actionWait):
		t.Fatal("search was not sent")
	}
	eventually(t, tab, `document.querySelector('#engagement-search')?.value === 'History' && document.querySelector('#engagement-view')?.textContent.includes('History engagement') && getComputedStyle(document.querySelector('#engagement-list-loading')).visibility === 'hidden' && !new URLSearchParams(location.search).has('q')`, "failed search replaced results or lost the query")
	call(t, tab, fetch.Disable, cdp.Empty{})
	run(t, tab, chromedp.Focus("#engagement-search"), chromedp.KeyEvent("\r"))
	eventually(t, tab, `new URLSearchParams(location.search).get('q') === 'History' && document.querySelector('#engagement-view')?.textContent.includes('History engagement')`, "search retry did not succeed")
}

func TestPendingLargeBoardOffersNativeList(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t, 35)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/engagements?view=board")
	section := `section[aria-labelledby^="stage-"]:has(h2)`
	eventually(t, tab, `([...document.querySelectorAll(`+jsString(section)+`)].find(s => s.querySelector('h2')?.textContent.trim() === 'Open')?.querySelectorAll('li').length || 0) === 25`, "large board did not bound its first page")
	link := eval[string](t, tab, `([...document.querySelectorAll(`+jsString(section)+`)].find(s => s.querySelector('h2')?.textContent.trim() === 'Open')?.querySelector('a.btn[href*="stage="]') || {}).href || ''`)
	if link == "" {
		t.Fatal("large board did not offer the filtered list")
	}
	run(t, tab, chromedp.Navigate(link))
	eventually(t, tab, `new URLSearchParams(location.search).has('stage') && document.querySelector('#engagement-view')?.textContent.includes('Board item')`, "native board list did not retain the stage")
}

func TestPendingViewerBoardCannotMove(t *testing.T) {
	owner, workspace := pendingEngagementFixture(t, 35)
	fixture := owner.Value(fixtureContextKey{}).(*browserFixture)
	navigate(t, owner, workspace+"/engagements?view=board")
	action := eval[string](t, owner, `document.querySelector('section[aria-labelledby^="stage-"] form[action$="/stage"]')?.getAttribute('action') || ''`)
	stage := eval[string](t, owner, `document.querySelector('section[aria-labelledby^="stage-"] form[action$="/stage"] select option[value]:not([value=""])')?.value || ''`)
	if action == "" || stage == "" {
		t.Fatal("owner move form missing")
	}
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, "board-reader@example.com", fixturePassword)
	navigate(t, tab, workspace+"/engagements?view=board")
	eventually(t, tab, `document.querySelector('#engagement-view')?.textContent.includes('Board item')`, "viewer could not read the board")
	if eval[bool](t, tab, `!!document.querySelector('section[aria-labelledby^="stage-"] form[action$="/stage"]')`) {
		t.Fatal("viewer received stage move controls")
	}
	csrf := inputValue(t, tab, `form[action="/logout"] input[name="csrf"]`)
	if csrf == "" {
		t.Fatal("viewer CSRF token missing")
	}
	if status := postStatus(t, tab, action, map[string]string{"csrf": csrf, "stage": stage, "return_to": "board_view"}); status != 403 {
		t.Fatalf("viewer stage move status = %d, want 403", status)
	}
}

func TestPendingEngagementReturnToClient(t *testing.T) {
	tab, workspace := pendingEngagementFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/engagements?view=board")
	detail := eval[string](t, tab, `new URL([...document.querySelectorAll('section[aria-labelledby^="stage-"] a')].find(a => a.textContent.trim() === 'History engagement').href).pathname`)
	if detail == "" {
		t.Fatal("engagement detail link missing")
	}
	client := eval[string](t, tab, `new URL(`+jsString(detail)+`, location.origin).pathname.replace(/\/engagements\/[^/]+$/, '')`)
	navigate(t, tab, client)
	eventually(t, tab, `document.body.textContent.includes('History engagement')`, "client did not show the engagement")
	link := eval[string](t, tab, `([...document.querySelectorAll('a[href]')].find(a => new URL(a.href).pathname === `+jsString(detail)+`) || {}).href || ''`)
	if link == "" {
		t.Fatal("client engagement link missing")
	}
	run(t, tab, chromedp.Navigate(link))
	eventually(t, tab, `document.querySelector('h1')?.textContent.includes('History engagement') && [...document.querySelectorAll('a[href]')].some(a => new URL(a.href).pathname === `+jsString(client)+`)`, "engagement did not offer return to its client")
}
