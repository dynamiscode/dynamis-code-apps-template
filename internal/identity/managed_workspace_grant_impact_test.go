package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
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

func TestManagedGrantLegacyProposalRequiresNewReview(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	manager := mustAuthorize(t, s, root.UserID, root.WorkspaceID, InvitationsManage)
	child := insertWorkspace(t, s, db, "Child")
	insertMembership(t, s, db, child, root.UserID, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, root.WorkspaceID, timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	proposal, err := s.UpdateManagedWorkspaceGrants(ctx, manager, child, 0, ManagementGrants{Features: ManagementRight{Exercise: true}}, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("proposal: %+v %v", proposal, err)
	}
	var snapshot string
	if err := db.QueryRow(`SELECT authority_snapshot FROM managed_workspace_grant_proposals WHERE id = ?`, proposal.ID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_grant_proposals SET authority_snapshot = ? WHERE id = ?`, strings.TrimPrefix(snapshot, "v2\n"), proposal.ID); err != nil {
		t.Fatal(err)
	}
	owner := mustAuthorize(t, s, root.UserID, child, WorkspaceUpdate)
	view, err := s.ManagedWorkspaceGrants(ctx, owner, child)
	if err != nil || view.Pending == nil || !view.Pending.Stale {
		t.Fatalf("legacy proposal was not marked stale: %+v %v", view.Pending, err)
	}
	if err := s.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("legacy proposal approved without review: %v", err)
	}
}

func TestManagedGrantReviewScopedAndExpires(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	manager := mustAuthorize(t, s, root.UserID, root.WorkspaceID, InvitationsManage)
	child := insertWorkspace(t, s, db, "Child")
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, root.WorkspaceID, timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	proposed := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	preview, err := s.PreviewManagedWorkspaceGrants(ctx, manager, child, 0, proposed)
	if err != nil {
		t.Fatal(err)
	}
	unrelated := insertWorkspace(t, s, db, "Unrelated")
	unrelatedChild := insertWorkspace(t, s, db, "Unrelated child")
	insertMembership(t, s, db, unrelated, root.UserID, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, unrelatedChild, unrelated, timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	other := mustAuthorize(t, s, root.UserID, unrelated, InvitationsManage)
	if _, err := s.UpdateManagedWorkspaceGrants(ctx, other, unrelatedChild, 0, ManagementGrants{}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateReviewedManagedWorkspaceGrants(ctx, manager, child, 0, proposed, preview, AuditContext{}); err != nil {
		t.Fatalf("unrelated activity invalidated review: %v", err)
	}
	if _, err := s.UpdateReviewedManagedWorkspaceGrants(ctx, manager, child, 0, proposed, preview, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("review replay accepted: %v", err)
	}
	now := s.now().UTC()
	s.now = func() time.Time { return now }
	view, err := s.ManagedWorkspaceGrants(ctx, manager, child)
	if err != nil {
		t.Fatal(err)
	}
	expiring, err := s.PreviewManagedWorkspaceGrants(ctx, manager, child, view.Revision, proposed)
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.NextManagedWorkspaceCredentialExpiry(ctx)
	if err != nil || !next.Equal(now.Add(15*time.Minute)) {
		t.Fatalf("review cleanup not scheduled: %v %v", next, err)
	}
	now = now.Add(16 * time.Minute)
	if _, err := s.UpdateReviewedManagedWorkspaceGrants(ctx, manager, child, view.Revision, proposed, expiring, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("expired review accepted: %v", err)
	}
	if err := s.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_grant_reviews WHERE secret_hash = ?`, hashSecret(expiring.Token)).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("expired review not removed: %d %v", remaining, err)
	}
}

func TestManagedGrantReviewDoesNotSurviveRoleLoss(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	owner := mustAuthorize(t, s, root.UserID, root.WorkspaceID, MembersManage)
	user := insertUser(t, s, db, "reviewer@example.com")
	insertMembership(t, s, db, root.WorkspaceID, user, Admin)
	var member MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, root.WorkspaceID, user).Scan(&member); err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, s, user, root.WorkspaceID, InvitationsManage)
	child := insertWorkspace(t, s, db, "Child")
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, root.WorkspaceID, timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	proposed := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	preview, err := s.PreviewManagedWorkspaceGrants(ctx, manager, child, 0, proposed)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeMemberRole(ctx, owner, member, Member, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeMemberRole(ctx, owner, member, Admin, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateReviewedManagedWorkspaceGrants(ctx, manager, child, 0, proposed, preview, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("review survived role loss and restoration: %v", err)
	}
}
