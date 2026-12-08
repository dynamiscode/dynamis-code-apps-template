package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func TestManagedInvitationDraftAndRevocation(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	ctx := context.Background()
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces"
	draft := url.Values{"csrf": {csrf}, "action": {"review"}, "email": {"draft@example.com"}, "limits_exercise": {"yes"}}
	review := request(handler, http.MethodPost, path, draft, cookies, nil)
	if review.Code != http.StatusOK || !strings.Contains(review.Body.String(), "draft@example.com") || !strings.Contains(review.Body.String(), "management allowed") {
		t.Fatalf("review did not preserve draft: status %d", review.Code)
	}
	draft.Set("action", "edit")
	edited := request(handler, http.MethodPost, path, draft, cookies, nil)
	if edited.Code != http.StatusOK || !strings.Contains(edited.Body.String(), "draft@example.com") || !strings.Contains(edited.Body.String(), `name="limits_exercise" value="yes" checked`) {
		t.Fatalf("edit did not restore draft: status %d", edited.Code)
	}
	draft.Set("action", "send")
	draft.Set("email", "not-an-email")
	failed := request(handler, http.MethodPost, path, draft, cookies, nil)
	if failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), "The invitation could not be created") || !strings.Contains(failed.Body.String(), "not-an-email") || !strings.Contains(failed.Body.String(), "management allowed") {
		t.Fatalf("failed send did not preserve draft: status %d", failed.Code)
	}

	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "revoke@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {csrf}, "action": {"revoke"}, "invitation_id": {id.EncodeKey(id.TypeManagedWorkspaceInvitation, invitation.ID)}}
	unconfirmed := request(handler, http.MethodPost, path, form, cookies, nil)
	if unconfirmed.Code != http.StatusOK || !strings.Contains(unconfirmed.Body.String(), "revoking this invitation makes its link unusable") {
		t.Fatalf("missing confirmation warning: status %d", unconfirmed.Code)
	}
	other, err := auth.CreateWorkspace(ctx, principal, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherPrincipal := mustPrincipal(t, auth, owner.UserID, other, identity.InvitationsManage)
	foreign, err := auth.CreateManagedWorkspaceInvitation(ctx, otherPrincipal, "foreign@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	foreignRevoke := url.Values{"csrf": {csrf}, "action": {"revoke"}, "invitation_id": {id.EncodeKey(id.TypeManagedWorkspaceInvitation, foreign.ID)}, "confirm_revoke": {"yes"}}
	if got := request(handler, http.MethodPost, path, foreignRevoke, cookies, nil); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "The invitation action could not be completed") {
		t.Fatalf("foreign revoke did not fail safely: status %d", got.Code)
	}
	if got := request(handler, http.MethodGet, "/managed-invitations/"+foreign.Secret, nil, nil, nil); got.Code != http.StatusSeeOther {
		t.Fatalf("foreign invitation invalidated: status %d", got.Code)
	}
	started := request(handler, http.MethodGet, "/managed-invitations/"+invitation.Secret, nil, nil, nil)
	if started.Code != http.StatusSeeOther {
		t.Fatalf("unconfirmed revoke invalidated invitation: status %d", started.Code)
	}
	handoffCookies := []*http.Cookie{responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding")}
	form.Set("confirm_revoke", "yes")
	form.Set("csrf", "invalid")
	if got := request(handler, http.MethodPost, path, form, cookies, nil); got.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF revoke = %d", got.Code)
	}
	if got := request(handler, http.MethodGet, "/managed-invitations/"+invitation.Secret, nil, nil, nil); got.Code != http.StatusSeeOther {
		t.Fatalf("invalid CSRF revoke invalidated invitation: status %d", got.Code)
	}
	form.Set("csrf", csrf)
	if got := request(handler, http.MethodPost, path, form, cookies, nil); got.Code != http.StatusOK {
		t.Fatalf("confirmed revoke = %d", got.Code)
	}
	if got := request(handler, http.MethodGet, "/managed-invitations/"+invitation.Secret, nil, nil, nil); got.Code != http.StatusNotFound {
		t.Fatalf("revoked invitation still available: status %d", got.Code)
	}
	if got := request(handler, http.MethodGet, managedInvitationContinuePath, nil, handoffCookies, nil); got.Code != http.StatusNotFound {
		t.Fatalf("revoked handoff still available: status %d", got.Code)
	}
}

func TestManagedInvitationControlsDenyNonManagers(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "private@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	member := writeOnlySession(t, auth, owner, "invitations:read", "invitations:create", "invitations:resend", "invitations:delete")
	cookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces"
	for _, action := range []string{"", "send", "resend", "revoke"} {
		method := http.MethodPost
		if action == "" {
			method = http.MethodGet
		}
		form := url.Values{"csrf": {member.CSRFSecret}, "action": {action}, "email": {"other@example.com"}, "invitation_id": {id.EncodeKey(id.TypeManagedWorkspaceInvitation, invitation.ID)}, "confirm_revoke": {"yes"}}
		response := request(handler, method, path, form, cookies, nil)
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "private@example.com") {
			t.Fatalf("non-manager %q: status %d", action, response.Code)
		}
	}
	if got := request(handler, http.MethodGet, "/managed-invitations/"+invitation.Secret, nil, nil, nil); got.Code != http.StatusSeeOther {
		t.Fatalf("non-manager changed invitation: status %d", got.Code)
	}
}
