package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestInvitationContinuationUnavailableAfterRevocationOrExpiry(t *testing.T) {
	for _, scenario := range []string{"revoked", "invitation expired", "handoff expired", "wrong binding"} {
		t.Run(scenario, func(t *testing.T) {
			web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
			ctx := context.Background()
			const workspaceName = "Private Invitation Workspace"
			if _, err := db.Exec(`UPDATE workspaces SET name = ? WHERE id = ?`, workspaceName, workspace); err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
			if err != nil {
				t.Fatal(err)
			}
			invitation, err := auth.CreateInvitation(ctx, actor, "recipient@example.com", identity.Admin, time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			handoff, err := auth.BeginInvitationReturn(ctx, invitation.Secret)
			if err != nil {
				t.Fatal(err)
			}
			session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "revoked":
				if err := auth.RevokeInvitation(ctx, actor, invitation.ID, identity.AuditContext{}); err != nil {
					t.Fatal(err)
				}
			case "invitation expired":
				if _, err := db.Exec(`UPDATE invitations SET expires_at = ? WHERE id = ?`, "2000-01-01T00:00:00Z", invitation.ID); err != nil {
					t.Fatal(err)
				}
			case "handoff expired":
				if _, err := db.Exec(`UPDATE invitation_return_handoffs SET expires_at = ? WHERE invitation_id = ?`, "2000-01-01T00:00:00Z", invitation.ID); err != nil {
					t.Fatal(err)
				}
			case "wrong binding":
				handoff.Binding = "incorrect-binding"
			}
			if scenario == "revoked" || scenario == "invitation expired" {
				response := request(web.Routes(), http.MethodGet, "/invitations/"+invitation.Secret, nil, nil, nil)
				if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), workspaceName) || strings.Contains(response.Body.String(), "recipient@example.com") {
					t.Fatalf("unavailable invitation = %d, invitation details leaked", response.Code)
				}
			}
			cookies := []*http.Cookie{
				{Name: "invitation_handoff", Value: handoff.Token},
				{Name: "invitation_handoff_binding", Value: handoff.Binding},
				{Name: "session", Value: session.Secret},
				{Name: "csrf", Value: session.CSRFSecret},
			}
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				response := request(web.Routes(), method, invitationContinuePath, url.Values{"csrf": {session.CSRFSecret}}, cookies, nil)
				body := response.Body.String()
				if response.Code != http.StatusNotFound || !strings.Contains(body, "This invitation link is unavailable.") || strings.Contains(body, "recipient@example.com") || strings.Contains(body, invitation.Secret) || strings.Contains(body, workspaceName) {
					t.Fatalf("%s unavailable continuation = %d, invitation details leaked", method, response.Code)
				}
				if response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("Referrer-Policy") != "no-referrer" {
					t.Fatalf("%s unavailable continuation missing privacy headers", method)
				}
			}
		})
	}
}

func TestInvitationContinuationWrongAccountCanRetryWithInvitedAccount(t *testing.T) {
	web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, actor, "recipient@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginInvitationReturn(ctx, invitation.Secret)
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
	post := func(session identity.NewSession) *http.Response {
		cookies := []*http.Cookie{
			{Name: "invitation_handoff", Value: handoff.Token}, {Name: "invitation_handoff_binding", Value: handoff.Binding},
			{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret},
		}
		return request(web.Routes(), http.MethodPost, invitationContinuePath, url.Values{"csrf": {session.CSRFSecret}}, cookies, nil).Result()
	}
	if response := post(wrong); response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("wrong account status = %d", response.StatusCode)
	}
	response := post(right)
	if response.StatusCode != http.StatusSeeOther || strings.Contains(response.Header.Get("Location"), invitation.Secret) {
		t.Fatalf("invited account status = %d, raw secret exposed=%v", response.StatusCode, strings.Contains(response.Header.Get("Location"), invitation.Secret))
	}
	if response := post(right); response.StatusCode != http.StatusNotFound {
		t.Fatalf("consumed handoff status = %d", response.StatusCode)
	}
}
