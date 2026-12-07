package identity

import (
	"context"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func TestManagementPresetExpansionWaitsForApproval(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	manager := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, manager.UserID, manager.WorkspaceID, InvitationsManage)
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "preset-owner@example.com", ManagementGrants{}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := insertUser(t, service, db, "preset-owner@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), owner); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, owner)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 3}}
	preview, err := service.PreviewManagementPreset(ctx, actor, target, controls)
	if err != nil || !preview.RequiresApproval {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	proposal, err := service.ApplyManagementPreset(ctx, actor, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("request: %+v %v", proposal, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&count); err != nil || count != 0 {
		t.Fatalf("limits applied before approval: %d %v", count, err)
	}
	ownerActor := mustAuthorize(t, service, owner, target, WorkspaceRead)
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, proposal.ID, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var limit int64
	if err := db.QueryRow(`SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&limit); err != nil || limit != 3 {
		t.Fatalf("approved limit: %d %v", limit, err)
	}
	grants.Features.Exercise = true
	controls.Memberships.Value = 2
	preview, err = service.PreviewManagementPreset(ctx, actor, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err = service.ApplyManagementPreset(ctx, actor, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("second request: %+v %v", proposal, err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, proposal.ID, false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&limit); err != nil || limit != 3 {
		t.Fatalf("rejection changed limit: %d %v", limit, err)
	}
}

func TestManagementPresetInvitationSnapshot(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	manager := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, manager.UserID, manager.WorkspaceID, InvitationsManage)
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 4}}
	preset, err := service.SaveManagementPreset(ctx, actor, ManagementPreset{Name: "Initial", Controls: controls}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	controls.PresetID = id.EncodeKey(id.TypeManagementPreset, preset.ID)
	preview, err := service.PreviewManagementPresetInvitation(ctx, actor, "snapshot-owner@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, actor, "snapshot-owner@example.com", controls, preview.Token, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteManagementPreset(ctx, actor, preset.ID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	controls.Memberships.Value = 99
	owner := insertUser(t, service, db, "snapshot-owner@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), owner); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, owner)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding)
	if err != nil || offer.Controls == nil || offer.Controls.Memberships.Value != 4 {
		t.Fatalf("offer changed: %+v %v", offer.Controls, err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Snapshot"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var limit int64
	if err := db.QueryRow(`SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&limit); err != nil || limit != 4 {
		t.Fatalf("accepted limit: %d %v", limit, err)
	}
	var snapshots int
	if err := db.QueryRow(`SELECT COUNT(*) FROM management_preset_invitation_offers WHERE invitation_id = ?`, invitation.ID).Scan(&snapshots); err != nil || snapshots != 0 {
		t.Fatalf("retained offer credentials: %d %v", snapshots, err)
	}
	var auditMetadata string
	if err := db.QueryRow(`SELECT metadata FROM audit_events WHERE event_type = 'management_preset.applied' AND target_key = ?`, target).Scan(&auditMetadata); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(auditMetadata, controls.PresetID) || !strings.Contains(auditMetadata, `"value":4`) {
		t.Fatalf("missing preset provenance: %s", auditMetadata)
	}
}

func TestManagementPresetApprovalRejectsChangedControls(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	manager := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, manager.UserID, manager.WorkspaceID, InvitationsManage)
	initial := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "stale-owner@example.com", initial, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := insertUser(t, service, db, "stale-owner@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), owner); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, owner)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grants := initial
	grants.Features.Exercise = true
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 3}}
	preview, err := service.PreviewManagementPreset(ctx, actor, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := service.ApplyManagementPreset(ctx, actor, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal == nil {
		t.Fatalf("request: %+v %v", proposal, err)
	}
	value := int64(7)
	if err := service.SetManagedLimits(ctx, actor, target, ManagedWorkspaceLimits{Memberships: &value}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	ownerActor := mustAuthorize(t, service, owner, target, WorkspaceRead)
	view, err := service.ManagedWorkspaceGrants(ctx, ownerActor, target)
	if err != nil || view.Pending == nil || !view.Pending.Stale {
		t.Fatalf("stale proposal: %+v %v", view.Pending, err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, ownerActor, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("approved stale proposal: %v", err)
	}
	var limit int64
	if err := db.QueryRow(`SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&limit); err != nil || limit != 7 {
		t.Fatalf("changed limit: %d %v", limit, err)
	}
}

func TestManagementPresetLeavesAndResetsOnlySelectedLimits(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	manager := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, manager.UserID, manager.WorkspaceID, InvitationsManage)
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	invitation, err := service.CreateManagedWorkspaceInvitation(ctx, actor, "reset-owner@example.com", grants, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := insertUser(t, service, db, "reset-owner@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), owner); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, owner)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Managed"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := int64(8), int64(7), int64(9)
	if err := service.SetManagedLimits(ctx, actor, target, ManagedWorkspaceLimits{Descendants: &a, Memberships: &b, Clients: &c}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var clientsInstalled bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '7d1ad34f-e1f3-47a1-8e7a-5df7ff3d41a2')`).Scan(&clientsInstalled); err != nil {
		t.Fatal(err)
	}
	set := &PresetLimit{Action: PresetSet, Value: 4}
	controls := ManagementPresetControls{Memberships: &PresetLimit{Action: PresetReset}}
	if clientsInstalled {
		controls.Clients = set
	} else {
		controls.Descendants = set
	}
	preview, err := service.PreviewManagementPreset(ctx, actor, target, controls)
	if err != nil || preview.RequiresApproval {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	set.Value = 5
	if _, err := service.ApplyManagementPreset(ctx, actor, target, controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("changed proposal accepted: %v", err)
	}
	set.Value = 4
	proposal, err := service.ApplyManagementPreset(ctx, actor, target, controls, preview.Token, AuditContext{})
	if err != nil || proposal != nil {
		t.Fatalf("apply: %+v %v", proposal, err)
	}
	view, err := service.ManagedLimits(ctx, actor, target)
	if err != nil || view.Direct.Descendants == nil || view.Direct.Memberships != nil || view.Direct.Clients == nil ||
		clientsInstalled && (*view.Direct.Descendants != 8 || *view.Direct.Clients != 4) ||
		!clientsInstalled && (*view.Direct.Descendants != 4 || *view.Direct.Clients != 9) {
		t.Fatalf("unexpected limits: %+v %v", view.Direct, err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '90700a5c-1541-42b5-b18d-7be054e90bb7'`); err != nil {
		t.Fatal(err)
	}
	controls = ManagementPresetControls{Memberships: &PresetLimit{Action: PresetSet, Value: 1}, Features: map[string]PresetAction{"catalog": PresetSet}}
	if _, err := service.PreviewManagementPreset(ctx, actor, target, controls); !errors.Is(err, ErrManagementPresetUnavailable) {
		t.Fatalf("unavailable feature accepted: %v", err)
	}
	view, err = service.ManagedLimits(ctx, actor, target)
	if err != nil || view.Direct.Memberships != nil {
		t.Fatalf("unavailable control changed limits: %+v %v", view.Direct, err)
	}
}

func TestManagementPresetReviewStalesWhenAncestorLimitChanges(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	rootActor := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	middle := insertWorkspace(t, service, db, "Middle")
	target := insertWorkspace(t, service, db, "Target")
	insertMembership(t, service, db, middle, root.UserID, Owner)
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true, Delegate: true}}
	for _, edge := range []struct{ child, parent WorkspaceID }{{middle, root.WorkspaceID}, {target, middle}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, timestamp(service.now()), encodeManagementGrants(grants)); err != nil {
			t.Fatal(err)
		}
	}
	middleActor := mustAuthorize(t, service, root.UserID, middle, WorkspaceUpdate)
	controls := ManagementPresetControls{Memberships: &PresetLimit{Action: PresetSet, Value: 3}}
	preview, err := service.PreviewManagementPreset(ctx, middleActor, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	limit := int64(8)
	if err := service.SetManagedLimits(ctx, rootActor, middle, ManagedWorkspaceLimits{Memberships: &limit}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.SetManagedLimits(ctx, rootActor, middle, ManagedWorkspaceLimits{}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplyManagementPreset(ctx, middleActor, target, controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("accepted review after ancestor limit change: %v", err)
	}
	preview, err = service.PreviewManagementPreset(ctx, middleActor, target, controls)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetManagedLimits(ctx, rootActor, middle, ManagedWorkspaceLimits{RetainedBytes: &limit}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplyManagementPreset(ctx, middleActor, target, controls, preview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("accepted review after ancestor retained-byte limit change: %v", err)
	}
}
