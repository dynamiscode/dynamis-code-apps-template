package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestManagementPresetProposalExpiresWithoutApplying(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	manager := mustAuthorize(t, service, root.UserID, root.WorkspaceID, InvitationsManage)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, manager, "expiry-owner@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, "expiry-owner@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 4}}
	preview, err := service.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := service.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil || !proposal.ExpiresAt.Equal(proposal.CreatedAt.Add(7*24*time.Hour)) {
		t.Fatalf("expiry: %+v %v", proposal, err)
	}
	owner := mustAuthorize(t, service, user, target, WorkspaceRead)
	service.now = func() time.Time { return proposal.ExpiresAt }
	view, err := service.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || view.Pending == nil || !view.Pending.Expired || view.Direct != (ManagementGrants{}) {
		t.Fatalf("expired proposal: %+v %v", view, err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantExpired) {
		t.Fatalf("approved expired proposal: %v", err)
	}
	if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_proposals WHERE proposal_id = ?`, proposal.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired snapshot retained: %d %v", count, err)
	}
	view, err = service.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || view.Pending != nil || view.Direct != (ManagementGrants{}) || len(view.Changes) == 0 || view.Changes[0].Action != "managed_workspace.grants_expired" {
		t.Fatalf("expiry history: %+v %v", view, err)
	}
	var limits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&limits); err != nil || limits != 0 {
		t.Fatalf("expired proposal applied limits: %d %v", limits, err)
	}
	if _, err := service.PreviewManagementPreset(ctx, manager, target, controls); err != nil {
		t.Fatalf("new proposal unavailable: %v", err)
	}
}
