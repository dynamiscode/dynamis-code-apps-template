package identity

import (
	"context"
	"errors"
	"testing"
)

func TestConditionalGrantsFailClosedAndIndependentGrantAllows(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	user := insertUser(t, service, db, "conditional@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Member)
	member := memberIDFor(t, service, owner, user)
	if _, err := service.Authorize(ctx, user, bootstrap.WorkspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless authorization = %v", err)
	}
	change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{Name: "Conditional", Grants: []RoleGrant{{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}}}}}
	apply := func(change RoleChange) {
		t.Helper()
		preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	apply(change)
	roles, err := service.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	parent := roles[0]
	apply(RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{Name: "Inherited", ParentIDs: []WorkspaceRoleID{parent.ID}}})
	roles, err = service.ListWorkspaceRoles(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	var child WorkspaceRole
	for _, role := range roles {
		if role.Name == "Inherited" {
			child = role
		}
	}
	if child.ID == "" {
		t.Fatal("inherited role missing")
	}
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{child.ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authorize(ctx, user, bootstrap.WorkspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("conditional grant without resource context = %v", err)
	}
	parent.Grants = append(parent.Grants, RoleGrant{Permission: "clients:read"})
	apply(RoleChange{Kind: RoleChangeUpdate, RoleID: parent.ID, ExpectedVersion: parent.Version, Draft: parent.WorkspaceRoleDraft})
	if _, err := service.Authorize(ctx, user, bootstrap.WorkspaceID, "clients:read"); err != nil {
		t.Fatalf("unconditional OR grant denied: %v", err)
	}
	parent, err = service.GetWorkspaceRole(ctx, owner, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	parent.Grants = []RoleGrant{{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}}}
	apply(RoleChange{Kind: RoleChangeUpdate, RoleID: parent.ID, ExpectedVersion: parent.Version, Draft: parent.WorkspaceRoleDraft})
	if _, err := service.Authorize(ctx, user, bootstrap.WorkspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("removed inherited grant still authorizes: %v", err)
	}
}

func TestAdminTokenCannotExceedScope(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	user := insertUser(t, service, db, "admin-token@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Admin)
	admin := mustAuthorize(t, service, user, bootstrap.WorkspaceID, RolesRead)
	token, err := service.CreateAPIToken(ctx, admin, "limited admin", []Permission{RolesRead}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateAPIToken(ctx, token.Secret, RolesCreate, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin token exceeded scope: %v", err)
	}
}
