package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type recoveryTracker struct {
	reference string
	body      string
	recipient string
	sends     int
	lookups   int
	accepted  bool
	lookupErr error
}

func (m *recoveryTracker) Send(context.Context, string, string, string) error {
	return errors.New("tracked send required")
}

func (m *recoveryTracker) SendTracked(_ context.Context, recipient, _, body, reference string) error {
	m.recipient, m.body, m.reference = recipient, body, reference
	m.sends++
	return nil
}

func (m *recoveryTracker) SubmissionAccepted(_ context.Context, recipient, reference string) (bool, error) {
	m.lookups++
	if m.lookupErr != nil {
		return false, m.lookupErr
	}
	return m.accepted && recipient == m.recipient && reference == m.reference, nil
}

func TestManagedInvitationRecoversRecordedSubmission(t *testing.T) {
	mailer := &recoveryTracker{}
	webHandler, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false, mailer)
	webHandler.publicURL = "https://example.test"
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces"
	handler := webHandler.Routes()
	if _, err := db.Exec(`CREATE TRIGGER reject_delivery_status BEFORE UPDATE OF delivery_status ON managed_workspace_invitations BEGIN SELECT RAISE(FAIL, 'delivery status unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	response := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"send"}, "email": {"recipient@example.com"}}, cookies, nil)
	if response.Code != http.StatusOK || mailer.sends != 1 || !strings.Contains(mailer.body, "/managed-invitations/") || len(mailer.reference) != 64 {
		t.Fatalf("send: HTTP %d, sends %d, reference length %d", response.Code, mailer.sends, len(mailer.reference))
	}
	if _, err := db.Exec(`DROP TRIGGER reject_delivery_status`); err != nil {
		t.Fatal(err)
	}
	invitations, err := auth.ListManagedWorkspaceInvitations(ctx, actor)
	if err != nil || len(invitations) != 1 || !invitations[0].DeliveryUnknown {
		t.Fatalf("lost status write: invitations=%v error=%v", invitations, err)
	}
	invitationID := id.EncodeKey(id.TypeManagedWorkspaceInvitation, invitations[0].ID)
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"check_delivery"}, "invitation_id": {invitationID}}
	invalidCSRF := url.Values{"csrf": {"invalid"}, "action": {"check_delivery"}, "invitation_id": {invitationID}}
	if response := request(handler, http.MethodPost, path, invalidCSRF, cookies, nil); response.Code != http.StatusForbidden || mailer.lookups != 0 {
		t.Fatalf("invalid CSRF: HTTP %d, lookups %d", response.Code, mailer.lookups)
	}
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Provider acceptance could not be confirmed") {
		t.Fatalf("missing provider record: HTTP %d", response.Code)
	}
	mailer.lookupErr = errors.New("provider unavailable")
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Provider acceptance could not be confirmed") {
		t.Fatalf("provider error: HTTP %d", response.Code)
	}
	invitations, err = auth.ListManagedWorkspaceInvitations(ctx, actor)
	if err != nil || len(invitations) != 1 || !invitations[0].DeliveryUnknown {
		t.Fatalf("inconclusive lookup changed status: invitations=%v error=%v", invitations, err)
	}
	mailer.lookupErr, mailer.accepted = nil, true
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "The provider accepted the invitation email") || mailer.sends != 1 {
		t.Fatalf("confirmed lookup: HTTP %d, sends %d", response.Code, mailer.sends)
	}
	invitations, err = auth.ListManagedWorkspaceInvitations(ctx, actor)
	if err != nil || len(invitations) != 1 || invitations[0].DeliveryUnknown || invitations[0].DeliveryFailed {
		t.Fatalf("confirmed status: invitations=%v error=%v", invitations, err)
	}
}
