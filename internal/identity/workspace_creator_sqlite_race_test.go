package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestSQLiteCreatorAllowanceCompetingDirectAndInvited(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, s)
	manager := mustAuthorize(t, s, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invitation, err := s.CreateManagedWorkspaceInvitation(ctx, manager, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, s, db, "recipient@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(s.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, s, user)
	handoff, err := s.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 1)`, user); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var direct, invited error
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, direct = s.CreateWorkspace(ctx, Principal{UserID: user, AuthMethod: "session"}, WorkspaceCreateInput{Name: "Direct"}, AuditContext{})
	}()
	go func() {
		defer wg.Done()
		<-start
		_, invited = s.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Invited"}, AuditContext{})
	}()
	close(start)
	wg.Wait()
	if (direct == nil) == (invited == nil) {
		t.Fatalf("expected one success: direct=%v invited=%v", direct, invited)
	}
	loser := direct
	if loser == nil {
		loser = invited
	}
	var allowance *WorkspaceCreatorAllowanceError
	if !errors.As(loser, &allowance) || allowance.Count != 1 || allowance.Limit != 1 {
		t.Fatalf("losing admission must report allowance: %v", loser)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creator_attributions WHERE creator_user_id = ?`, user).Scan(&count); err != nil || count != 1 {
		t.Fatalf("creator count=%d: %v", count, err)
	}
	if invited != nil {
		if _, err := s.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Retry"}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreatorAllowance) {
			t.Fatalf("invitation not retryable: %v", err)
		}
	}
}
