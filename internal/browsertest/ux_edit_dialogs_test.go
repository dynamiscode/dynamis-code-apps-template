//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func pressDialogEnter(t *testing.T, tab context.Context) {
	t.Helper()
	for _, typ := range []input.DispatchKeyEventType{input.DispatchKeyEventTypeRawKeyDown, input.DispatchKeyEventTypeKeyUp} {
		call(t, tab, input.DispatchKeyEvent, input.DispatchKeyEventParams{Type: typ, Key: "Enter", Code: "Enter", WindowsVirtualKeyCode: 13, NativeVirtualKeyCode: 13})
	}
}

func editDialogEngagementFixture(t *testing.T) (context.Context, string) {
	fixture := newFixture(t, fixtureNone)
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Secure = false
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "edit-dialogs.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Edit dialogs"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 50)
	client, err := clientService.Create(ctx, actor, owner.WorkspaceID, clients.Input{DisplayName: "Dialog client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := engagement.NewService(db, config.SQLite, auth)
	stage, err := service.CreateStage(ctx, actor, owner.WorkspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	item, err := service.Create(ctx, actor, owner.WorkspaceID, engagement.Input{Name: "Dialog engagement", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableClients(clientService, nil)
	handler.EnableEngagement(service)
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	return tab, "/workspaces/" + owner.WorkspaceID.String() + "/clients/" + client.ID.String() + "/engagements/" + item.ID.String()
}

func TestUXEditEngagementDialogKeyboardCancel(t *testing.T) {
	tab, path := editDialogEngagementFixture(t)
	navigate(t, tab, path)
	trigger := `details:has(#engagement-next-action) > summary`
	run(t, tab, chromedp.Focus(trigger), chromedp.KeyEvent(kb.Enter))
	waitVisible(t, tab, `[aria-labelledby="engagement-action-dialog-title"]:modal`)
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[aria-labelledby="engagement-action-dialog-title"]').open && document.activeElement === document.querySelector('details:has(#engagement-next-action) > summary')`, "Escape did not close the action dialog and restore focus")
}

func TestUXEditEngagementNotesConflictRetry(t *testing.T) {
	tab, path := editDialogEngagementFixture(t)
	fixture := tab.Value(fixtureContextKey{}).(*browserFixture)
	navigate(t, tab, path)
	peer := fixture.newTab(t, 1280, 900, "")
	signInAs(t, peer, fixtureOwnerEmail, fixturePassword)
	navigate(t, peer, path)

	for _, current := range []context.Context{tab, peer} {
		click(t, current, `[data-notes-editor] summary`)
		waitVisible(t, current, `[data-notes-rich] .ProseMirror`)
		click(t, current, `[data-notes-source-mode]`)
		waitVisible(t, current, `#engagement-notes`)
	}
	fill(t, tab, "#engagement-notes", "Draft from first editor")
	fill(t, peer, "#engagement-notes", "Saved by second editor")
	click(t, peer, `[data-notes-form] button[type=submit]`)
	eventually(t, peer, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Saved by second editor')`, "second editor did not save")
	click(t, tab, `[data-notes-form] button[type=submit]`)
	eventually(t, tab, `Boolean(document.querySelector('[data-notes-editor][data-notes-conflict]') && document.querySelector('#engagement-notes')?.value === 'Draft from first editor' && document.querySelector('[data-notes-form] [role=alert]'))`, "conflict did not preserve the draft and show an error")
	click(t, tab, `[data-notes-form] button[type=submit]`)
	eventually(t, tab, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Draft from first editor')`, "conflict retry did not save the preserved draft")
	navigate(t, peer, path)
	eventually(t, peer, `document.querySelector('[data-notes-editor] summary')?.textContent.includes('Draft from first editor')`, "retried notes did not persist")
}

func TestUXEditTransactionKeyboardCancel(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	navigate(t, tab, workspace+"/transactions")
	trigger := `[data-transactions-create]`
	eventually(t, tab, `document.querySelector('[data-transactions-dialog]')?.dataset.bound === 'true'`, "transaction dialog was not enhanced")
	eval[any](t, tab, `(() => { window.transactionCreateBeforeSearch = document.querySelector('[data-transactions-create]'); })()`)
	fill(t, tab, "#list-search", "Leap day")
	eventually(t, tab, `(() => { const link = document.querySelector('[data-transactions-create]'); return !!link && link !== window.transactionCreateBeforeSearch && link.getClientRects().length > 0 && new URL(location.href).searchParams.get('q') === 'Leap day' && new URL(link.href).searchParams.get('q') === 'Leap day' && document.querySelector('#list-results')?.textContent.includes('Leap day') && getComputedStyle(document.querySelector('#list-search-loading')).visibility === 'hidden'; })()`, "transaction search did not finish refreshing the create link")
	var submissions atomic.Int32
	_ = chromedp.Listen(tab, func(event any) {
		if request, ok := event.(*network.EventRequestWillBeSent); ok && request.Type == network.ResourceTypeDocument && request.Request.Method == "POST" {
			submissions.Add(1)
		}
	})
	call(t, tab, network.Enable, network.EnableParams{})
	run(t, tab, chromedp.Focus(trigger))
	pressDialogEnter(t, tab)
	waitVisible(t, tab, `[data-transactions-dialog]:modal`)
	press(t, tab, kb.Escape)
	eventually(t, tab, `!document.querySelector('[data-transactions-dialog]').open && document.activeElement === document.querySelector('[data-transactions-create]')`, "Escape did not close the transaction dialog and restore focus")
	if submissions.Load() != 0 {
		t.Fatal("opening the transaction dialog submitted its form")
	}
}

func TestUXEditTransactionNativeVoidRequiresConfirmation(t *testing.T) {
	tab, workspace := pendingTransactionBoundaryFixture(t)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/transactions")
	row := `.list-view-table tbody tr:first-child`
	click(t, tab, row+` .list-row-menu-button`)
	click(t, tab, row+` a[href*="action=void"]`)
	checkbox := `#transactions-entry-details input[name="confirm_void"]`
	waitVisible(t, tab, checkbox)
	click(t, tab, `#transactions-entry-details form[action*="/void"] button[type=submit]`)
	if !eval[bool](t, tab, `document.querySelector('#transactions-entry-details input[name="confirm_void"]:invalid') && !document.querySelector('#transactions-entry-details input[name="confirm_void"]').checked`) {
		t.Fatal("unconfirmed void was not blocked by native validation")
	}
	click(t, tab, checkbox)
	click(t, tab, `#transactions-entry-details form[action*="/void"] button[type=submit]`)
	eventually(t, tab, `document.querySelector('#transactions-entries-heading')?.parentElement.textContent.includes('Voided')`, "confirmed native void did not persist")
}
