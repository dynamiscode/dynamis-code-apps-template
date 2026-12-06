package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedGrantRequestInvalidAfterProposerRoleLoss(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	rootActor := mustAuthorize(t, service, root.UserID, root.WorkspaceID, MembersManage)
	admin := insertUser(t, service, db, "grant-admin@example.com")
	insertMembership(t, service, db, root.WorkspaceID, admin, Admin)
	var adminMember MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, root.WorkspaceID, admin).Scan(&adminMember); err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, admin, root.WorkspaceID, InvitationsManage)
	childOwner := insertUser(t, service, db, "grant-owner@example.com")
	child := insertWorkspace(t, service, db, "Managed")
	insertMembership(t, service, db, child, childOwner, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, root.WorkspaceID, timestamp(service.now())); err != nil {
		t.Fatal(err)
	}
	owner := mustAuthorize(t, service, childOwner, child, WorkspaceRead)
	proposal, err := service.UpdateManagedWorkspaceGrants(ctx, manager, child, 0, ManagementGrants{Limits: ManagementRight{Exercise: true}}, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("proposal: %+v %v", proposal, err)
	}
	if err := service.ChangeMemberRole(ctx, rootActor, adminMember, Member, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ChangeMemberRole(ctx, rootActor, adminMember, Admin, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("approval after role loss and restoration: %v", err)
	}
	view, err := service.ManagedWorkspaceGrants(ctx, owner, child)
	if err != nil || view.Direct != (ManagementGrants{}) {
		t.Fatalf("stale request granted authority: %+v %v", view, err)
	}
	proposal, err = service.UpdateManagedWorkspaceGrants(ctx, manager, child, view.Revision, ManagementGrants{Limits: ManagementRight{Exercise: true}}, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("new proposal: %+v %v", proposal, err)
	}
	if err := service.RemoveMember(ctx, rootActor, adminMember, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.AddMember(ctx, rootActor, admin, Admin, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("approval after removal and re-addition: %v", err)
	}
}
