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

func TestInvitationCapacityFeedbackAndRetry(t *testing.T) {
	for _, handoff := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "handoff"}[handoff], func(t *testing.T) {
			web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
			handler := web.Routes()
			ctx := context.Background()
			actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
			if err != nil {
				t.Fatal(err)
			}
			invitation, err := auth.CreateInvitation(ctx, actor, "recipient@example.com", identity.Admin, time.Hour, identity.AuditContext{})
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
			cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
			path := "/invitations/" + invitation.Secret
			if handoff {
				binding, err := auth.BeginInvitationReturn(ctx, invitation.Secret)
				if err != nil {
					t.Fatal(err)
				}
				cookies = append(cookies, &http.Cookie{Name: "invitation_handoff", Value: binding.Token}, &http.Cookie{Name: "invitation_handoff_binding", Value: binding.Binding})
				path = invitationContinuePath
			}
			if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 1)`, workspace); err != nil {
				t.Fatal(err)
			}
			wrong, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			wrongCookies := []*http.Cookie{{Name: "session", Value: wrong.Secret}, {Name: "csrf", Value: wrong.CSRFSecret}}
			if handoff {
				wrongCookies = append(wrongCookies, cookies[2:]...)
			}
			wrongBody := request(handler, http.MethodPost, path, url.Values{"csrf": {wrong.CSRFSecret}, "action": {"accept"}}, wrongCookies, nil).Body.String()
			if strings.Contains(wrongBody, "Membership capacity has been reached") || strings.Contains(wrongBody, "Capacity cannot be verified") {
				t.Fatal("capacity disclosed to wrong account")
			}
			post := func() string {
				return request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"accept"}}, cookies, nil).Body.String()
			}
			if _, err := db.Exec(`UPDATE users SET email_verified_at = NULL WHERE id = ?`, recipient); err != nil {
				t.Fatal(err)
			}
			if body := post(); strings.Contains(body, "Membership capacity has been reached") || strings.Contains(body, "Capacity cannot be verified") {
				t.Fatal("capacity disclosed before email verification")
			}
			if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, now, recipient); err != nil {
				t.Fatal(err)
			}
			if body := post(); !strings.Contains(body, "Membership capacity has been reached") || strings.Contains(body, "remaining") {
				t.Fatalf("capacity feedback missing or disclosing: %s", body)
			}
			if _, err := db.Exec(`DELETE FROM managed_workspace_capacity_revision WHERE id = 1`); err != nil {
				t.Fatal(err)
			}
			if body := post(); !strings.Contains(body, "Capacity cannot be verified") {
				t.Fatalf("uncertainty feedback missing: %s", body)
			}
			if _, err := db.Exec(`INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = 2 WHERE workspace_id = ?`, workspace); err != nil {
				t.Fatal(err)
			}
			response := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"accept"}}, cookies, nil)
			if response.Code != http.StatusSeeOther {
				t.Fatalf("invitation retry = %d: %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestVerifiedInvitationRegistrationCapacityRetry(t *testing.T) {
	web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, actor, "new@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 1)`, workspace); err != nil {
		t.Fatal(err)
	}
	handler := web.Routes()
	path := "/invitations/" + proof.Secret + "/verify"
	page := request(handler, http.MethodGet, path, nil, nil, nil)
	csrf := responseCookie(page, "invitation_csrf")
	cookies := []*http.Cookie{csrf}
	post := func() *httptest.ResponseRecorder {
		return request(handler, http.MethodPost, path, url.Values{"csrf": {csrf.Value}, "password": {"long-enough-password"}}, cookies, nil)
	}
	if response := post(); !strings.Contains(response.Body.String(), "Membership capacity has been reached") {
		t.Fatalf("capacity feedback missing: %s", response.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM managed_workspace_capacity_revision WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if response := post(); !strings.Contains(response.Body.String(), "Capacity cannot be verified") {
		t.Fatalf("uncertainty feedback missing: %s", response.Body.String())
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = 2 WHERE workspace_id = ?`, workspace); err != nil {
		t.Fatal(err)
	}
	if response := post(); response.Code != http.StatusSeeOther {
		t.Fatalf("registration retry = %d: %s", response.Code, response.Body.String())
	}
}
