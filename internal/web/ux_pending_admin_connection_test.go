package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func TestAdminManagedConnectionSaveFailureAndRetry(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"object":"list","data":[{"name":"example.com","status":"verified"}]}`))
	}))
	defer provider.Close()
	handler, db, auth, mailer, workspace, owner := emailWebTest(t)
	mailer.SetResendBaseURL(provider.URL)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceUpdate)
	if err := mailer.Save(ctx, principal, workspace, workspaceemail.SaveInput{
		Provider: workspaceemail.ProviderResend, SenderAddress: "sender@example.com", Password: "private-provider-key",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "owner@example.com", identity.ManagementGrants{Connections: identity.ManagementRight{Exercise: true}}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	target, err := auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Connection target"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	view, err := mailer.Managed(ctx, principal, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TRIGGER connection_failure BEFORE INSERT ON managed_email_connections BEGIN SELECT RAISE(ABORT, 'private connection failure'); END"); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + target.String() + "/connections"
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"apply"}, "review_token": {view.ReviewToken}}
	failed := request(handler, http.MethodPost, path, form, cookies, nil)
	if failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), "The connection could not be updated.") || strings.Contains(failed.Body.String(), "private connection failure") || strings.Contains(failed.Body.String(), "private-provider-key") {
		t.Fatalf("connection failure status = %d or incorrect feedback", failed.Code)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM managed_email_connections WHERE workspace_id = ?", target).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed connection save changed target")
	}
	if _, err := db.Exec("DROP TRIGGER connection_failure"); err != nil {
		t.Fatal(err)
	}
	retry := request(handler, http.MethodPost, path, form, cookies, nil)
	if retry.Code != http.StatusSeeOther {
		t.Fatalf("connection retry status = %d", retry.Code)
	}
}

func TestAdminInvitationDeliveryFailureOffersManualLink(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10, failingMailer{})
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	response := request(handler, http.MethodPost, path, url.Values{
		"csrf": {csrf}, "action": {"create"}, "email": {"recipient@example.com"}, "role": {"admin"},
	}, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Invitation email could not be delivered.") || !strings.Contains(response.Body.String(), "/invitations/") {
		t.Fatalf("delivery failure status = %d or missing recovery link", response.Code)
	}
}
