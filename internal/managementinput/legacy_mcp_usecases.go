package managementinput

// Legacy-ID MCP descriptors for tools that predate the registry. They reuse
// the same identity/workspaceemail service calls and output views as their
// registry successors under different IDs, keep the legacy token scopes, and
// expose only the MCP surface so no API/UI route or contract ID changes.

import (
	"context"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func managedConnectionReviewLegacyUseCase(connections *workspaceemail.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_connection_review_v1", "Review managed email connection",
			"Review managed email connection changes without revealing credentials.",
			identity.WorkspaceUpdate, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedConnectionInput) (usecases.Reply[any], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			view, err := connections.Managed(ctx, ex.Actor, targetID)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			return usecases.Reply[any]{
				Data:      managedConnectionsViewOf(ex.WorkspaceID, view),
				Summary:   "Reviewed managed email connection.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
	)
}

func managedLimitsRevisionLegacyUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_limits_revision_v1", "Read managed limits revision",
			"Read the revision needed to update an authorized managed workspace's limits.",
			identity.Permission("invitations:create"), usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedGrantInput) (usecases.Reply[managedLimitsRevisionView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedLimitsRevisionView]{}, err
			}
			revision, err := identityService.ManagedLimitsRevisionForWrite(ctx, ex.Actor, targetID)
			if err != nil {
				return usecases.Reply[managedLimitsRevisionView]{}, err
			}
			return usecases.Reply[managedLimitsRevisionView]{
				Data:      managedLimitsRevisionView{Revision: revision},
				Summary:   "Read the managed limits revision.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
	)
}

func managementPresetsSaveLegacyUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("management_presets_save_v1", "Save management preset",
			"Create or replace a saved preset. Changes affect future uses only.",
			identity.Permission("invitations:create"), usecases.OrdinaryAction(),
			"management_preset.saved", "Delete the saved preset; existing targets, proposals, and invitations do not change.",
			usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementPresetSaveInput) (usecases.Reply[managementPresetView], error) {
			controls, valid := input.Controls.Snapshot()
			if !valid {
				return usecases.Reply[managementPresetView]{}, invalidInput("grants must be complete and set limits require a value")
			}
			var key int64
			if input.PresetID != "" {
				decoded, err := id.DecodeKey(id.TypeManagementPreset, input.PresetID)
				if err != nil {
					return usecases.Reply[managementPresetView]{}, invalidInput("presetId is invalid")
				}
				key = decoded
			}
			preset, err := identityService.SaveManagementPreset(ctx, ex.Actor, identity.ManagementPreset{
				ID: key, Name: input.Name, Description: input.Description, Controls: controls,
			}, auditOf(ex))
			if err != nil {
				return usecases.Reply[managementPresetView]{}, err
			}
			view := managementPresetViewOf(preset)
			return usecases.Reply[managementPresetView]{
				Data: view, Summary: "Saved management preset " + preset.Name + ".",
				Reference: &usecases.Reference{Type: "management_preset", ID: view.ID, Title: preset.Name},
			}, nil
		},
	)
}

func managementPresetsDeleteLegacyUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("management_presets_delete_v1", "Delete management preset",
			"Delete a saved preset without changing existing targets, proposals or invitations.",
			identity.Permission("invitations:create"), usecases.OrdinaryAction(),
			"management_preset.deleted", "Recreate the preset controls if future uses still need them.",
			usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementPresetDeleteInput) (usecases.Reply[managedGrantMutationView], error) {
			key, err := id.DecodeKey(id.TypeManagementPreset, input.PresetID)
			if err != nil {
				return usecases.Reply[managedGrantMutationView]{}, invalidInput("presetId is invalid")
			}
			if err := identityService.DeleteManagementPreset(ctx, ex.Actor, key, auditOf(ex)); err != nil {
				return usecases.Reply[managedGrantMutationView]{}, err
			}
			return usecases.Reply[managedGrantMutationView]{
				Data:      managedGrantMutationView{Status: "deleted"},
				Summary:   "Deleted management preset.",
				Reference: &usecases.Reference{Type: "management_preset", ID: input.PresetID},
			}, nil
		},
	)
}
