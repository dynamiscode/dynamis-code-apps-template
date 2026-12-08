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

type browserSubmissionTracker struct {
	recipient string
	reference string
}

func (m *browserSubmissionTracker) Send(context.Context, string, string, string) error { return nil }
func (m *browserSubmissionTracker) SendTracked(context.Context, string, string, string, string) error {
	return nil
}
func (m *browserSubmissionTracker) SubmissionAccepted(_ context.Context, recipient, reference string) (bool, error) {
	return recipient == m.recipient && reference == m.reference, nil
}

func TestManagedInvitationProviderStatusBrowser(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "managed-delivery.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	mailer := &browserSubmissionTracker{recipient: invitation.Email, reference: identity.ManagedInvitationDeliveryReference(invitation.Secret)}
	handler, err := web.NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "https://example.test", mailer)
	if err != nil {
		t.Fatal(err)
	}
	handler.SetWorkspaceMode(config.WorkspaceModeMulti)
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL
	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/workspaces/"+owner.WorkspaceID.String()+"/settings/managed-workspaces")
	waitVisible(t, tab, `button[value="check_delivery"]`)
	if !eval[bool](t, tab, `(() => {
		const check = document.querySelector('button[value="check_delivery"]');
		const resend = check?.form.querySelector('button[value="resend"]');
		if (!check || !resend) return false;
		const checkBounds = check.getBoundingClientRect();
		const resendBounds = resend.getBoundingClientRect();
		return check.scrollHeight <= check.clientHeight && (checkBounds.right <= resendBounds.left + 0.5 || checkBounds.bottom <= resendBounds.top + 0.5);
	})()`) {
		t.Fatal("provider status button text overflows or overlaps the resend button")
	}
	click(t, tab, `button[value="check_delivery"]`)
	eventually(t, tab, `document.body.textContent.includes("The provider accepted the invitation email") && !document.querySelector('button[value="check_delivery"]')`, "provider confirmation did not update the invitation")
}
