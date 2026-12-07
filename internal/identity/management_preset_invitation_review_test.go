package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPresetInvitationReviewBindsOfferAndIsSingleUse(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 4}}
	preview, err := service.PreviewManagementPresetInvitation(ctx, actor, "recipient@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "other@example.com", controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("changed recipient accepted: %v", err)
	}
	controls.Memberships.Value = 5
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "recipient@example.com", controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("changed controls accepted: %v", err)
	}
	controls.Memberships.Value = 4
	other := insertUser(t, service, db, "other-manager@example.com")
	insertMembership(t, service, db, actor.WorkspaceID, other, Owner)
	otherActor := mustAuthorize(t, service, other, actor.WorkspaceID, WorkspaceUpdate)
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, otherActor, "recipient@example.com", controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("another actor used review: %v", err)
	}
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "recipient@example.com", controls, preview.Token, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "recipient@example.com", controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("review replay accepted: %v", err)
	}
	var invitations int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_invitations`).Scan(&invitations); err != nil || invitations != 1 {
		t.Fatalf("unexpected invitations: %d %v", invitations, err)
	}
}

func TestPresetInvitationReviewExpiresAndIsCleaned(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	controls := ManagementPresetControls{}
	preview, err := service.PreviewManagementPresetInvitation(ctx, actor, "recipient@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	now := service.now().Add(16 * time.Minute)
	service.now = func() time.Time { return now }
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "recipient@example.com", controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("expired review accepted: %v", err)
	}
	if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_invitation_reviews`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired reviews retained: %d %v", count, err)
	}
	preview, err = service.PreviewManagementPresetInvitation(ctx, actor, "recipient@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET management_role_revision = management_role_revision + 1 WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "recipient@example.com", controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("revoked review accepted: %v", err)
	}
	if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_invitation_reviews`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("revoked reviews retained: %d %v", count, err)
	}
}
