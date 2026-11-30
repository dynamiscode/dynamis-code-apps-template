package identity

import (
	"context"
	"errors"
	"testing"
)

func TestResourceAccessPlanConditions(t *testing.T) {
	const user UserID = 7
	plan := ResourceAccessPlan{UserID: user, Grants: [][]RoleCondition{
		{RoleConditionCreatedByCurrentMember, RoleConditionAssignedToCurrentMember},
		{RoleCondition("unsupported")},
	}}
	for _, tc := range []struct {
		attributes ResourceAttributes
		want       bool
	}{
		{ResourceAttributes{}, false},
		{ResourceAttributes{CreatedBy: user}, false},
		{ResourceAttributes{AssignedTo: user}, false},
		{ResourceAttributes{CreatedBy: user, AssignedTo: user}, true},
	} {
		if got := plan.Allows(tc.attributes); got != tc.want {
			t.Fatalf("Allows(%+v) = %v, want %v", tc.attributes, got, tc.want)
		}
	}
	plan.Grants = append(plan.Grants, []RoleCondition{RoleConditionCreatedByCurrentMember})
	if !plan.Allows(ResourceAttributes{CreatedBy: user}) {
		t.Fatal("independent matching grant denied")
	}
}

func TestConditionalResourceTokenAndCurrentGrants(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	boot := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, boot.UserID, boot.WorkspaceID, RolesCreate)
	change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{Name: "Own clients", Grants: []RoleGrant{{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}}, {Permission: WorkspaceRead}}}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles: %v, %v", roles, err)
	}
	user := insertUser(t, service, db, "conditional-token@example.com")
	insertMembership(t, service, db, boot.WorkspaceID, user, Member)
	member := memberIDFor(t, service, owner, user)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{roles[0].ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor, err := service.authorize(ctx, db, user, boot.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	if actor.Permissions["clients:read"] {
		t.Fatal("conditional grant became unconditional")
	}
	plan, err := service.PlanResourceAccess(ctx, actor, boot.WorkspaceID, "clients:read")
	if err != nil || !plan.Allows(ResourceAttributes{CreatedBy: user}) || plan.Allows(ResourceAttributes{}) {
		t.Fatalf("conditional plan: %+v, %v", plan, err)
	}
	token, err := service.CreateAPIToken(ctx, actor, "conditional", []Permission{"clients:read"}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	credential, err := service.AuthenticateAPIToken(ctx, token.Secret, "clients:read", AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if credential.Permissions["clients:read"] {
		t.Fatal("conditional token became unconditional")
	}
	if _, err := service.PlanResourceAccess(ctx, credential, boot.WorkspaceID, "clients:update"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outside scope: %v", err)
	}
	if _, err := service.PlanResourceAccess(ctx, credential, boot.WorkspaceID, "clients:read"); err != nil {
		t.Fatal(err)
	}
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, nil, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PlanResourceAccess(ctx, credential, boot.WorkspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("removed role: %v", err)
	}
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{roles[0].ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.RevokeAPIToken(ctx, actor, token.ID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PlanResourceAccess(ctx, credential, boot.WorkspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked token: %v", err)
	}
	ownerPlan, err := service.PlanResourceAccess(ctx, owner, boot.WorkspaceID, "clients:read")
	if err != nil || !ownerPlan.Allows(ResourceAttributes{}) {
		t.Fatalf("owner bypass: %+v, %v", ownerPlan, err)
	}
	limited, err := service.CreateAPIToken(ctx, owner, "limited", []Permission{RolesRead}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerToken, err := service.AuthenticateAPIToken(ctx, limited.Secret, RolesRead, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PlanResourceAccess(ctx, ownerToken, boot.WorkspaceID, "clients:read"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner scope ceiling: %v", err)
	}
}
