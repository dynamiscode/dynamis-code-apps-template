package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedWorkspaceInvitationResendInvalidatesHandoffs(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, invite.Email)
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	oldHandoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := service.ResendManagedWorkspaceInvitation(ctx, actor, invite.ID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	invitations, err := service.ListManagedWorkspaceInvitations(ctx, actor)
	if err != nil || len(invitations) != 1 || !invitations[0].ExpiresAt.Equal(invite.ExpiresAt) || invitations[0].Email != invite.Email {
		t.Fatalf("resend changed offer or expiry: invitations=%v error=%v", invitations, err)
	}
	if _, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old link works: %v", err)
	}
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, oldHandoff.Token, oldHandoff.Binding); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("old handoff works: %v", err)
	}
	newHandoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DeclineManagedWorkspaceInvitation(ctx, session, newHandoff.Token, newHandoff.Binding, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.BeginManagedWorkspaceInvitationReturn(ctx, secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("declined link works: %v", err)
	}
}
