package workspaceemail

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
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
	token, err := service.auth.CreateAPIToken(ctx, manager, "preset invitation", []identity.Permission{"invitations:create", identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	tokenActor, err := service.auth.AuthenticateAPIToken(ctx, token.Secret, "invitations:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := service.auth.PreviewManagementPresetInvitation(ctx, tokenActor, "owner@example.com", controls)
	if err != nil || preview.Connection == nil || preview.Connection.SenderAddress != "mailer@example.com" {
		t.Fatalf("invitation preview: %+v %v", preview, err)
	}
	var storedHash, captured string
	if err := db.QueryRow(`SELECT secret_hash, connection_snapshot FROM management_preset_invitation_reviews`).Scan(&storedHash, &captured); err != nil {
		t.Fatal(err)
	}
	decodedReview, err := base64.StdEncoding.DecodeString(captured)
	if err != nil || storedHash == preview.Token || strings.Contains(string(decodedReview), "original-secret") {
		t.Fatal("review stored a plaintext token or credential")
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("rotated-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.auth.CreateManagedWorkspaceInvitationWithPreset(ctx, manager, "owner@example.com", controls, preview.Token, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedGrantStale) {
		t.Fatalf("changed source accepted after review: %v", err)
	}
	if err := service.auth.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	var staleReviews int
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_invitation_reviews`).Scan(&staleReviews); err != nil || staleReviews != 0 {
		t.Fatalf("revoked review retained credentials: %d %v", staleReviews, err)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("original-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err = service.auth.PreviewManagementPresetInvitation(ctx, tokenActor, "owner@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := service.auth.CreateManagedWorkspaceInvitationWithPreset(ctx, manager, "owner@example.com", controls, preview.Token, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("rotated-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var resender identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) SELECT 'resender@example.com', password_hash, created_at FROM users WHERE id = ? RETURNING id`, manager.UserID).Scan(&resender); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) SELECT workspace_id, ?, ?, created_at FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, resender, identity.Admin, manager.WorkspaceID, manager.UserID); err != nil {
		t.Fatal(err)
	}
	resenderActor, err := service.auth.Authorize(ctx, resender, manager.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	resentSecret, err := service.auth.ResendManagedWorkspaceInvitation(ctx, resenderActor, invitation.ID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.auth.CreateSession(ctx, manager.UserID, "local", "", 0, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := service.auth.BeginManagedWorkspaceInvitationReturn(ctx, resentSecret)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := service.auth.ManagedWorkspaceInvitationOffer(ctx, session.Secret, handoff.Token, handoff.Binding)
	if err != nil || offer.Connection == nil || offer.Connection.Provider != ProviderSMTP || offer.Connection.SenderAddress != "mailer@example.com" {
		t.Fatalf("captured connection summary: %+v %v", offer.Connection, err)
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
	view, err := service.auth.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || view.Pending == nil || view.Pending.Connection == nil || view.Pending.Connection.SenderAddress != "mailer@example.com" {
		t.Fatalf("pending connection summary: %+v %v", view.Pending, err)
	}
	if err := service.auth.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if *seen != "original-secret" {
		t.Fatal("approval did not use captured credential")
	}
	var auditMetadata string
	if err := db.QueryRow(`SELECT metadata FROM audit_events WHERE event_type = 'management_preset.applied' AND target_key = ?`, target).Scan(&auditMetadata); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(auditMetadata, "original-secret") || strings.Contains(auditMetadata, "rotated-secret") {
		t.Fatal("audit exposed connection credentials")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_proposals WHERE proposal_id = ?`, proposal.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("retained proposal credentials: %d %v", count, err)
	}
	revoke := identity.ManagementGrants{}
	controls.Grants = &revoke
	if _, err := service.auth.PreviewManagementPreset(ctx, manager, target, controls); !errors.Is(err, identity.ErrInvalidProfile) {
		t.Fatalf("accepted connection while revoking its authority: %v", err)
	}
	grants.Limits.Exercise = true
	controls.Grants = &grants
	preview, err = service.auth.PreviewManagementPreset(ctx, manager, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err = service.auth.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, identity.AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("second request: %+v %v", proposal, err)
	}
	if _, err := db.Exec(`UPDATE management_preset_proposals SET expires_at = '2000-01-01T00:00:00Z' WHERE proposal_id = ?`, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.auth.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_proposals WHERE proposal_id = ?`, proposal.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired proposal retained credentials: %d %v", count, err)
	}
}

func TestPresetInvitationExpiryClearsCapturedCredentials(t *testing.T) {
	ctx := context.Background()
	service, db, manager, _ := testService(t, &recordingSender{})
	if err := service.Save(ctx, manager, manager.WorkspaceID, validInput("private-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	grants := identity.ManagementGrants{Connections: identity.ManagementRight{Exercise: true}}
	controls := identity.ManagementPresetControls{Grants: &grants, Connection: identity.PresetSet}
	preview, err := service.auth.PreviewManagementPresetInvitation(ctx, manager, "owner@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := service.auth.CreateManagedWorkspaceInvitationWithPreset(ctx, manager, "owner@example.com", controls, preview.Token, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var snapshot string
	if err := db.QueryRow(`SELECT connection_snapshot FROM management_preset_invitation_offers WHERE invitation_id = ?`, invitation.ID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(snapshot)
	if err != nil || strings.Contains(string(decoded), "private-secret") {
		t.Fatalf("captured credential was not sealed: %v", err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_invitations SET expires_at = '2000-01-01T00:00:00Z' WHERE id = ?`, invitation.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.auth.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_invitation_offers WHERE invitation_id = ?`, invitation.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired credentials retained: %d %v", count, err)
	}
}
