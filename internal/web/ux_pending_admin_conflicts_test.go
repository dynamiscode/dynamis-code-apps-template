package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestAdminRoleStaleDraftIsRetained(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	role := fixtureWorkspaceRole(t, auth, principal, identity.WorkspaceRead)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/roles/" + string(role)
	response := request(handler, http.MethodPost, path, url.Values{
		"csrf": {csrf}, "kind": {"update"}, "role_id": {string(role)}, "version": {"0"},
		"name": {"Unsaved role name"}, "action": {"preview"},
	}, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "This preview is out of date") || !strings.Contains(response.Body.String(), "Unsaved role name") {
		t.Fatalf("stale role status = %d or missing draft recovery", response.Code)
	}
}

func TestAdminMemberAndOwnershipDenialDoNotChangeOwner(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.MembersRead)
	members, err := auth.ListMembers(ctx, principal)
	if err != nil || len(members) != 1 {
		t.Fatal("owner membership missing")
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	base := "/workspaces/" + workspace.String()
	remove := request(handler, http.MethodPost, base+"/settings/members", url.Values{
		"csrf": {csrf}, "action": {"remove"}, "member_id": {members[0].ID.String()}, "confirm_remove": {"yes"},
	}, cookies, nil)
	if remove.Code != http.StatusUnprocessableEntity {
		t.Fatalf("owner removal status = %d", remove.Code)
	}
	member := writeOnlySession(t, auth, owner, identity.WorkspaceRead)
	memberCookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	transfer := request(handler, http.MethodPost, base+"/ownership", url.Values{
		"csrf": {member.CSRFSecret}, "action": {"propose"}, "member_id": {members[0].ID.String()}, "confirm": {"yes"}, "password": {"long-enough-password"},
	}, memberCookies, nil)
	if transfer.Code != http.StatusConflict {
		t.Fatalf("non-owner transfer status = %d", transfer.Code)
	}
	if _, err := auth.Authorize(ctx, owner.UserID, workspace, identity.OwnershipTransfer); err != nil {
		t.Fatal("denied actions changed ownership")
	}
}
