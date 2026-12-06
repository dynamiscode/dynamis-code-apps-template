package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagedWorkspaceRegistrationRequiresFreshEmailProof(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "new@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := service.ResendManagedWorkspaceInvitation(ctx, actor, invite.ID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.RegisterManagedWorkspaceInvitee(ctx, proof.Secret, "user-long-password"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("stale verification registered account: %v", err)
	}
	handoff, err = service.BeginManagedWorkspaceInvitationReturn(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	proof, err = service.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding)
	if err != nil {
		t.Fatal(err)
	}
	userID, registeredHandoff, err := service.RegisterManagedWorkspaceInvitee(ctx, proof.Secret, "user-long-password")
	if err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, userID)
	if _, err := service.ManagedWorkspaceInvitationOffer(ctx, session, registeredHandoff.Token, registeredHandoff.Binding); err != nil {
		t.Fatalf("verified new account could not review offer: %v", err)
	}
	if _, _, err := service.RegisterManagedWorkspaceInvitee(ctx, proof.Secret, "user-long-password"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("verification proof reused: %v", err)
	}
}
