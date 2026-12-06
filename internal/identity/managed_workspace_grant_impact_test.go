package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedGrantPreviewDownstreamImpact(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	actor := mustAuthorize(t, s, root.UserID, root.WorkspaceID, InvitationsManage)
	middle := insertWorkspace(t, s, db, "Managed")
	leaf := insertWorkspace(t, s, db, "Private descendant")
	insertMembership(t, s, db, middle, root.UserID, Owner)
	both := ManagementGrants{Limits: ManagementRight{Exercise: true, Delegate: true}, Features: ManagementRight{Exercise: true, Delegate: true}}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, middle, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(both)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, leaf, middle, timestamp(s.now()), encodeManagementGrants(ManagementGrants{Limits: ManagementRight{Exercise: true}})); err != nil {
		t.Fatal(err)
	}
	proposed := ManagementGrants{Limits: ManagementRight{Exercise: true}, Features: ManagementRight{Exercise: true}, Connections: ManagementRight{Exercise: true}}
	for _, scopes := range [][]Permission{{"invitations:create", WorkspaceUpdate}, {"invitations:create", "invitations:read"}} {
		token, err := s.CreateAPIToken(ctx, actor, "limited preview", scopes, nil, AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		limited, err := s.AuthenticateAPIToken(ctx, token.Secret, "invitations:create", AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.PreviewManagedWorkspaceGrants(ctx, limited, middle, 0, proposed); !errors.Is(err, ErrForbidden) {
			t.Fatalf("limited token saw descendant impact: %v", err)
		}
	}
	impact, err := s.PreviewManagedWorkspaceGrants(ctx, actor, middle, 0, proposed)
	if err != nil || impact.Impact != (ManagementGrants{Limits: ManagementRight{Exercise: true}}) {
		t.Fatalf("mixed proposal impact: %+v %v", impact, err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, encodeManagementGrants(ManagementGrants{}), leaf); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateReviewedManagedWorkspaceGrants(ctx, actor, middle, 0, proposed, impact, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("changed downstream impact accepted: %v", err)
	}
	impact, err = s.PreviewManagedWorkspaceGrants(ctx, actor, middle, 0, proposed)
	if err != nil || impact.Impact != (ManagementGrants{}) {
		t.Fatalf("no downstream loss: %+v %v", impact, err)
	}
	proposal, err := s.UpdateReviewedManagedWorkspaceGrants(ctx, actor, middle, 0, proposed, impact, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("reviewed mixed proposal: %+v %v", proposal, err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, encodeManagementGrants(ManagementGrants{Limits: ManagementRight{Exercise: true}}), leaf); err != nil {
		t.Fatal(err)
	}
	owner := mustAuthorize(t, s, root.UserID, middle, WorkspaceUpdate)
	view, err := s.ManagedWorkspaceGrants(ctx, owner, middle)
	if err != nil || view.Pending == nil || !view.Pending.Stale {
		t.Fatalf("changed pending impact not shown stale: %+v %v", view.Pending, err)
	}
	if err := s.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("changed pending impact approved: %v", err)
	}
	impact, err = s.PreviewManagedWorkspaceGrants(ctx, actor, middle, view.Revision, proposed)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err = s.UpdateReviewedManagedWorkspaceGrants(ctx, actor, middle, view.Revision, proposed, impact, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("replacement request: %+v %v", proposal, err)
	}
	second := insertWorkspace(t, s, db, "Another private descendant")
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, second, middle, timestamp(s.now()), encodeManagementGrants(ManagementGrants{Limits: ManagementRight{Exercise: true}})); err != nil {
		t.Fatal(err)
	}
	view, err = s.ManagedWorkspaceGrants(ctx, owner, middle)
	if err != nil || view.Pending == nil || !view.Pending.Stale {
		t.Fatalf("different descendants with the same affected category did not invalidate the request: %+v %v", view.Pending, err)
	}
}
