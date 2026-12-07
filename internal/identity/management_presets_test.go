package identity

import (
	"context"
	"errors"
	"testing"
)

func TestManagementPresetOwnershipAndCopies(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	manager := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, manager.UserID, manager.WorkspaceID, InvitationsManage)
	original := ManagementPreset{Name: "Standard", Controls: ManagementPresetControls{Clients: &PresetLimit{Action: PresetSet, Value: 10}, Features: map[string]PresetAction{"clients": PresetReset}}}
	preset, err := service.SaveManagementPreset(ctx, actor, original, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := service.ListManagementPresets(ctx, actor)
	if err != nil || len(listed) != 1 || listed[0].Controls.Clients.Value != 10 {
		t.Fatalf("list: %+v %v", listed, err)
	}
	listed[0].Controls.Clients.Value = 1
	listed[0].Controls.Features["clients"] = PresetSet
	listed, err = service.ListManagementPresets(ctx, actor)
	if err != nil || listed[0].Controls.Clients.Value != 10 || listed[0].Controls.Features["clients"] != PresetReset {
		t.Fatalf("saved preset changed: %+v %v", listed, err)
	}
	member := insertUser(t, service, db, "preset-member@example.com")
	insertMembership(t, service, db, actor.WorkspaceID, member, Member)
	memberActor := Principal{UserID: member, WorkspaceID: actor.WorkspaceID}
	if _, err := service.ListManagementPresets(ctx, memberActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member listed presets: %v", err)
	}
	if err := service.DeleteManagementPreset(ctx, memberActor, preset.ID, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member deleted preset: %v", err)
	}
	if err := service.DeleteManagementPreset(ctx, actor, preset.ID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	listed, err = service.ListManagementPresets(ctx, actor)
	if err != nil || len(listed) != 0 {
		t.Fatalf("deleted preset still visible: %+v %v", listed, err)
	}
}

func TestPresetInvitationRequiresCurrentTokenScope(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	token, err := service.CreateAPIToken(ctx, actor, "invitation-only", []Permission{"invitations:create"}, nil, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	tokenActor, err := service.AuthenticateAPIToken(ctx, token.Secret, "invitations:create", AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Memberships: &PresetLimit{Action: PresetSet, Value: 4}}
	if _, err := service.CreateManagedWorkspaceInvitationWithPreset(ctx, tokenActor, "recipient@example.com", controls, "", AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("token without workspace update created controlled invitation: %v", err)
	}
}

func TestPresetInvitationRejectsUnavailableMetric(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	actor := mustAuthorize(t, service, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	if _, err := db.Exec(`DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '7d1ad34f-e1f3-47a1-8e7a-5df7ff3d41a2'`); err != nil {
		t.Fatal(err)
	}
	grants := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	controls := ManagementPresetControls{Grants: &grants, Clients: &PresetLimit{Action: PresetSet, Value: 4}}
	if _, err := service.PreviewManagementPresetInvitation(ctx, actor, "recipient@example.com", controls); !errors.Is(err, ErrManagementPresetUnavailable) {
		t.Fatalf("unavailable metric accepted: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_invitations`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unavailable metric created invitation: %d %v", count, err)
	}
}
