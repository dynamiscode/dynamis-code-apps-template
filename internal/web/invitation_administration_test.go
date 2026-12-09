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

func TestInvitationCreateErrorPreservesDraftWithoutJavaScript(t *testing.T) {
	web, auth, workspace, owner, _ := testWebWithMFARawDB(t, 10, false)
	actor, err := auth.Authorize(context.Background(), owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	role := fixtureWorkspaceRole(t, auth, actor)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	response := request(web.Routes(), http.MethodPost, path, url.Values{
		"csrf": {csrf}, "action": {"create"}, "email": {"draft@example.com"},
		"role": {"admin"}, "role_ids": {string(role)}, "lifetime": {"43201"},
	}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `value="draft@example.com"`) || !strings.Contains(body, `value="43201"`) || !regexp.MustCompile(`(?s)<option value="admin"[^>]*selected`).MatchString(body) || !regexp.MustCompile(`(?s)<input[^>]*name="role_ids"[^>]*value="`+regexp.QuoteMeta(string(role))+`"[^>]*checked`).MatchString(body) || !strings.Contains(body, "data-dirty-on-load") {
		t.Fatalf("invalid invitation did not preserve the draft: status %d, body %s", response.Code, body)
	}
}

func TestInvitationCreateFailurePreservesDraftWithoutJavaScript(t *testing.T) {
	web, auth, workspace, owner, _ := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	role := fixtureWorkspaceRole(t, auth, actor)
	if _, err := auth.CreateInvitation(ctx, actor, "duplicate@example.com", identity.Admin, time.Hour, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	response := request(web.Routes(), http.MethodPost, path, url.Values{
		"csrf": {csrf}, "action": {"create"}, "email": {"duplicate@example.com"},
		"role": {"admin"}, "role_ids": {string(role)}, "lifetime": {"120"},
	}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `value="duplicate@example.com"`) || !strings.Contains(body, `value="120"`) || !regexp.MustCompile(`(?s)<option value="admin"[^>]*selected`).MatchString(body) || !regexp.MustCompile(`(?s)<input[^>]*name="role_ids"[^>]*value="`+regexp.QuoteMeta(string(role))+`"[^>]*checked`).MatchString(body) {
		t.Fatalf("failed invitation did not preserve the draft: status %d, body %s", response.Code, body)
	}
}

func TestInvitationCreateOnlyInvalidDraftDoesNotRevealInvitations(t *testing.T) {
	web, auth, workspace, _, db := testWebWithMFARawDB(t, 10, false)
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,'creator',1,'Creator','[]','[{"Permission":"invitations:create"}]'), (?,'offered',1,'Offered','[]','[]')`, workspace, workspace); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('creator-draft@example.com',?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, user, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'creator')`, workspace, member); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, user)
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	response := request(web.Routes(), http.MethodPost, path, url.Values{
		"csrf": {csrf}, "action": {"create"}, "email": {"draft@example.com"},
		"role": {"member"}, "role_ids": {"offered"}, "lifetime": {"43201"},
	}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `value="draft@example.com"`) || !strings.Contains(body, `value="43201"`) || !regexp.MustCompile(`(?s)<input[^>]*name="role_ids"[^>]*value="offered"[^>]*checked`).MatchString(body) || strings.Contains(body, `id="invitation-list-title"`) || strings.Contains(body, "Copy this invitation link") {
		t.Fatalf("create-only invalid draft was lost or exposed invitation details: status %d, body %s", response.Code, body)
	}
}

func TestInvitationRevocationRequiresConfirmation(t *testing.T) {
	web, auth, workspace, owner, _ := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, actor, "revoke@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	form := url.Values{"csrf": {csrf}, "action": {"revoke"}, "invitation_id": {invitation.ID.String()}}
	request(web.Routes(), http.MethodPost, path, form, cookies, nil)
	if _, err := auth.InvitationForSecret(ctx, invitation.Secret); err != nil {
		t.Fatalf("unconfirmed revocation invalidated invitation: %v", err)
	}
	form.Set("confirm_revoke", "yes")
	response := request(web.Routes(), http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("confirmed revocation status = %d", response.Code)
	}
	if _, err := auth.InvitationForSecret(ctx, invitation.Secret); err == nil {
		t.Fatal("revoked invitation remains usable")
	}
}

func TestExpiredInvitationCanBeResent(t *testing.T) {
	web, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, actor, "expired@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE invitations SET expires_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), invitation.ID); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	page := request(web.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "<td>expired</td>") || !strings.Contains(page.Body.String(), `value="resend"`) {
		t.Fatalf("expired invitation is not available to resend: status %d", page.Code)
	}
	response := request(web.Routes(), http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"resend"}, "invitation_id": {invitation.ID.String()}}, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "/invitations/") {
		t.Fatalf("resend did not return a new invitation link: status %d", response.Code)
	}
	if _, err := auth.InvitationForSecret(ctx, invitation.Secret); err == nil {
		t.Fatal("old invitation link remains usable after resend")
	}
}
