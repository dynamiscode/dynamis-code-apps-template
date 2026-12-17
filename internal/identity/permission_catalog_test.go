package identity

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestPermissionDeclarationsAreCompleteAndDeterministic(t *testing.T) {
	first := PermissionDeclarations()
	second := PermissionDeclarations()
	if !reflect.DeepEqual(first, second) {
		t.Fatal("permission declarations changed between calls")
	}
	seen := make(map[Permission]bool, len(first))
	for _, entry := range first {
		if entry.Permission == "" || entry.Group == "" || entry.Action == "" {
			t.Fatalf("incomplete permission declaration %#v", entry)
		}
		if seen[entry.Permission] {
			t.Fatalf("duplicate permission declaration %q", entry.Permission)
		}
		seen[entry.Permission] = true
		looked, ok := LookupPermission(entry.Permission)
		if !ok || !reflect.DeepEqual(looked, entry) {
			t.Fatalf("LookupPermission(%q) = %#v, %v; want %#v", entry.Permission, looked, ok, entry)
		}
		if entry.Permission != Permission(entry.Group+":"+entry.Action) {
			t.Fatalf("declaration %q does not match group/action %q:%q", entry.Permission, entry.Group, entry.Action)
		}
	}
	for _, permission := range []Permission{
		WorkspaceRead, MembersRead, RolesRead, RolesCreate, RolesUpdate, RolesDelete, RolesAssign,
		"clients:read", "engagements:update", "transactions:create", "transaction_totals:read",
		"public_intake:manage", "invitations:resend", "member_tokens:manage_others", "ai:configure",
		WorkspaceDelete, WorkspaceExport, OwnershipTransfer, MembersManage, InvitationsManage,
		WebhooksManage, ResourcesRead, ResourcesWrite,
	} {
		if !KnownPermission(permission) {
			t.Errorf("declarations omit %q", permission)
		}
	}
	if KnownPermission("unknown:read") {
		t.Fatal("KnownPermission accepted an undeclared permission")
	}
	grantable := make(map[Permission]bool)
	for _, entry := range GrantablePermissionDeclarations() {
		grantable[entry.Permission] = true
	}
	for _, permission := range []Permission{
		"clients:read", "roles:create", "transactions:update", "invitations:resend", "ai:configure",
	} {
		if !grantable[permission] {
			t.Errorf("grantable catalog omits %q", permission)
		}
	}
	for _, permission := range []Permission{
		WorkspaceDelete, WorkspaceExport, OwnershipTransfer, MembersManage, InvitationsManage,
		WebhooksManage, ResourcesRead, ResourcesWrite,
	} {
		if grantable[permission] {
			t.Errorf("non-grantable permission %q appears in role catalog", permission)
		}
		declaration, ok := LookupPermission(permission)
		if !ok || declaration.RoleGrantable {
			t.Errorf("declaration %q = %#v, want non-grantable", permission, declaration)
		}
	}
}

func TestServiceUsesInjectedPermissionCatalogForOptionsAndValidation(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	injected := []RoleCatalogEntry{
		{Permission: RolesRead, Group: "roles", Action: "read"},
		{Permission: RolesCreate, Group: "roles", Action: "create"},
		{Permission: "clients:read", Group: "clients", Action: "read", SupportedConditions: []RoleCondition{RoleConditionCreatedByCurrentMember}},
	}
	service.SetPermissionCatalog(injected)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesRead)
	entries, err := service.ListWorkspaceRoleCatalog(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(entries, injected) {
		t.Fatalf("role catalog = %#v, want injected registry catalog %#v", entries, injected)
	}

	change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{
		Name: "Injected", Grants: []RoleGrant{{Permission: "clients:read"}},
	}}
	if _, err := service.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{}); err != nil {
		t.Fatalf("preview grant from injected catalog: %v", err)
	}
	missing := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{
		Name: "Missing", Grants: []RoleGrant{{Permission: "clients:update"}},
	}}
	if _, err := service.PreviewWorkspaceRoleChange(ctx, owner, missing, RoleImpactQuery{}); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("preview grant outside injected catalog = %v, want ErrInvalidRole", err)
	}
	badCondition := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{
		Name: "Condition", Grants: []RoleGrant{{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionAssignedToCurrentMember}}},
	}}
	if _, err := service.PreviewWorkspaceRoleChange(ctx, owner, badCondition, RoleImpactQuery{}); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("preview condition outside injected catalog = %v, want ErrInvalidRole", err)
	}
}

func TestRoleCatalogExcludesNonGrantableDeclarations(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesRead)
	entries, err := service.ListWorkspaceRoleCatalog(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	listed := make(map[Permission]bool, len(entries))
	for _, entry := range entries {
		listed[entry.Permission] = true
	}
	for _, permission := range []Permission{WorkspaceDelete, WorkspaceExport, OwnershipTransfer, MembersManage, InvitationsManage, WebhooksManage, ResourcesRead, ResourcesWrite} {
		if listed[permission] {
			t.Errorf("role catalog offers non-grantable permission %q", permission)
		}
	}
	creator := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, RolesCreate)
	change := RoleChange{Kind: RoleChangeCreate, Draft: WorkspaceRoleDraft{
		Name: "Unsafe", Grants: []RoleGrant{{Permission: WorkspaceDelete}},
	}}
	if _, err := service.PreviewWorkspaceRoleChange(ctx, creator, change, RoleImpactQuery{}); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("preview grant of non-grantable permission = %v, want ErrInvalidRole", err)
	}
}
