package workspaceemail

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestPresetInvitationCapturesCredentialsAndRollsBackFailure(t *testing.T) {
	ctx := context.Background()
	service, db, manager, seen := testService(t, &recordingSender{})
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("original-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	grants := identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: true}, Connections: identity.ManagementRight{Exercise: true}}
	controls := identity.ManagementPresetControls{Grants: &grants, Memberships: &identity.PresetLimit{Action: identity.PresetSet, Value: 5}, Connection: identity.PresetSet}
	invitation, err := service.auth.CreateManagedWorkspaceInvitationWithPreset(ctx, manager, "owner@example.com", controls, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("rotated-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	session, err := service.auth.CreateSession(ctx, manager.UserID, "local", "", 0, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := service.auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	service.login = func(context.Context, config.Mail, string) error { return errors.New("unavailable") }
	if _, err := service.auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{}); err == nil {
		t.Fatal("invalid captured connection accepted")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspaces WHERE name = 'Child'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed acceptance left workspace: %d %v", count, err)
	}
	service.login = func(_ context.Context, cfg config.Mail, _ string) error { *seen = cfg.Password; return nil }
	target, err := service.auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if *seen != "original-secret" {
		t.Fatal("acceptance did not use captured credential")
	}
	var limit int
	if err := db.QueryRow(`SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&limit); err != nil || limit != 5 {
		t.Fatalf("captured limit: %d %v", limit, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_invitation_offers WHERE invitation_id = ?`, invitation.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("retained invitation credentials: %d %v", count, err)
	}
}

func TestPresetApprovalUsesCapturedConnectionAfterRotation(t *testing.T) {
	ctx := context.Background()
	service, db, manager, seen := testService(t, &recordingSender{})
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("original-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	invitation, err := service.auth.CreateManagedWorkspaceInvitation(ctx, manager, "owner@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.auth.CreateSession(ctx, manager.UserID, "local", "", 0, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := service.auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grants := identity.ManagementGrants{Connections: identity.ManagementRight{Exercise: true}}
	controls := identity.ManagementPresetControls{Grants: &grants, Connection: identity.PresetSet}
	preview, err := service.auth.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := service.auth.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, identity.AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("request: %+v %v", proposal, err)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("rotated-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	owner, err := service.auth.Authorize(ctx, manager.UserID, target, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.auth.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if *seen != "original-secret" {
		t.Fatal("approval did not use captured credential")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_proposals WHERE proposal_id = ?`, proposal.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("retained proposal credentials: %d %v", count, err)
	}
}
