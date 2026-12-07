package identity

import (
	"context"
	"errors"
	"testing"
)

func TestSQLitePresetApprovalAndInvitation(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	manager := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, manager, "child@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	user := insertUser(t, service, db, "child@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := mustAuthorize(t, service, user, target, WorkspaceUpdate)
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
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		_, err := service.CreateManagedWorkspaceInvitation(ctx, manager, "other@example.com", ManagementGrants{}, AuditContext{})
		results <- err
	}()
	go func() {
		<-start
		results <- service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{})
	}()
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	view, err := service.ManagedLimits(ctx, manager, target)
	if err != nil || view.Direct.Memberships == nil || *view.Direct.Memberships != 4 {
		t.Fatalf("approved limit: %+v %v", view.Direct, err)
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
	if _, err := db.Exec(`UPDATE workspace_members SET role = ?, management_role_revision = management_role_revision + 1 WHERE workspace_id = ? AND user_id = ?`, Member, target, user); err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("former owner approved proposal: %v", err)
	}
	view, err = service.ManagedLimits(ctx, manager, target)
	if err != nil || view.Direct.Memberships == nil || *view.Direct.Memberships != 4 {
		t.Fatalf("former owner changed limit: %+v %v", view.Direct, err)
	}
}
