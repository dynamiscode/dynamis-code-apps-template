package identity

import (
	"context"
	"errors"
	"testing"
)

func TestWorkspaceRoleTokenCeilingAndRevocation(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{
		Name: "Client readers", Grants: []RoleGrant{{Permission: "clients:read"}},
	}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	user := insertUser(t, service, db, "token-member@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Member)
	member := memberIDFor(t, service, owner, user)
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, []WorkspaceRoleID{roles[0].ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	reader := mustAuthorize(t, service, user, bootstrap.WorkspaceID, "clients:read")
	token, err := service.CreateAPIToken(ctx, reader, "reader", []Permission{"clients:read"}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateAPIToken(ctx, token.Secret, "clients:read", AuditContext{}); err != nil {
		t.Fatalf("assigned permission denied: %v", err)
	}
	if _, err := service.AuthenticateAPIToken(ctx, token.Secret, "clients:update", AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outside token scope = %v, want forbidden", err)
	}
	if err := service.SetMemberWorkspaceRoles(ctx, owner, member, nil, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateAPIToken(ctx, token.Secret, "clients:read", AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("removed role still authorizes token: %v", err)
	}
	ownerToken, err := service.CreateAPIToken(ctx, owner, "owner limited", []Permission{RolesRead}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateAPIToken(ctx, ownerToken.Secret, RolesCreate, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner token exceeded scope: %v", err)
	}
}
