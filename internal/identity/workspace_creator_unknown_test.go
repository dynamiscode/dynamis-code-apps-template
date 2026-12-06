package identity

import (
	"context"
	"errors"
	"testing"
)

func TestUnknownCreatorsBlockBothAdmissionsWithoutPartialCounts(t *testing.T) {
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
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 0)`, user); err != nil {
		t.Fatal(err)
	}
	insertWorkspace(t, s, db, "Private unknown")
	_, direct := s.CreateWorkspace(ctx, Principal{UserID: user, AuthMethod: "session"}, WorkspaceCreateInput{Name: "Direct"}, AuditContext{})
	_, invited := s.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Invited"}, AuditContext{})
	for _, err := range []error{direct, invited} {
		var quota *WorkspaceCreatorAllowanceError
		if !errors.Is(err, ErrWorkspaceCreatorUnknown) || errors.As(err, &quota) {
			t.Fatalf("uncertain usage returned count-bearing error: %v", err)
		}
	}
}
