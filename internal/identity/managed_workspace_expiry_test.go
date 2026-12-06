package identity

import (
	"context"
	"testing"
	"time"
)

func TestManagedInvitationExpiryRemovesCredentials(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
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
	var secret *string
	if err := db.QueryRow(`SELECT secret_hash FROM managed_workspace_invitations WHERE id = ?`, invitation.ID).Scan(&secret); err != nil {
		t.Fatal(err)
	}
	if secret != nil {
		t.Fatal("expired secret retained")
	}
	for _, table := range []string{"managed_workspace_invitation_handoffs", "managed_workspace_invitation_verifications"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE invitation_id = ?", invitation.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s retained %d credentials", table, count)
		}
	}
}
