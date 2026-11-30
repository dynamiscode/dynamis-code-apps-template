package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestInvitationEmailProofLifecycle(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	principal := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	roleID := fixtureInvitationRole(t, service, owner.WorkspaceID)
	invite, err := service.CreateInvitation(ctx, principal, "proof@example.com", Member, time.Hour, AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	assertDatabaseDoesNotContain(t, db, proof.Secret)
	if _, _, err := service.CreateInvitedLocalUser(ctx, invite.Secret, "long-enough-password", AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("invitation is not email proof: %v", err)
	}
	resent, err := service.ResendInvitation(ctx, principal, invite.ID, time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("resent invitation retained email proof: %v", err)
	}
	proof, err = service.BeginInvitationEmailVerification(ctx, resent)
	if err != nil {
		t.Fatal(err)
	}
	user, workspace, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", AuditContext{})
	if err != nil || user == 0 || workspace != owner.WorkspaceID {
		t.Fatalf("verified registration: %v", err)
	}
	if _, _, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("email proof replay: %v", err)
	}
	if _, err := service.AuthenticateLocal(ctx, "proof@example.com", "long-enough-password"); err != nil {
		t.Fatal(err)
	}
}

func TestInvitationEmailProofExpiresAndRevokes(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	principal := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	roleID := fixtureInvitationRole(t, service, owner.WorkspaceID)
	invite, err := service.CreateInvitation(ctx, principal, "revoked@example.com", Member, time.Hour, AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RevokeInvitation(ctx, principal, invite.ID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.InvitationForEmailVerification(ctx, proof.Secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("revoked email proof: %v", err)
	}
	expiring, err := service.CreateInvitation(ctx, principal, "expiring@example.com", Member, time.Minute, AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	proof, err = service.BeginInvitationEmailVerification(ctx, expiring.Secret)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return proof.ExpiresAt }
	if _, err := service.InvitationForEmailVerification(ctx, proof.Secret); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("expired email proof: %v", err)
	}
}

func TestInvitationNotificationFailureKeepsMembership(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	principal := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	roleID := fixtureInvitationRole(t, service, owner.WorkspaceID)
	invite, err := service.CreateInvitation(ctx, principal, "notice@example.com", Member, time.Hour, AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, invite.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_invitation_notice BEFORE INSERT ON notifications BEGIN SELECT RAISE(FAIL, 'notification unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	user, workspace, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", AuditContext{})
	if !errors.Is(err, ErrMembershipNotification) || user == 0 || workspace != owner.WorkspaceID {
		t.Fatalf("notification failure did not report committed membership: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, user).Scan(&count); err != nil || count != 1 {
		t.Fatalf("membership after notification failure: %d, %v", count, err)
	}
}
