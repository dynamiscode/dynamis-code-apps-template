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

func TestMemberCreateAndDeleteUseIndependentGrantsWithoutRead(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	for _, draft := range []WorkspaceRoleDraft{
		{Name: "Manager", Grants: []RoleGrant{{Permission: MembersCreate}, {Permission: MembersDelete}, {Permission: WorkspaceRead}}},
		{Name: "Recipient", Grants: []RoleGrant{{Permission: WorkspaceRead}}},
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
	var managerRole, recipientRole WorkspaceRoleID
	for _, role := range roles {
		switch role.Name {
		case "Manager":
			managerRole = role.ID
		case "Recipient":
			recipientRole = role.ID
		}
	}
	if managerRole == "" || recipientRole == "" {
		t.Fatal("required roles missing")
	}
	managerID := insertUser(t, service, db, "member-manager@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, managerID, Member)
	managerMember := memberIDFor(t, service, owner, managerID)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, managerMember, []WorkspaceRoleID{managerRole}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, managerID, bootstrap.WorkspaceID, MembersCreate)
	if _, err := service.Authorize(ctx, managerID, bootstrap.WorkspaceID, MembersRead); err == nil {
		t.Fatal("write-only manager unexpectedly has member read")
	}
	recipientID := insertUser(t, service, db, "new-member@example.com")
	if err := service.AddMember(ctx, manager, recipientID, Member, AuditContext{}, recipientRole); err != nil {
		t.Fatalf("delegable member creation = %v", err)
	}
	for _, id := range []UserID{recipientID, UserID(999999999)} {
		if err := service.AddMember(ctx, manager, id, Member, AuditContext{}, recipientRole); err != nil {
			t.Fatalf("write-only member creation disclosed target state: %v", err)
		}
	}
	recipient := memberIDFor(t, service, owner, recipientID)
	adminID := insertUser(t, service, db, "hidden-admin@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, adminID, Admin)
	admin := memberIDFor(t, service, owner, adminID)
	for _, id := range []MemberID{admin, MemberID(999999999), recipient} {
		if err := service.RemoveMember(ctx, manager, id, AuditContext{}); err != nil {
			t.Fatalf("write-only removal disclosed target state: %v", err)
		}
	}
	members, err := service.ListMembers(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	var adminPresent, recipientPresent bool
	for _, member := range members {
		adminPresent = adminPresent || member.UserID == adminID
		recipientPresent = recipientPresent || member.UserID == recipientID
	}
	if !adminPresent || recipientPresent {
		t.Fatalf("admin present = %v, recipient present = %v", adminPresent, recipientPresent)
	}
	history, err := service.ListAuditHistory(ctx, owner, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var denied bool
	for _, event := range history {
		denied = denied || (event.EventType == "workspace.member.denied" && event.Outcome == "denied")
	}
	if !denied {
		t.Fatal("membership denial was not audited")
	}
}
