//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp/kb"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
)

func TestManagedWorkspaceSingleModeJourney(t *testing.T) {
	isolateFixtures(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "single.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Single mode"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.CreateWorkspace(ctx, identity.Principal{UserID: owner.UserID, AuthMethod: "local", AuthLevel: identity.AuthLevelPassword}, identity.WorkspaceCreateInput{Name: "Another workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, fixtureOwnerEmail, identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, fixtureOwnerEmail, identity.ManagementGrants{}, identity.AuditContext{}); err != nil {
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
	recipient := newTab(t, 320, 800, "")
	navigate(t, recipient, "/managed-invitations/"+invitation.Secret)
	eventually(t, recipient, `document.body.textContent.includes("Sign in with the invited account")`, "identity verification was not requested")
	if eval[bool](t, recipient, `document.body.textContent.includes("single-workspace mode")`) {
		t.Fatal("single-mode restriction disclosed before identity verification")
	}
	grantKeyboardActivate(t, recipient, `a[href^="/login?"]`, kb.Enter)
	fill(t, recipient, "#email", fixtureOwnerEmail)
	fill(t, recipient, "#password", fixturePassword)
	grantKeyboardActivate(t, recipient, `button[type="submit"]`, kb.Enter)
	waitVisible(t, recipient, "#managed-name")
	if !eval[bool](t, recipient, `document.body.textContent.includes("single-workspace mode") && document.querySelector('button[value="accept"]').disabled`) {
		t.Fatal("single-mode acceptance was not explained and disabled")
	}
	expectNoOverflow(t, recipient, 320)
	manager := newTab(t, 320, 800, "")
	signInAs(t, manager, fixtureOwnerEmail, fixturePassword)
	if !eval[bool](t, manager, `location.pathname === "/" && document.body.textContent.includes("Another workspace") && !document.querySelector('form[action="/workspaces"]')`) {
		t.Fatal("single mode did not offer the existing memberships without creation")
	}
	grantKeyboardActivate(t, manager, fmt.Sprintf(`a[href="/workspaces/%s"]`, second.String()), kb.Enter)
	waitVisible(t, manager, "[data-workspace-home]")
	grantKeyboardActivate(t, manager, `#app-drawer-button`, kb.Enter)
	eventually(t, manager, `document.querySelector("#app-drawer-navigation").contains(document.activeElement)`, "drawer did not receive keyboard focus")
	grantKeyboardActivate(t, manager, `a[href="/"]`, kb.Enter)
	eventually(t, manager, `location.pathname === "/"`, "keyboard navigation did not return to workspace list")
	workspacePath := "/workspaces/" + owner.WorkspaceID.String()
	navigate(t, manager, workspacePath+"/settings/managed-workspaces")
	if !eval[bool](t, manager, `document.querySelector('button[value="review"]').disabled && Array.from(document.querySelectorAll('button[value="resend"]')).every(button => button.disabled) && !document.querySelector('button[value="revoke"]').disabled`) {
		t.Fatal("single-mode manager actions are incorrect")
	}
	expectNoOverflow(t, manager, 320)
	grantKeyboardActivate(t, manager, `tbody tr:first-child input[name="confirm_revoke"]`, " ")
	grantKeyboardActivate(t, manager, `tbody tr:first-child button[value="revoke"]`, kb.Enter)
	eventually(t, manager, `document.body.textContent.includes("Revoked")`, "single-mode revocation failed")

	server.Close()
	auth, err = identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	handler, err = web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.SetWorkspaceMode(config.WorkspaceModeMulti)
	server = httptest.NewServer(handler.Routes())
	defer server.Close()
	baseURL = server.URL
	navigate(t, manager, workspacePath+"/settings/managed-workspaces")
	grantKeyboardActivate(t, manager, `button[value="resend"]`, kb.Enter)
	waitVisible(t, manager, "#managed-invitation-link")
	link := eval[string](t, manager, `document.querySelector('#managed-invitation-link').value`)
	navigate(t, recipient, link)
	waitVisible(t, recipient, "#managed-name")
	fill(t, recipient, "#managed-name", "Restored multi mode")
	grantKeyboardActivate(t, recipient, `button[value="accept"]`, kb.Enter)
	eventually(t, recipient, `document.body.textContent.includes("Restored multi mode")`, "resent invitation was not accepted")
}
