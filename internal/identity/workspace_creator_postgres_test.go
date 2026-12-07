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

func TestPostgresCreatorAllowanceCompetingDirectAndInvited(t *testing.T) {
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
	manager := mustAuthorize(t, a, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invitation, err := a.CreateManagedWorkspaceInvitation(ctx, manager, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := postgresInsertUser(t, a, "recipient@example.com")
	if _, err := a.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, a, user)
	handoff, err := a.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(ctx, db, `INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 1)`, user); err != nil {
		t.Fatal(err)
	}
	actor := Principal{UserID: user, AuthMethod: "session"}
	var direct, invited error
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, direct = a.CreateWorkspace(ctx, actor, WorkspaceCreateInput{Name: "Direct"}, AuditContext{})
	}()
	go func() {
		defer wg.Done()
		<-start
		_, invited = b.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Invited"}, AuditContext{})
	}()
	close(start)
	wg.Wait()
	if (direct == nil) == (invited == nil) {
		t.Fatalf("expected exactly one admission: direct=%v invited=%v", direct, invited)
	}
	loser := direct
	if loser == nil {
		loser = invited
	}
	var allowance *WorkspaceCreatorAllowanceError
	if !errors.As(loser, &allowance) || allowance.Count != 1 || allowance.Limit != 1 {
		t.Fatalf("losing admission must report actionable allowance: %v", loser)
	}
	var count int
	if err := a.queryRow(ctx, db, `SELECT COUNT(*) FROM workspace_creator_attributions WHERE creator_user_id = ?`, user).Scan(&count); err != nil || count != 1 {
		t.Fatalf("creator count=%d: %v", count, err)
	}
	if invited != nil {
		_, err := a.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Retry"}, AuditContext{})
		if !errors.Is(err, ErrWorkspaceCreatorAllowance) {
			t.Fatalf("invitation not retryable at allowance: %v", err)
		}
	}
}
