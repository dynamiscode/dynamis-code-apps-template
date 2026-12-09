//go:build browser

package browsertest

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/web"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
	"github.com/chromedp/chromedp/kb"
)

func TestUXManagedConnectionsRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "connections.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	const childEmail = "connection-child@example.com"
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, manager, childEmail, identity.ManagementGrants{Connections: identity.ManagementRight{Exercise: true, Delegate: true}}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding)
	if err != nil {
		t.Fatal(err)
	}
	childUser, registered, err := auth.RegisterManagedWorkspaceInvitee(ctx, proof.Secret, fixturePassword)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, childUser, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, registered.Token, registered.Binding, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/domains" && r.Header.Get("Authorization") == "Bearer test-key" {
			_, _ = io.WriteString(w, `{"object":"list","data":[{"name":"example.com","status":"verified"}]}`)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer provider.Close()
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	mailer := workspaceemail.NewService(db, cfg.Database.Driver, auth, keys, nil, slog.Default())
	mailer.SetResendBaseURL(provider.URL)
	input := workspaceemail.SaveInput{Provider: workspaceemail.ProviderResend, SenderAddress: "manager@example.com", Password: "test-key"}
	if err := mailer.Save(ctx, manager, owner.WorkspaceID, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	childActor, err := auth.Authorize(ctx, childUser, child, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	input.SenderAddress = "fallback@example.com"
	if err := mailer.Save(ctx, childActor, child, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "", mailer)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/managed-workspaces/" + child.String() + "/connections"
	navigate(t, tab, path)
	grantKeyboardActivate(t, tab, `button[value="review_apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="edit"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_apply"]`)
	if eval[bool](t, tab, `!!document.querySelector('button[value="review_remove"]')`) {
		t.Fatal("canceling application applied the connection")
	}
	grantKeyboardActivate(t, tab, `button[value="review_apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_remove"]`)

	grantKeyboardActivate(t, tab, `button[value="review_remove"]`, kb.Enter)
	waitVisible(t, tab, `button[value="remove"]`)
	eventually(t, tab, `document.body.textContent.includes("fallback@example.com")`, "removal review omitted the local fallback")
	grantKeyboardActivate(t, tab, `button[value="edit"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_remove"]`)
	childTab := fixture.newTab(t, 320, 800, "")
	signInAs(t, childTab, childEmail, fixturePassword)
	childPath := "/workspaces/" + child.String() + "/settings/email"
	navigate(t, childTab, childPath)
	if !eval[bool](t, childTab, `document.body.textContent.includes("manager@example.com") && document.body.textContent.includes("Locked")`) {
		t.Fatal("canceling removal did not preserve the managed connection")
	}
	grantKeyboardActivate(t, tab, `button[value="review_remove"]`, kb.Enter)
	waitVisible(t, tab, `button[value="remove"]`)
	grantKeyboardActivate(t, tab, `button[value="remove"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_apply"]`)
	navigate(t, childTab, childPath)
	if !eval[bool](t, childTab, `document.body.textContent.includes("fallback@example.com") && !document.body.textContent.includes("Locked")`) {
		t.Fatal("confirmed removal did not restore the local connection")
	}

	grantKeyboardActivate(t, tab, `button[value="review_apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_remove"]`)
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/managed-workspaces/"+child.String()+"/grants")
	grantKeyboardActivate(t, tab, `input[name="connections_exercise"]`, " ")
	grantKeyboardActivate(t, tab, `input[name="connections_delegate"]`, " ")
	grantKeyboardActivate(t, tab, `button[value="preview"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("grants were updated")`, "connection authority was not revoked")
	if status := fixture.navigateStatus(t, tab, path); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Fatalf("manager retained revoked connection access: HTTP %d", status)
	}
	navigate(t, childTab, childPath)
	if !eval[bool](t, childTab, `document.body.textContent.includes("fallback@example.com") && !document.body.textContent.includes("Locked")`) {
		t.Fatal("revocation did not restore the local connection")
	}
}
