package identity

import (
	"context"
	"errors"
	"testing"
)

func TestAvailableAPITokenScopesAreGrantableAndActorFiltered(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)

	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, WorkspaceRead)
	available, err := service.AvailableAPITokenScopes(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(available) == 0 {
		t.Fatal("owner available token scopes is empty")
	}
	for _, entry := range available {
		declaration, ok := LookupPermission(entry.Permission)
		if !ok {
			t.Fatalf("available scope %q is not declared", entry.Permission)
		}
		if !declaration.RoleGrantable {
			t.Errorf("available scope %q is non-grantable", entry.Permission)
		}
	}

	memberUser := insertUser(t, service, db, "token-scopes-member@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, memberUser, Member)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, memberUser, "member-token-scopes", WorkspaceRead, MembersRead)
	member := mustAuthorize(t, service, memberUser, bootstrap.WorkspaceID, WorkspaceRead)
	memberScopes, err := service.AvailableAPITokenScopes(ctx, member)
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[Permission]bool, len(memberScopes))
	for _, entry := range memberScopes {
		got[entry.Permission] = true
	}
	if !got[WorkspaceRead] {
		t.Errorf("member scopes omit %q: %v", WorkspaceRead, memberScopes)
	}
	for _, denied := range []Permission{"clients:read", ResourcesRead, ResourcesWrite, WorkspaceExport, WorkspaceDelete} {
		if got[denied] {
			t.Errorf("member scopes include unavailable/non-grantable %q", denied)
		}
	}
	if len(memberScopes) >= len(available) {
		t.Errorf("member scopes (%d) not filtered below owner scopes (%d)", len(memberScopes), len(available))
	}
}

// TestAPITokenMintingRejectsNonGrantableExceptLegacyResourcesScopes pins
// the minting gate: an owner who holds non-grantable permissions still
// cannot mint tokens with them, grantable scopes the actor holds remain
// mintable, and the legacy resources:read/resources:write scopes stay
// mintable as the named MCP exception documented in ADR 0031.
func TestAPITokenMintingRejectsNonGrantableExceptLegacyResourcesScopes(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, WorkspaceRead)

	for _, scope := range []Permission{WorkspaceDelete, WorkspaceExport, OwnershipTransfer, MembersManage, WebhooksManage} {
		if _, err := service.CreateAPIToken(ctx, owner, "blocked", []Permission{scope}, nil, AuditContext{}); !errors.Is(err, ErrForbidden) {
			t.Errorf("minting non-grantable %q error = %v, want ErrForbidden", scope, err)
		}
	}
	if _, err := service.CreateAPIToken(ctx, owner, "grantable", []Permission{WorkspaceRead}, nil, AuditContext{}); err != nil {
		t.Errorf("minting grantable %q: %v", WorkspaceRead, err)
	}
	if _, err := service.CreateAPIToken(ctx, owner, "legacy mcp", []Permission{ResourcesRead, ResourcesWrite}, nil, AuditContext{}); err != nil {
		t.Errorf("minting legacy resources scopes: %v", err)
	}
}
