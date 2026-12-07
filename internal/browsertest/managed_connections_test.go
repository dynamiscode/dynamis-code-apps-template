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

func TestManagedConnectionJourney(t *testing.T) {
	isolateFixtures(t, fixtureNone)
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
	const childEmail = "managed-owner@example.com"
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
	childSession, err := auth.CreateSession(ctx, childUser, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.AcceptManagedWorkspaceInvitation(ctx, childSession.Secret, registered.Token, registered.Binding, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/domains" && (r.Header.Get("Authorization") == "Bearer test-key" || r.Header.Get("Authorization") == "Bearer rotated-key") {
			_, _ = io.WriteString(w, `{"object":"list","data":[{"name":"example.com","status":"verified"}]}`)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer provider.Close()
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	mailer := workspaceemail.NewService(db, cfg.Database.Driver, auth, keys, nil, slog.Default())
	mailer.SetResendBaseURL(provider.URL)
	input := workspaceemail.SaveInput{Provider: workspaceemail.ProviderResend, SenderAddress: "sender@example.com", Password: "test-key"}
	if err := mailer.Save(ctx, manager, owner.WorkspaceID, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	childActor, err := auth.Authorize(ctx, childUser, child, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	input.SenderAddress = "local@example.com"
	if err := mailer.Save(ctx, childActor, child, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "", mailer)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()
	previousURL := baseURL
	baseURL = server.URL
	defer func() { baseURL = previousURL }()
	tab := newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/managed-workspaces/" + child.String() + "/connections"
	navigate(t, tab, path)
	grantKeyboardActivate(t, tab, `button[value="review_apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("sender@example.com") && document.body.textContent.includes("Child")`, "apply preview omitted target or sender")
	eventually(t, tab, `document.querySelector('form[data-unsaved-warning]')?.dataset.dirty === 'true'`, "review did not enable the unsaved navigation warning")
	if !eval[bool](t, tab, `document.documentElement.scrollWidth <= innerWidth`) {
		t.Fatal("connection review overflows on mobile")
	}
	expectNoCriticalOrSeriousAxe(t, tab)
	other := newTab(t, 1024, 800, "")
	signInAs(t, other, fixtureOwnerEmail, fixturePassword)
	navigate(t, other, "/workspaces/"+owner.WorkspaceID.String()+"/settings/email")
	fill(t, other, "#email-api-key", "rotated-key")
	click(t, other, `form[action$="/settings/email"] button[type="submit"]`)
	eventually(t, other, `document.body.textContent.includes("Email settings saved.")`, "credential rotation was not saved")
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("The connection or authority changed")`, "stale review was not rejected")
	grantKeyboardActivate(t, tab, `button[value="review_apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_remove"]`)
	if err := mailer.SendFor(ctx, child.String(), "private-recipient@example.com", "private subject", "private body"); err == nil {
		t.Fatal("fake provider unexpectedly accepted delivery")
	}
	navigate(t, tab, path)
	if !eval[bool](t, tab, `document.body.textContent.includes("The last delivery using this connection failed") && !document.body.textContent.includes("private-recipient@example.com") && !document.body.textContent.includes("private body") && !document.body.textContent.includes("rotated-key")`) {
		t.Fatal("manager did not receive a sanitized delivery failure")
	}
	navigate(t, other, "/workspaces/"+owner.WorkspaceID.String()+"/settings/email")
	if !eval[bool](t, other, `document.body.textContent.includes("does not update managed snapshots")`) {
		t.Fatal("rotation warning was not shown")
	}
	fill(t, other, "#email-api-key", "test-key")
	click(t, other, `form[action$="/settings/email"] button[type="submit"]`)
	eventually(t, other, `document.body.textContent.includes("Email settings saved.")`, "second rotation was not saved")
	navigate(t, tab, path)
	if !eval[bool](t, tab, `document.body.textContent.includes("source connection has changed")`) {
		t.Fatal("target did not show the reapplication warning")
	}
	grantKeyboardActivate(t, tab, `button[value="review_apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_remove"]`)
	if status := navigateStatus(t, tab, "/workspaces/"+child.String()+"/settings/email"); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Fatalf("manager obtained child email settings: HTTP %d", status)
	}
	childTab := newTab(t, 320, 800, "")
	signInAs(t, childTab, childEmail, fixturePassword)
	navigate(t, childTab, "/workspaces/"+child.String()+"/settings/email")
	if !eval[bool](t, childTab, `document.body.textContent.includes("sender@example.com") && document.body.textContent.includes("Manager") && document.body.textContent.includes("Locked")`) {
		t.Fatal("owner could not identify the effective managed connection")
	}
	if !eval[bool](t, childTab, `document.documentElement.scrollWidth <= innerWidth`) {
		t.Fatal("owner connection view overflows on mobile")
	}
	expectNoCriticalOrSeriousAxe(t, childTab)
	navigate(t, tab, path)
	grantKeyboardActivate(t, tab, `button[value="review_remove"]`, kb.Enter)
	waitVisible(t, tab, `button[value="remove"]`)
	eventually(t, tab, `document.body.textContent.includes("local@example.com")`, "removal review omitted local fallback")
	grantKeyboardActivate(t, tab, `button[value="remove"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_apply"]`)
	eventually(t, tab, `document.body.textContent.includes("local@example.com")`, "local connection was not restored")
	navigate(t, childTab, "/workspaces/"+child.String()+"/settings/email")
	if !eval[bool](t, childTab, `document.body.textContent.includes("local@example.com") && !document.body.textContent.includes("Locked")`) {
		t.Fatal("child owner did not see restored local settings")
	}
	grantKeyboardActivate(t, tab, `button[value="review_apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	waitVisible(t, tab, `button[value="review_remove"]`)
	grantPath := "/workspaces/" + owner.WorkspaceID.String() + "/settings/managed-workspaces/" + child.String() + "/grants"
	navigate(t, tab, grantPath)
	grantKeyboardActivate(t, tab, `input[name="connections_exercise"]`, " ")
	grantKeyboardActivate(t, tab, `input[name="connections_delegate"]`, " ")
	grantKeyboardActivate(t, tab, `button[value="preview"]`, kb.Enter)
	waitVisible(t, tab, `button[value="apply"]`)
	grantKeyboardActivate(t, tab, `button[value="apply"]`, kb.Enter)
	eventually(t, tab, `document.body.textContent.includes("grants were updated")`, "connection authority was not revoked")
	if status := navigateStatus(t, tab, path); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Fatalf("manager retained revoked connection access: HTTP %d", status)
	}
	navigate(t, childTab, "/workspaces/"+child.String()+"/settings/email")
	if !eval[bool](t, childTab, `document.body.textContent.includes("local@example.com") && !document.body.textContent.includes("Locked")`) {
		t.Fatal("child owner did not regain local settings after revocation")
	}
}
