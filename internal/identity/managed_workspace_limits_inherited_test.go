package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedLimitsInheritedAreReadOnly(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, s)
	middle := insertWorkspace(t, s, db, "Middle")
	leaf := insertWorkspace(t, s, db, "Leaf")
	grants := encodeManagementGrants(ManagementGrants{Limits: ManagementRight{Exercise: true, Delegate: true}})
	for _, edge := range [][2]WorkspaceID{{middle, owner.WorkspaceID}, {leaf, middle}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, grants, created_at) VALUES (?, ?, ?, ?)`, edge[0], edge[1], grants, timestamp(s.now())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit, membership_limit) VALUES (?, 5, 8)`, middle); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, owner.UserID, owner.WorkspaceID, WorkspaceUpdate)
	view, err := s.ManagedLimits(ctx, actor, leaf)
	if err != nil || view.Editable || len(view.Inherited) != 1 || view.Inherited[0].WorkspaceName != "Middle" || *view.Inherited[0].Limits.Memberships != 8 {
		t.Fatalf("inherited limits: %+v, %v", view, err)
	}
	if err := s.SetManagedLimits(ctx, actor, leaf, ManagedWorkspaceLimits{}, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("indirect edit: %v", err)
	}
	if _, err := s.ManagedLimitsRevisionForWrite(ctx, actor, leaf); !errors.Is(err, ErrForbidden) {
		t.Fatalf("indirect revision: %v", err)
	}
}
