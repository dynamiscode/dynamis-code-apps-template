package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedWorkspaceNestedAuthority(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	manager := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, WorkspaceUpdate)
	middle := insertWorkspace(t, service, db, "Middle")
	leaf := insertWorkspace(t, service, db, "Leaf")
	both := ManagementGrants{Limits: ManagementRight{Exercise: true, Delegate: true}}
	for _, edge := range []struct{ child, parent WorkspaceID }{{middle, owner.WorkspaceID}, {leaf, middle}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, timestamp(service.now()), encodeManagementGrants(both)); err != nil {
			t.Fatal(err)
		}
	}
	token, err := service.CreateAPIToken(ctx, manager, "management", []Permission{WorkspaceUpdate}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	tokenActor, err := service.AuthenticateAPIToken(ctx, token.Secret, WorkspaceUpdate, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AuthorizeManagedWorkspace(ctx, tokenActor, leaf, ManagementLimits); err != nil {
		t.Fatalf("existing token denied: %v", err)
	}
	if err := service.AuthorizeManagedWorkspace(ctx, manager, leaf, ManagementLimits); err != nil {
		t.Fatalf("delegated limit: %v", err)
	}
	descendants, err := service.ListManagedWorkspaceDescendants(ctx, manager)
	if err != nil || len(descendants) != 1 || descendants[0].ID != leaf {
		t.Fatalf("authorized descendants: %+v %v", descendants, err)
	}
	if _, err := service.ManagedWorkspaceGrants(ctx, manager, leaf); err != nil {
		t.Fatalf("inherited grant view: %v", err)
	}
	if err := service.AuthorizeManagedWorkspace(ctx, manager, leaf, ManagementConnections); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unspecified category: %v", err)
	}
	if _, err := service.Authorize(ctx, owner.UserID, leaf, WorkspaceRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("management became membership: %v", err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, encodeManagementGrants(ManagementGrants{Limits: ManagementRight{Exercise: true}}), middle); err != nil {
		t.Fatal(err)
	}
	if err := service.AuthorizeManagedWorkspace(ctx, manager, middle, ManagementLimits); err != nil {
		t.Fatalf("direct exercise removed with delegation: %v", err)
	}
	if err := service.AuthorizeManagedWorkspace(ctx, manager, leaf, ManagementLimits); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked delegation still authorizes descendant: %v", err)
	}
	if err := service.AuthorizeManagedWorkspace(ctx, tokenActor, leaf, ManagementLimits); !errors.Is(err, ErrForbidden) {
		t.Fatalf("existing token retained revoked delegation: %v", err)
	}
	descendants, err = service.ListManagedWorkspaceDescendants(ctx, manager)
	if err != nil || len(descendants) != 0 {
		t.Fatalf("revoked descendant visibility: %+v %v", descendants, err)
	}
	if _, err := service.ManagedWorkspaceGrants(ctx, manager, leaf); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked inherited grant view: %v", err)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Member, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if err := service.AuthorizeManagedWorkspace(ctx, manager, middle, ManagementLimits); !errors.Is(err, ErrForbidden) {
		t.Fatalf("former owner retains authority: %v", err)
	}
}
