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

func TestMemberRoleChoicesIncludeInheritedGrants(t *testing.T) {
	roles := []identity.WorkspaceRole{
		{ID: "base", WorkspaceRoleDraft: identity.WorkspaceRoleDraft{Name: "Base", Grants: []identity.RoleGrant{{Permission: identity.MembersRead}}}},
		{ID: "child", WorkspaceRoleDraft: identity.WorkspaceRoleDraft{Name: "Child", ParentIDs: []identity.WorkspaceRoleID{"base"}, Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead, Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}}}}},
	}
	choices := memberRoleChoices(roles, []identity.WorkspaceRoleID{"child", "missing"})
	if len(choices) != 3 || !choices[1].Selected || len(choices[1].Grants) != 2 || choices[1].Grants[1].Permission != identity.MembersRead || !choices[2].Selected || choices[2].Role.ID != "missing" {
		t.Fatalf("choices did not preserve selections and inherited grants: %+v", choices)
	}
}

func TestMemberWorkspaceRoleAssignment(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.RolesAssign)
	if err != nil {
		t.Fatal(err)
	}
	members, err := auth.ListMembers(ctx, principal)
	if err != nil || len(members) == 0 {
		t.Fatalf("members: %v", err)
	}
	for _, name := range []string{"First role", "Second role"} {
		change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: name}}
		impact, err := auth.PreviewWorkspaceRoleChange(ctx, principal, change, identity.RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := auth.ApplyWorkspaceRoleChange(ctx, principal, change, impact.PreviewToken, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	roles, err := auth.ListWorkspaceRoles(ctx, principal)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, role := range roles {
		if role.Name == "First role" || role.Name == "Second role" {
			ids = append(ids, string(role.ID))
		}
	}
	if len(ids) != 2 {
		t.Fatalf("roles = %v", roles)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/members"
	values := url.Values{"csrf": {session.CSRFSecret}, "member_id": {members[0].ID.String()}, "action": {"workspace_roles"}, "workspace_role": ids}
	response := request(handler, http.MethodPost, path, values, cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("assignment = %d: %s", response.Code, response.Body.String())
	}
	assigned, err := auth.ListMemberWorkspaceRoles(ctx, principal, members[0].ID)
	if err != nil || len(assigned) != 2 {
		t.Fatalf("assigned = %v, error %v", assigned, err)
	}
	page := request(handler, http.MethodGet, path+"?workspace_roles="+members[0].ID.String(), nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "First role") || !strings.Contains(page.Body.String(), "Second role") || !strings.Contains(page.Body.String(), "roleless-warning") {
		t.Fatalf("assignment page = %d: %s", page.Code, page.Body.String())
	}
	spanishCookies := append(cookies, &http.Cookie{Name: "locale", Value: "es"})
	spanish := request(handler, http.MethodGet, path+"?workspace_roles="+members[0].ID.String(), nil, spanishCookies, nil)
	if !strings.Contains(spanish.Body.String(), "Roles del espacio de trabajo") {
		t.Fatal("assignment page is not translated")
	}
	values["workspace_role"] = append(ids, "unknown-role")
	rejected := request(handler, http.MethodPost, path, values, cookies, nil)
	if rejected.Code < 400 || !strings.Contains(rejected.Body.String(), "unknown-role") || !strings.Contains(rejected.Body.String(), "First role") {
		t.Fatalf("rejected draft = %d: %s", rejected.Code, rejected.Body.String())
	}
	values.Set("csrf", "invalid")
	response = request(handler, http.MethodPost, path, values, cookies, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF = %d", response.Code)
	}
}

func TestRoleAssignerCanOpenMembersWithoutResourceRead(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	ctx := context.Background()
	ownerPrincipal, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name:   "Member reader",
		Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}, {Permission: identity.MembersRead}, {Permission: identity.RolesRead}, {Permission: identity.RolesAssign}},
	}}
	impact, err := auth.PreviewWorkspaceRoleChange(ctx, ownerPrincipal, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, ownerPrincipal, change, impact.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, ownerPrincipal)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	invitation, err := auth.CreateInvitation(ctx, ownerPrincipal, "reader@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	userID, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	members, err := auth.ListMembers(ctx, ownerPrincipal)
	if err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	for _, member := range members {
		if member.UserID == userID {
			memberID = member.ID
		}
	}
	if memberID == 0 {
		t.Fatal("invited member missing")
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, ownerPrincipal, memberID, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := auth.ChangeMemberRole(ctx, ownerPrincipal, memberID, identity.Member, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Authorize(ctx, userID, workspaceID, identity.ResourcesRead); err == nil {
		t.Fatal("member unexpectedly has legacy resource read")
	}
	session, err := auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/members"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "reader@example.com") {
		t.Fatalf("members page = %d: %s", page.Code, page.Body.String())
	}
	form := url.Values{"csrf": {session.CSRFSecret}, "order": {"email,role,id,created_at"}}
	response := request(handler, http.MethodPost, path+"/preferences/columns/order", form, cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("member column order = %d", response.Code)
	}
}

func TestMemberGuidanceDescribesAssignedRoles(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/members"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Other members receive access from assigned roles.") {
		t.Fatalf("member guidance = %d: %s", page.Code, page.Body.String())
	}
	spanishCookies := append(cookies, &http.Cookie{Name: "locale", Value: "es"})
	spanish := request(handler, http.MethodGet, path, nil, spanishCookies, nil)
	if spanish.Code != http.StatusOK || !strings.Contains(spanish.Body.String(), "Los demás miembros reciben acceso mediante los roles asignados.") {
		t.Fatalf("Spanish member guidance = %d: %s", spanish.Code, spanish.Body.String())
	}
}
