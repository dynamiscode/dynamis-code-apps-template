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
)

func TestManagedInvitationHandoffExpiryAndBindingRecovery(t *testing.T) {
	for _, scenario := range []string{"expired handoff", "wrong binding"} {
		t.Run(scenario, func(t *testing.T) {
			web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
			ctx := context.Background()
			actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
			if err != nil {
				t.Fatal(err)
			}
			invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			handler := web.Routes()
			path := "/managed-invitations/" + invitation.Secret
			started := request(handler, http.MethodGet, path, nil, nil, nil)
			cookies := []*http.Cookie{responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding")}
			if scenario == "expired handoff" {
				if _, err := db.Exec(`UPDATE managed_workspace_invitation_handoffs SET expires_at = ? WHERE invitation_id = ?`, "2000-01-01T00:00:00Z", invitation.ID); err != nil {
					t.Fatal(err)
				}
			} else {
				cookies[1].Value = "wrong-binding"
			}
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				response := request(handler, method, managedInvitationContinuePath, nil, cookies, nil)
				if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), invitation.Secret) || strings.Contains(response.Body.String(), "recipient@example.com") {
					t.Fatalf("%s invalid handoff status = %d or leaked invitation details", method, response.Code)
				}
			}
			restarted := request(handler, http.MethodGet, path, nil, nil, nil)
			if restarted.Code != http.StatusSeeOther || restarted.Header().Get("Location") != managedInvitationContinuePath {
				t.Fatalf("restart status = %d", restarted.Code)
			}
			fresh := []*http.Cookie{responseCookie(restarted, "managed_invitation_handoff"), responseCookie(restarted, "managed_invitation_binding")}
			if response := request(handler, http.MethodGet, managedInvitationContinuePath, nil, fresh, nil); response.Code != http.StatusOK {
				t.Fatalf("fresh handoff status = %d", response.Code)
			}
		})
	}
}

func TestExpiredManagedInvitationHasSafeExit(t *testing.T) {
	web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := web.Routes()
	path := "/managed-invitations/" + invitation.Secret
	started := request(handler, http.MethodGet, path, nil, nil, nil)
	if started.Code != http.StatusSeeOther {
		t.Fatalf("starting handoff status = %d", started.Code)
	}
	cookies := []*http.Cookie{responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding")}
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET expires_at = ? WHERE id = ?`, "2000-01-01T00:00:00Z", invitation.ID); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{path, managedInvitationContinuePath} {
		response := request(handler, http.MethodGet, target, nil, cookies, nil)
		assertManagedInvitationUnavailableExit(t, response, invitation.Secret, cookies[0].Value, cookies[1].Value, workspace.String())
	}
}

func assertManagedInvitationUnavailableExit(t *testing.T, response *httptest.ResponseRecorder, secrets ...string) {
	t.Helper()
	body := response.Body.String()
	if response.Code != http.StatusNotFound || !strings.Contains(body, "This invitation is unavailable.") ||
		!strings.Contains(body, `<a class="btn btn-outline btn-sm" href="/">Home</a>`) ||
		response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("unavailable invitation status = %d or missing safe exit and privacy headers", response.Code)
	}
	for _, secret := range append(secrets, "recipient@example.com", "Invited by Example") {
		if strings.Contains(body, secret) {
			t.Fatal("unavailable invitation leaked private details")
		}
	}
}

func TestManagedInvitationWrongAccountCanRetry(t *testing.T) {
	web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var recipient identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, email_verified_at, created_at) VALUES (?, ?, ?) RETURNING id`, "recipient@example.com", now, now).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	wrong, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	right, err := auth.CreateSession(ctx, recipient, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := func(session identity.NewSession) []*http.Cookie {
		return []*http.Cookie{{Name: "managed_invitation_handoff", Value: handoff.Token}, {Name: "managed_invitation_binding", Value: handoff.Binding}, {Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	}
	handler := web.Routes()
	page := request(handler, http.MethodGet, managedInvitationContinuePath, nil, cookies(wrong), nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "Invited by Example") || !strings.Contains(page.Body.String(), "If this is the wrong account") {
		t.Fatalf("wrong account page status = %d or missing recovery", page.Code)
	}
	for _, action := range []string{"accept", "decline"} {
		response := request(handler, http.MethodPost, managedInvitationContinuePath, url.Values{"csrf": {wrong.CSRFSecret}, "action": {action}, "name": {"Child"}}, cookies(wrong), nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("wrong account %s status = %d", action, response.Code)
		}
	}
	response := request(handler, http.MethodPost, managedInvitationContinuePath, url.Values{"csrf": {right.CSRFSecret}, "action": {"accept"}, "name": {"Child"}, "locale": {"en"}}, cookies(right), nil)
	if response.Code != http.StatusSeeOther || !strings.HasPrefix(response.Header().Get("Location"), "/workspaces/") || strings.Contains(response.Header().Get("Location"), invitation.Secret) {
		t.Fatalf("invited account acceptance status = %d", response.Code)
	}
	for _, target := range []string{"/managed-invitations/" + invitation.Secret, managedInvitationContinuePath} {
		response := request(handler, http.MethodGet, target, nil, cookies(right), nil)
		assertManagedInvitationUnavailableExit(t, response, invitation.Secret, handoff.Token, handoff.Binding, right.Secret, workspace.String())
	}
}

func TestManagedRegistrationSessionFailurePreservesHandoff(t *testing.T) {
	web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, "new-recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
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
	if _, err := db.Exec(`CREATE TRIGGER reject_session BEFORE INSERT ON sessions BEGIN SELECT RAISE(FAIL, 'session unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	handler := web.Routes()
	path := "/managed-invitations/verify/" + proof.Secret
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "managed_registration_csrf")
	response := request(handler, http.MethodPost, path, url.Values{"csrf": {csrf.Value}, "password": {"new-recipient-password"}}, []*http.Cookie{csrf}, nil)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login?return_to=%2Fmanaged-invitations%2Fcontinue" {
		t.Fatalf("session failure recovery status = %d", response.Code)
	}
	fresh := []*http.Cookie{responseCookie(response, "managed_invitation_handoff"), responseCookie(response, "managed_invitation_binding")}
	if fresh[0].Value == "" || fresh[1].Value == "" {
		t.Fatal("session failure lost invitation handoff")
	}
	if _, err := db.Exec(`DROP TRIGGER reject_session`); err != nil {
		t.Fatal(err)
	}
	loginCookies, _ := loginWorkspaceUser(t, handler, "new-recipient@example.com", "new-recipient-password")
	fresh = append(fresh, loginCookies...)
	offer := request(handler, http.MethodGet, managedInvitationContinuePath, nil, fresh, nil)
	if offer.Code != http.StatusOK || !strings.Contains(offer.Body.String(), "Invited by Example") {
		t.Fatalf("offer after login status = %d", offer.Code)
	}
}

func TestManagedInvitationAuthorityLossCanBeRetried(t *testing.T) {
	web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var recipient identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, email_verified_at, created_at) VALUES (?, ?, ?) RETURNING id`, "recipient@example.com", now, now).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, recipient, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Member, workspace, owner.UserID); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "managed_invitation_handoff", Value: handoff.Token}, {Name: "managed_invitation_binding", Value: handoff.Binding}, {Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"accept"}, "name": {"Child"}, "locale": {"en"}}
	handler := web.Routes()
	refused := request(handler, http.MethodPost, managedInvitationContinuePath, form, cookies, nil)
	if refused.Code != http.StatusOK || !strings.Contains(refused.Body.String(), "sender no longer has authority") {
		t.Fatalf("authority loss status = %d or missing guidance", refused.Code)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Owner, workspace, owner.UserID); err != nil {
		t.Fatal(err)
	}
	accepted := request(handler, http.MethodPost, managedInvitationContinuePath, form, cookies, nil)
	if accepted.Code != http.StatusSeeOther || !strings.HasPrefix(accepted.Header().Get("Location"), "/workspaces/") {
		t.Fatalf("retry status = %d", accepted.Code)
	}
}
