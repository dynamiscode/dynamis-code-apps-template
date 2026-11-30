package identity

import (
	"context"
	"errors"
	"testing"
)

func TestConditionalCurrentMemberDoesNotProveDelegation(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	conditional := RoleGrant{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}}
	managerDraft := WorkspaceRoleDraft{Name: "Manager", Grants: []RoleGrant{{Permission: RolesCreate}, conditional}}
	change := RoleChange{Kind: RoleChangeCreate, Draft: managerDraft}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("manager role = %v, %v", roles, err)
	}
	managerID := insertUser(t, service, db, "conditional-manager@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, managerID, Member)
	member := memberIDFor(t, service, owner, managerID)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{roles[0].ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, managerID, bootstrap.WorkspaceID, RolesCreate)
	delegated := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{Name: "Delegated", Grants: []RoleGrant{conditional}}}
	if _, err := service.PreviewWorkspaceRoleChange(ctx, manager, delegated, RoleImpactQuery{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("same current-member condition delegated = %v", err)
	}
	managerDraft.Grants = append(managerDraft.Grants, RoleGrant{Permission: "clients:read"})
	change = RoleChange{Kind: RoleChangeUpdate, RoleID: roles[0].ID, ExpectedVersion: roles[0].Version, Draft: managerDraft}
	preview, err = service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PreviewWorkspaceRoleChange(ctx, manager, delegated, RoleImpactQuery{}); err != nil {
		t.Fatalf("unconditional authority should cover conditional delegation: %v", err)
	}
}
