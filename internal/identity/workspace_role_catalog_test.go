package identity

import (
	"context"
	"errors"
	"testing"
)

func TestWorkspaceRoleCatalogVisibilityAndConditions(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesRead)
	entries, err := service.ListWorkspaceRoleCatalog(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	found := make(map[Permission]RoleCatalogEntry)
	for _, entry := range entries {
		if _, exists := found[entry.Permission]; exists {
			t.Fatalf("duplicate permission %q", entry.Permission)
		}
		found[entry.Permission] = entry
	}
	for _, permission := range []Permission{RolesCreate, RolesUpdate, RolesDelete, RolesAssign, "clients:read", "engagements:update", "transaction_totals:read", "public_intake:manage", "invitations:resend", "member_tokens:manage_others"} {
		if _, ok := found[permission]; !ok {
			t.Errorf("catalog omits %q", permission)
		}
	}
	if len(found["clients:read"].SupportedConditions) != 1 || found["clients:read"].SupportedConditions[0] != RoleConditionCreatedByCurrentMember {
		t.Fatal("client conditions do not match creator relationship")
	}
	if len(found["engagements:update"].SupportedConditions) != 1 || found["engagements:update"].SupportedConditions[0] != RoleConditionAssignedToCurrentMember {
		t.Fatal("engagement conditions do not match assignee relationship")
	}
	if len(found[RolesAssign].SupportedConditions) != 0 {
		t.Fatal("role assignment cannot have resource conditions")
	}
	user := insertUser(t, service, db, "roleless@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, user, Member)
	_, err = service.ListWorkspaceRoleCatalog(ctx, Principal{UserID: user, WorkspaceID: bootstrap.WorkspaceID, Permissions: map[Permission]bool{RolesRead: true}})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless member catalog error = %v, want forbidden", err)
	}
}
