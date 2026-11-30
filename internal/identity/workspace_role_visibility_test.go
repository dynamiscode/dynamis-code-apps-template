package identity

import (
	"context"
	"testing"
)

func TestWriteOnlyRoleAssignmentConcealsTarget(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	for _, draft := range []WorkspaceRoleDraft{
		{Name: "Assigner", Grants: []RoleGrant{{Permission: RolesAssign}}},
		{Name: "Empty"},
	} {
		change := RoleChange{Kind: RoleChangeCreate, Draft: draft}
		preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	roles, err := service.ListWorkspaceRoles(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	var assignerRole, emptyRole WorkspaceRoleID
	for _, role := range roles {
		if role.Name == "Assigner" {
			assignerRole = role.ID
		}
		if role.Name == "Empty" {
			emptyRole = role.ID
		}
	}
	if assignerRole == "" || emptyRole == "" {
		t.Fatal("roles missing")
	}
	managerID := insertUser(t, service, db, "write-only@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, managerID, Member)
	managerMember := memberIDFor(t, service, owner, managerID)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, managerMember, []WorkspaceRoleID{assignerRole}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, managerID, bootstrap.WorkspaceID, RolesAssign)
	targetID := insertUser(t, service, db, "target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, targetID, Member)
	target := memberIDFor(t, service, owner, targetID)
	adminID := insertUser(t, service, db, "hidden-admin@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, adminID, Admin)
	admin := memberIDFor(t, service, owner, adminID)
	for _, id := range []MemberID{target, admin, MemberID(999999999)} {
		if err := service.SetMemberWorkspaceRoles(ctx, manager, id, []WorkspaceRoleID{emptyRole}, AuditContext{}); err != nil {
			t.Fatalf("write-only assignment returned target-specific error: %v", err)
		}
	}
	assigned, err := service.ListMemberWorkspaceRoles(ctx, owner, target)
	if err != nil || len(assigned) != 1 || assigned[0] != emptyRole {
		t.Fatalf("permitted assignment = %v, %v", assigned, err)
	}
	assigned, err = service.ListMemberWorkspaceRoles(ctx, owner, admin)
	if err != nil || len(assigned) != 0 {
		t.Fatalf("unauthorized admin assignment = %v, %v", assigned, err)
	}
}
