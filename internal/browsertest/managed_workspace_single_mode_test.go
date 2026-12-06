//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
)

func TestManagedWorkspaceSingleModeJourney(t *testing.T) {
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
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, fixtureOwnerEmail, identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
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
	click(t, recipient, `a[href^="/login?"]`)
	fill(t, recipient, "#email", fixtureOwnerEmail)
	fill(t, recipient, "#password", fixturePassword)
	click(t, recipient, `button[type="submit"]`)
	waitVisible(t, recipient, "#managed-name")
	if !eval[bool](t, recipient, `document.body.textContent.includes("single-workspace mode") && document.querySelector('button[value="accept"]').disabled`) {
		t.Fatal("single-mode acceptance was not explained and disabled")
	}
	manager := newTab(t, 320, 800, "")
	signInAs(t, manager, fixtureOwnerEmail, fixturePassword)
	workspacePath := "/workspaces/" + owner.WorkspaceID.String()
	navigate(t, manager, workspacePath+"/settings/managed-workspaces")
	if !eval[bool](t, manager, `document.querySelector('button[value="review"]').disabled && document.querySelector('button[value="resend"]').disabled && !document.querySelector('button[value="revoke"]').disabled`) {
		t.Fatal("single-mode manager actions are incorrect")
	}
	click(t, manager, `input[name="confirm_revoke"]`)
	click(t, manager, `button[value="revoke"]`)
	eventually(t, manager, `document.body.textContent.includes("Revoked")`, "single-mode revocation failed")
}
