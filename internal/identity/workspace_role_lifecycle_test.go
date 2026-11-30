package identity

import (
	"context"
	"errors"
	"testing"
)

func TestWorkspaceRolePreviewStaleAndInheritanceCycle(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	create := func(name string) WorkspaceRole {
		t.Helper()
		change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{Name: name}}
		preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
			t.Fatal(err)
		}
		roles, err := service.ListWorkspaceRoles(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		for _, role := range roles {
			if role.Name == name {
				return role
			}
		}
		t.Fatalf("created role %q missing", name)
		return WorkspaceRole{}
	}
	first := create("First")
	pending := RoleChange{Kind: RoleChangeUpdate, RoleID: first.ID, ExpectedVersion: first.Version, Draft: WorkspaceRoleDraft{Name: "Changed"}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, pending, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	second := create("Second")
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, pending, preview.PreviewToken, AuditContext{}); !errors.Is(err, ErrRoleConflict) {
		t.Fatalf("stale preview = %v, want conflict", err)
	}
	link := RoleChange{Kind: RoleChangeUpdate, RoleID: first.ID, ExpectedVersion: first.Version, Draft: WorkspaceRoleDraft{Name: first.Name, ParentIDs: []WorkspaceRoleID{second.ID}}}
	preview, err = service.PreviewWorkspaceRoleChange(ctx, owner, link, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, link, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cycle := RoleChange{Kind: RoleChangeUpdate, RoleID: second.ID, ExpectedVersion: second.Version, Draft: WorkspaceRoleDraft{Name: second.Name, ParentIDs: []WorkspaceRoleID{first.ID}}}
	if _, err := service.PreviewWorkspaceRoleChange(ctx, owner, cycle, RoleImpactQuery{}); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("inheritance cycle = %v, want invalid role", err)
	}
}
