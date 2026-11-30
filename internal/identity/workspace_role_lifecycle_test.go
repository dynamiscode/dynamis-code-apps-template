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

func TestWorkspaceRoleDeletionPreservesOtherRolesAndAudits(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	create := func(draft WorkspaceRoleDraft) WorkspaceRole {
		t.Helper()
		change := RoleChange{Kind: RoleChangeCreate, Draft: draft}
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
			if role.Name == draft.Name {
				return role
			}
		}
		t.Fatalf("created role %q missing", draft.Name)
		return WorkspaceRole{}
	}
	parent := create(WorkspaceRoleDraft{Name: "Parent", Grants: []RoleGrant{{Permission: WorkspaceRead}}})
	child := create(WorkspaceRoleDraft{Name: "Child", ParentIDs: []WorkspaceRoleID{parent.ID}, Grants: []RoleGrant{{Permission: MembersRead}}})
	userID := insertUser(t, service, db, "role-delete@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, userID, Member)
	memberID := memberIDFor(t, service, owner, userID)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, memberID, []WorkspaceRoleID{parent.ID, child.ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authorize(ctx, userID, bootstrap.WorkspaceID, WorkspaceRead); err != nil {
		t.Fatal(err)
	}
	change := RoleChange{Kind: RoleChangeDelete, RoleID: parent.ID, ExpectedVersion: parent.Version}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	assigned, err := service.ListMemberWorkspaceRoles(ctx, owner, memberID)
	if err != nil || len(assigned) != 1 || assigned[0] != child.ID {
		t.Fatalf("remaining assignments = %v, %v", assigned, err)
	}
	remaining, err := service.GetWorkspaceRole(ctx, owner, child.ID)
	if err != nil || len(remaining.ParentIDs) != 0 || remaining.Version <= child.Version {
		t.Fatalf("remaining child = %+v, %v", remaining, err)
	}
	if _, err := service.Authorize(ctx, userID, bootstrap.WorkspaceID, WorkspaceRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("deleted grant still authorizes: %v", err)
	}
	if _, err := service.Authorize(ctx, userID, bootstrap.WorkspaceID, MembersRead); err != nil {
		t.Fatalf("remaining child grant denied: %v", err)
	}
	history, err := service.ListAuditHistory(ctx, owner, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, event := range history {
		if event.Outcome == "success" {
			seen[event.EventType] = true
		}
	}
	for _, event := range []string{"workspace.role.create", "workspace.role.delete", "workspace.member.roles_changed"} {
		if !seen[event] {
			t.Errorf("audit history missing %s", event)
		}
	}
}
