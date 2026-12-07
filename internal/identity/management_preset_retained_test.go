package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestManagementPresetRetainedBytesInvitationAndConsent(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	manager := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, RetainedBytes: &PresetLimit{Action: PresetSet, Value: 42}}
	if _, err := service.SaveManagementPreset(ctx, manager, ManagementPreset{Name: "File limit", Controls: controls}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	saved, err := service.ListManagementPresets(ctx, manager)
	if err != nil || len(saved) != 1 || saved[0].Controls.RetainedBytes == nil || saved[0].Controls.RetainedBytes.Value != 42 {
		t.Fatalf("saved retained-byte preset: %+v %v", saved, err)
	}
	preview, err := service.PreviewManagementPresetInvitation(ctx, manager, "retained-owner@example.com", controls)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, manager, "retained-owner@example.com", controls, preview.Token, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	controls.RetainedBytes.Value = 99
	saved, err = service.ListManagementPresets(ctx, manager)
	if err != nil || len(saved) != 1 || saved[0].Controls.RetainedBytes == nil || saved[0].Controls.RetainedBytes.Value != 42 {
		t.Fatalf("customization changed saved preset: %+v %v", saved, err)
	}
	user := insertUser(t, service, db, "retained-owner@example.com")
	if _, err := db.Exec(`UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(service.now()), user); err != nil {
		t.Fatal(err)
	}
	session := ownershipTestSession(t, service, user)
	handoff, err := service.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := service.ManagedWorkspaceInvitationOffer(ctx, session, handoff.Token, handoff.Binding)
	if err != nil || offer.Controls == nil || offer.Controls.RetainedBytes == nil || offer.Controls.RetainedBytes.Value != 42 {
		t.Fatalf("captured offer: %+v %v", offer.Controls, err)
	}
	target, err := service.AcceptManagedWorkspaceInvitation(ctx, session, handoff.Token, handoff.Binding, WorkspaceCreateInput{Name: "Child"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want *int64) {
		t.Helper()
		view, err := service.ManagedLimits(ctx, manager, target)
		if err != nil || (view.Direct.RetainedBytes == nil) != (want == nil) || want != nil && *view.Direct.RetainedBytes != *want {
			t.Fatalf("retained-byte limit: %+v %v", view.Direct, err)
		}
	}
	value := int64(42)
	check(&value)
	apply := func(controls ManagementPresetControls) *ManagedGrantProposal {
		t.Helper()
		preview, err := service.PreviewManagementPreset(ctx, manager, target, controls)
		if err != nil {
			t.Fatal(err)
		}
		proposal, err := service.ApplyManagementPreset(ctx, manager, target, controls, preview.Token, AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return proposal
	}
	apply(ManagementPresetControls{Memberships: &PresetLimit{Action: PresetSet, Value: 4}})
	check(&value)
	apply(ManagementPresetControls{RetainedBytes: &PresetLimit{Action: PresetSet, Value: 30}})
	value = 30
	check(&value)
	grants.Features.Exercise = true
	legacyControls := ManagementPresetControls{Grants: &grants, RetainedBytes: &PresetLimit{Action: PresetSet, Value: 0}}
	legacyReview, err := service.PreviewManagementPreset(ctx, manager, target, legacyControls)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE management_preset_reviews SET controls = REPLACE(controls, ',"value":0', '') WHERE secret_hash = ?`, hashSecret(legacyReview.Token)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplyManagementPreset(ctx, manager, target, legacyControls, legacyReview.Token, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("unreviewed legacy zero ceiling accepted: %v", err)
	}
	check(&value)
	proposal := apply(ManagementPresetControls{Grants: &grants, RetainedBytes: &PresetLimit{Action: PresetSet, Value: 0}})
	if proposal == nil {
		t.Fatal("expansion applied before approval")
	}
	check(&value)
	owner := mustAuthorize(t, service, user, target, WorkspaceRead)
	ownerView, err := service.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || ownerView.Pending == nil {
		t.Fatalf("pending owner review: %+v %v", ownerView.Pending, err)
	}
	review, err := json.Marshal(ownerView.Pending.Controls)
	if err != nil || !strings.Contains(string(review), `"retainedBytes":{"action":"set","value":0}`) {
		t.Fatalf("owner review omitted zero ceiling: %s %v", review, err)
	}
	changed, memberships := int64(31), int64(4)
	if err := service.SetManagedLimits(ctx, manager, target, ManagedWorkspaceLimits{Memberships: &memberships, RetainedBytes: &changed}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); !errors.Is(err, ErrManagedGrantStale) {
		t.Fatalf("approved proposal after retained-byte change: %v", err)
	}
	check(&changed)
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.SetManagedLimits(ctx, manager, target, ManagedWorkspaceLimits{Memberships: &memberships, RetainedBytes: &value}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	check(&value)
	proposal = apply(ManagementPresetControls{Grants: &grants, RetainedBytes: &PresetLimit{Action: PresetSet, Value: 0}})
	if proposal == nil {
		t.Fatal("expected owner approval")
	}
	if _, err := db.Exec(`UPDATE management_preset_proposals SET controls = REPLACE(controls, ',"value":0', '') WHERE proposal_id = ?`, proposal.ID); err != nil {
		t.Fatal(err)
	}
	ownerView, err = service.ManagedWorkspaceGrants(ctx, owner, target)
	if err != nil || ownerView.Pending == nil {
		t.Fatalf("legacy owner review: %+v %v", ownerView.Pending, err)
	}
	review, err = json.Marshal(ownerView.Pending.Controls)
	if err != nil || !strings.Contains(string(review), `"retainedBytes":{"action":"set","value":0}`) {
		t.Fatalf("legacy owner review omitted zero ceiling: %s %v", review, err)
	}
	if err := service.ResolveManagedWorkspaceGrants(ctx, owner, proposal.ID, true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	value = 0
	check(&value)
	apply(ManagementPresetControls{RetainedBytes: &PresetLimit{Action: PresetReset}})
	check(nil)
	if _, err := service.PreviewManagementPreset(ctx, manager, target, ManagementPresetControls{RetainedBytes: &PresetLimit{Action: PresetSet, Value: -1}}); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("negative retained-byte limit accepted: %v", err)
	}
	if _, err := service.PreviewManagementPresetInvitation(ctx, manager, "other@example.com", ManagementPresetControls{RetainedBytes: &PresetLimit{Action: PresetSet, Value: 1}}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("retained-byte control without grant accepted: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '14a7899d-32f3-4281-b572-b8b1f4040613'`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PreviewManagementPreset(ctx, manager, target, ManagementPresetControls{RetainedBytes: &PresetLimit{Action: PresetSet, Value: 1}}); !errors.Is(err, ErrManagementPresetUnavailable) {
		t.Fatalf("uninstalled file metric accepted: %v", err)
	}
	if _, err := service.PreviewManagementPresetInvitation(ctx, manager, "other@example.com", ManagementPresetControls{Grants: &grants, RetainedBytes: &PresetLimit{Action: PresetSet, Value: 1}}); !errors.Is(err, ErrManagementPresetUnavailable) {
		t.Fatalf("uninstalled file metric accepted in invitation: %v", err)
	}
}
