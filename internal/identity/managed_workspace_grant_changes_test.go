package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedWorkspaceGrantApproval(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	manager := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, manager.UserID, manager.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "child-owner@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := insertUser(t, service, db, "child-owner@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), owner); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, owner)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerActor := mustAuthorize(t, service, owner, target, WorkspaceRead)
	view, err := service.ManagedWorkspaceGrants(ctx, actor, target)
	if err != nil {
		t.Fatal(err)
	}
	requested := ManagementGrants{Features: ManagementRight{Exercise: true, Delegate: true}}
	proposal, err := service.UpdateManagedWorkspaceGrants(ctx, actor, target, view.Revision, requested, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("request: %+v %v", proposal, err)
	}
	pending, err := service.ManagedWorkspaceGrants(ctx, ownerActor, target)
	if err != nil || pending.Direct != (ManagementGrants{}) || pending.Pending == nil || pending.Pending.Grants != requested {
		t.Fatalf("pending view: %+v %v", pending, err)
	}
	changed := ManagementGrants{Connections: ManagementRight{Exercise: true}}
	if _, err := service.UpdateManagedWorkspaceGrants(ctx, actor, target, view.Revision, changed, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("stale edit accepted: %v", err)
	}
	previous := proposal.ID
	proposal, err = service.UpdateManagedWorkspaceGrants(ctx, actor, target, pending.Revision, changed, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("replacement request: %+v %v", proposal, err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, previous, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("superseded request approved: %v", err)
	}
	member := insertUser(t, service, db, "member@example.com")
	insertMembership(t, service, db, target, member, Admin)
	memberActor := mustAuthorize(t, service, member, target, WorkspaceRead)
	if err := service.ResolveManagedWorkspaceGrants(ctx, memberActor, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("administrator approved: %v", err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, proposal.ID, false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("replayed approval: %v", err)
	}
	view, err = service.ManagedWorkspaceGrants(ctx, actor, target)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err = service.UpdateManagedWorkspaceGrants(ctx, actor, target, view.Revision, requested, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("second request: %+v %v", proposal, err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, proposal.ID, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	approved, err := service.ManagedWorkspaceGrants(ctx, ownerActor, target)
	if err != nil || approved.Direct != requested || approved.Pending != nil {
		t.Fatalf("approved view: %+v %v", approved, err)
	}
	mixed := ManagementGrants{Features: ManagementRight{Exercise: true}, Connections: ManagementRight{Exercise: true}}
	proposal, err = service.UpdateManagedWorkspaceGrants(ctx, actor, target, approved.Revision, mixed, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("mixed request: %+v %v", proposal, err)
	}
	pending, err = service.ManagedWorkspaceGrants(ctx, ownerActor, target)
	if err != nil || pending.Direct != requested || pending.Pending == nil || pending.Pending.Grants != mixed {
		t.Fatalf("mixed request changed current grants before approval: %+v %v", pending, err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, proposal.ID, false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	approved, err = service.ManagedWorkspaceGrants(ctx, ownerActor, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateManagedWorkspaceGrants(ctx, actor, target, approved.Revision, ManagementGrants{}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	revoked, err := service.ManagedWorkspaceGrants(ctx, ownerActor, target)
	if err != nil || revoked.Direct != (ManagementGrants{}) {
		t.Fatalf("revoked view: %+v %v", revoked, err)
	}
}
