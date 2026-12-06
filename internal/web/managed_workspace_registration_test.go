package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedWorkspaceNewRecipientRegistrationJourney(t *testing.T) {
	mailer := &recordingMailer{}
	webHandler, auth, workspace, owner := testWebRaw(t, 10, mailer)
	webHandler.publicURL = "https://example.test"
	handler := webHandler.Routes()
	actor, err := auth.Authorize(context.Background(), owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(context.Background(), actor, "new-recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	started := request(handler, http.MethodGet, "/managed-invitations/"+invitation.Secret, nil, nil, nil)
	cookies := []*http.Cookie{responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding")}
	page := request(handler, http.MethodGet, managedInvitationContinuePath, nil, cookies, nil)
	if strings.Contains(page.Body.String(), "Invited by Example") {
		t.Fatal("unverified visitor saw the offer")
	}
	csrf := responseCookie(page, "managed_invitation_csrf")
	cookies = append(cookies, csrf)
	verification := request(handler, http.MethodPost, managedInvitationContinuePath, url.Values{"csrf": {csrf.Value}, "action": {"register"}}, cookies, nil)
	if verification.Code != http.StatusOK {
		t.Fatalf("verification request = %d", verification.Code)
	}
	match := regexp.MustCompile(`/managed-invitations/verify/([A-Za-z0-9_-]+)`).FindStringSubmatch(mailer.body)
	if len(match) != 2 {
		t.Fatalf("verification link not sent: %q", mailer.body)
	}
	proofPage := request(handler, http.MethodGet, match[0], nil, nil, nil)
	registrationCSRF := responseCookie(proofPage, "managed_registration_csrf")
	registered := request(handler, http.MethodPost, match[0], url.Values{"csrf": {registrationCSRF.Value}, "password": {"new-recipient-password"}}, []*http.Cookie{registrationCSRF}, nil)
	if registered.Code != http.StatusSeeOther || registered.Header().Get("Location") != managedInvitationContinuePath {
		t.Fatalf("registration = %d, location %q", registered.Code, registered.Header().Get("Location"))
	}
	registeredCookies := []*http.Cookie{responseCookie(registered, "session"), responseCookie(registered, "csrf"), responseCookie(registered, "managed_invitation_handoff"), responseCookie(registered, "managed_invitation_binding")}
	offer := request(handler, http.MethodGet, managedInvitationContinuePath, nil, registeredCookies, nil)
	if offer.Code != http.StatusOK || !strings.Contains(offer.Body.String(), "Invited by Example") {
		t.Fatalf("verified offer = %d", offer.Code)
	}
	accepted := request(handler, http.MethodPost, managedInvitationContinuePath, url.Values{"csrf": {registeredCookies[1].Value}, "action": {"accept"}, "name": {"New recipient workspace"}, "locale": {"en"}}, registeredCookies, nil)
	if accepted.Code != http.StatusSeeOther || !strings.HasPrefix(accepted.Header().Get("Location"), "/workspaces/") {
		t.Fatalf("acceptance = %d, location %q", accepted.Code, accepted.Header().Get("Location"))
	}
}
