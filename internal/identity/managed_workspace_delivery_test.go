package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestManagedInvitationDeliveryRecovery(t *testing.T) {
	service, _ := newTestService(t)
	testManagedInvitationDeliveryRecovery(t, service)
}

func TestPostgresManagedInvitationDeliveryRecovery(t *testing.T) {
	service, err := NewService(testdb.Postgres(t), config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testManagedInvitationDeliveryRecovery(t, service)
}

func testManagedInvitationDeliveryRecovery(t *testing.T, service *Service) {
	t.Helper()
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, InvitationsManage)
	invite, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ref, recipient, err := service.ManagedInvitationDeliveryLookup(ctx, actor, invite.ID)
	if err != nil || recipient != invite.Email {
		t.Fatalf("lookup: recipient=%q err=%v", recipient, err)
	}
	sum := sha256.Sum256([]byte("managed-invitation-delivery-v1:" + hashSecret(invite.Secret)))
	if ref != hex.EncodeToString(sum[:]) || ref != ManagedInvitationDeliveryReference(invite.Secret) || ref == invite.Secret || ref == hashSecret(invite.Secret) {
		t.Fatal("incorrect or exposed delivery reference")
	}
	if _, err := service.BeginManagedWorkspaceInvitationReturn(ctx, ref); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("delivery reference redeemed as invitation: %v", err)
	}
	if err := service.RecordManagedWorkspaceInvitationDelivery(ctx, actor, invite.ID, invite.Secret, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ConfirmManagedInvitationSubmitted(ctx, actor, invite.ID, ref, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ConfirmManagedInvitationSubmitted(ctx, actor, invite.ID, ref, AuditContext{}); err != nil {
		t.Fatalf("repeat confirmation: %v", err)
	}
	if err := service.RecordManagedWorkspaceInvitationDelivery(ctx, actor, invite.ID, invite.Secret, true, AuditContext{}); err != nil {
		t.Fatalf("late failure: %v", err)
	}
	invitations, err := service.ListManagedWorkspaceInvitations(ctx, actor)
	if err != nil || len(invitations) != 1 || invitations[0].DeliveryFailed || invitations[0].DeliveryUnknown {
		t.Fatalf("confirmed status overwritten: %v, %v", invitations, err)
	}
	secret, err := service.ResendManagedWorkspaceInvitation(ctx, actor, invite.ID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ConfirmManagedInvitationSubmitted(ctx, actor, invite.ID, ref, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("stale confirmation: %v", err)
	}
	if err := service.RecordManagedWorkspaceInvitationDelivery(ctx, actor, invite.ID, invite.Secret, true, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("stale failure: %v", err)
	}
	newRef, _, err := service.ManagedInvitationDeliveryLookup(ctx, actor, invite.ID)
	if err != nil || newRef == ref || newRef != ManagedInvitationDeliveryReference(secret) {
		t.Fatalf("resend lookup: %q, %v", newRef, err)
	}
	if _, err := service.exec(ctx, service.db, `UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Member, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ManagedInvitationDeliveryLookup(ctx, actor, invite.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("lookup after permission loss: %v", err)
	}
	if err := service.ConfirmManagedInvitationSubmitted(ctx, actor, invite.ID, newRef, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("confirmation after permission loss: %v", err)
	}
	if _, err := service.exec(ctx, service.db, `UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Owner, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	for _, update := range []string{
		`UPDATE managed_workspace_invitations SET expires_at = ? WHERE id = ?`,
		`UPDATE managed_workspace_invitations SET revoked_at = ? WHERE id = ?`,
	} {
		if _, err := service.exec(ctx, service.db, update, timestamp(service.now().Add(-time.Hour)), invite.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := service.ManagedInvitationDeliveryLookup(ctx, actor, invite.ID); !errors.Is(err, ErrInvalidInvitation) {
			t.Fatalf("inactive lookup: %v", err)
		}
		if err := service.ConfirmManagedInvitationSubmitted(ctx, actor, invite.ID, newRef, AuditContext{}); !errors.Is(err, ErrInvalidInvitation) {
			t.Fatalf("inactive confirmation: %v", err)
		}
		if _, err := service.exec(ctx, service.db, `UPDATE managed_workspace_invitations SET expires_at = ?, revoked_at = NULL WHERE id = ?`, timestamp(invite.ExpiresAt), invite.ID); err != nil {
			t.Fatal(err)
		}
	}
}
