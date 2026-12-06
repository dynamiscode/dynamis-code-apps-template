package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestSQLiteManagedWorkspaceConcurrentAcceptance(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, "recipient@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	var handoffs [2]InvitationReturnHandoff
	for i := range handoffs {
		handoffs[i], err = service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
		if err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var results [2]error
	for i := range handoffs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, results[i] = service.AcceptManagedWorkspaceInvitation(ctx, session, handoffs[i].Token, handoffs[i].Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
		}(i)
	}
	close(start)
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("expected exactly one acceptance: %v", results)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_relationships WHERE managing_workspace_id = ?`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("created workspaces = %d, err %v", count, err)
	}
}

func TestManagedWorkspaceInvitationRequiresCurrentInviterAuthority(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	inviter := insertUser(t, service, db, "admin@example.com")
	insertMembership(t, service, db, owner.WorkspaceID, inviter, Admin)
	actor := mustAuthorize(t, service, inviter, owner.WorkspaceID, InvitationsManage)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, "recipient@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Member, owner.WorkspaceID, inviter); err != nil {
		t.Fatal(err)
	}
	accept := func() error {
		_, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
		return err
	}
	if err := accept(); !errors.Is(err, ErrForbidden) {
		t.Fatalf("acceptance after authority loss = %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_relationships WHERE managing_workspace_id = ?`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial managed workspace count = %d, err %v", count, err)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Admin, owner.WorkspaceID, inviter); err != nil {
		t.Fatal(err)
	}
	if err := accept(); err != nil {
		t.Fatalf("retry after restoring authority = %v", err)
	}
}
