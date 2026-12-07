package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresManagedWorkspaceConcurrentAdmissions(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	a, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := a.BootstrapFirstOwner(ctx, BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, a, owner.UserID, owner.WorkspaceID, InvitationsManage)
	if _, err := a.exec(ctx, db, `INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit) VALUES (?, 1)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	type attempt struct {
		session string
		handoff InvitationReturnHandoff
	}
	attempts := make([]attempt, 2)
	for i, email := range []string{"first@example.com", "second@example.com"} {
		invitation, err := a.CreateManagedWorkspaceInvitation(ctx, actor, email, ManagementGrants{}, AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		user := postgresInsertUser(t, a, email)
		if _, err := a.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), user); err != nil {
			t.Fatal(err)
		}
		attempts[i].session = ownershipTestSession(t, a, user)
		attempts[i].handoff, err = a.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
		if err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, service := range []*Service{a, b} {
		wg.Add(1)
		go func(i int, service *Service) {
			defer wg.Done()
			<-start
			_, results[i] = service.AcceptManagedWorkspaceInvitation(ctx, attempts[i].session, attempts[i].handoff.Token, attempts[i].handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
		}(i, service)
	}
	close(start)
	wg.Wait()
	successes := 0
	for i, result := range results {
		if result == nil {
			successes++
			continue
		}
		_, err := a.AcceptManagedWorkspaceInvitation(ctx, attempts[i].session, attempts[i].handoff.Token, attempts[i].handoff.Binding, WorkspaceCreateInput{Name: "Retry"}, AuditContext{})
		if !errors.Is(err, ErrManagedWorkspaceCapacity) {
			t.Fatalf("losing admission is not retryable at capacity: initial=%v retry=%v", result, err)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent admissions succeeded %d times: %v", successes, results)
	}
	var count int
	if err := a.queryRow(ctx, db, `SELECT COUNT(*) FROM managed_workspace_relationships WHERE managing_workspace_id = ?`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("managed children = %d, err %v", count, err)
	}
}

func TestPostgresManagedWorkspaceInvitationSingleUseRace(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	a, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := a.BootstrapFirstOwner(ctx, BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, a, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invitation, err := a.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := postgresInsertUser(t, a, "recipient@example.com")
	if _, err := a.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, a, user)
	handoffs := make([]InvitationReturnHandoff, 2)
	for i := range handoffs {
		handoffs[i], err = a.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
		if err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, service := range []*Service{a, b} {
		wg.Add(1)
		go func(i int, service *Service) {
			defer wg.Done()
			<-start
			_, results[i] = service.AcceptManagedWorkspaceInvitation(ctx, session, handoffs[i].Token, handoffs[i].Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
		}(i, service)
	}
	close(start)
	wg.Wait()
	successes := 0
	for _, result := range results {
		if result == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("single-use invitation succeeded %d times: %v", successes, results)
	}
	var count int
	if err := a.queryRow(ctx, db, `SELECT COUNT(*) FROM managed_workspace_relationships WHERE managing_workspace_id = ?`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("created workspaces = %d, err %v", count, err)
	}
}

func TestPostgresManagedInvitationExpiryCleanup(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.BootstrapFirstOwner(ctx, BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding); err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return invitation.ExpiresAt.Add(time.Second) }
	if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := service.queryRow(ctx, db, `SELECT COUNT(*) FROM managed_workspace_invitations WHERE id = ? AND secret_hash IS NOT NULL`, invitation.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("expired secret retained = %d, err %v", remaining, err)
	}
	for _, table := range []string{"managed_workspace_invitation_handoffs", "managed_workspace_invitation_verifications"} {
		if err := service.queryRow(ctx, db, "SELECT COUNT(*) FROM "+table+" WHERE invitation_id = ?", invitation.ID).Scan(&remaining); err != nil || remaining != 0 {
			t.Fatalf("%s retained %d credentials: %v", table, remaining, err)
		}
	}
}
