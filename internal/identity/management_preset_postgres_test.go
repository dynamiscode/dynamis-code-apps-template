package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresManagementPresetApproval(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := service.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager := mustAuthorize(t, service, root.UserID, root.WorkspaceID, InvitationsManage)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, manager, "child@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := postgresInsertUser(t, service, "child@example.com")
	if _, err := service.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(time.Now()), user); err != nil {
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
	if err != nil || proposal == nil {
		t.Fatalf("proposal: %+v %v", proposal, err)
	}
	owner := mustAuthorize(t, service, user, target, WorkspaceRead)
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	view, err := service.ManagedLimits(ctx, manager, target)
	if err != nil || view.Direct.Memberships == nil || *view.Direct.Memberships != 4 {
		t.Fatalf("approved limit: %+v %v", view.Direct, err)
	}
	other, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	grants.Features.Exercise = true
	controls.Memberships.Value = 2
	preview, err = service.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err = service.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("second proposal: %+v %v", proposal, err)
	}
	changed := int64(7)
	if err := other.SetManagedLimits(ctx, manager, target, ManagedWorkspaceLimits{Memberships: &changed}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("approved stale proposal: %v", err)
	}
	view, err = service.ManagedLimits(ctx, manager, target)
	if err != nil || view.Direct.Memberships == nil || *view.Direct.Memberships != 7 {
		t.Fatalf("stale proposal changed limit: %+v %v", view.Direct, err)
	}
	service.now = func() time.Time { return proposal.ExpiresAt }
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantExpired) {
		t.Fatalf("approved expired proposal: %v", err)
	}
	if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	grantView, err := service.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || grantView.Pending != nil || len(grantView.Changes) == 0 || grantView.Changes[0].Action != "managed_workspace.grants_expired" {
		t.Fatalf("expiry history: %+v %v", grantView, err)
	}
}
