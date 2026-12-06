package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedLimitsControlGrowthAndCurrentAuthority(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, s)
	child := insertWorkspace(t, s, db, "Child")
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true, Delegate: true}}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, grants, created_at) VALUES (?, ?, ?, ?)`, child, owner.WorkspaceID, encodeManagementGrants(grants), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, owner.UserID, owner.WorkspaceID, WorkspaceUpdate)
	zero := int64(0)
	if err := s.SetManagedLimits(ctx, actor, child, ManagedWorkspaceLimits{Memberships: &zero}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	view, err := s.ManagedLimits(ctx, actor, child)
	if err != nil || !view.Editable || view.Direct.Memberships == nil || *view.Direct.Memberships != 0 || view.Direct.Descendants != nil {
		t.Fatalf("limits = %+v: %v", view, err)
	}
	member := insertUser(t, s, db, "limited@example.com")
	insertMembership(t, s, db, child, owner.UserID, Owner)
	childActor := mustAuthorize(t, s, owner.UserID, child, MembersCreate)
	if err := s.AddMember(ctx, childActor, member, Admin, AuditContext{}); !errors.Is(err, ErrManagedMembershipCapacity) {
		t.Fatalf("expected membership capacity, got %v", err)
	}
	if err := s.SetManagedLimits(ctx, actor, child, ManagedWorkspaceLimits{}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMember(ctx, childActor, member, Admin, AuditContext{}); err != nil {
		t.Fatalf("unlimited admission: %v", err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, encodeManagementGrants(ManagementGrants{}), child); err != nil {
		t.Fatal(err)
	}
	if err := s.SetManagedLimits(ctx, actor, child, ManagedWorkspaceLimits{Memberships: &zero}, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked authority: %v", err)
	}
}
