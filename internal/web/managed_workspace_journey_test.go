package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedWorkspaceBrowserJourney(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/managed-workspaces"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Workspace creation invitations") {
		t.Fatalf("management page = %d: %s", page.Code, page.Body.String())
	}
	review := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "email": {"owner@example.com"}}, cookies, nil)
	if review.Code != http.StatusOK || !strings.Contains(review.Body.String(), "Review this invitation") {
		t.Fatalf("review page = %d", review.Code)
	}
	sent := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"send"}, "email": {"owner@example.com"}}, cookies, nil)
	match := regexp.MustCompile(`/managed-invitations/([A-Za-z0-9_-]+)`).FindStringSubmatch(sent.Body.String())
	if sent.Code != http.StatusOK || len(match) != 2 || !strings.Contains(sent.Body.String(), "could not be delivered") {
		t.Fatalf("send page = %d, link=%v, delivery warning=%v", sent.Code, len(match) == 2, strings.Contains(sent.Body.String(), "could not be delivered"))
	}
	started := request(handler, http.MethodGet, match[0], nil, nil, nil)
	if started.Code != http.StatusSeeOther || strings.Contains(started.Header().Get("Location"), match[1]) {
		t.Fatalf("invitation handoff = %d location %q", started.Code, started.Header().Get("Location"))
	}
	cookies = append(cookies, responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding"))
	offer := request(handler, http.MethodGet, managedInvitationContinuePath, nil, cookies, nil)
	if offer.Code != http.StatusOK || !strings.Contains(offer.Body.String(), "Invited by Example") {
		t.Fatalf("offer = %d: %s", offer.Code, offer.Body.String())
	}
	accepted := request(handler, http.MethodPost, managedInvitationContinuePath, url.Values{"csrf": {session.CSRFSecret}, "action": {"accept"}, "name": {"New workspace"}, "locale": {"en"}}, cookies, nil)
	if accepted.Code != http.StatusSeeOther || !strings.HasPrefix(accepted.Header().Get("Location"), "/workspaces/") {
		t.Fatalf("accept = %d location %q body %s", accepted.Code, accepted.Header().Get("Location"), accepted.Body.String())
	}
}
