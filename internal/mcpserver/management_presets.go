package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type managementPresetInput struct {
	WorkspaceID workspaceShortID         `json:"workspaceId"`
	PresetID    string                   `json:"presetId,omitempty"`
	Name        string                   `json:"name"`
	Description string                   `json:"description,omitempty"`
	Controls    managementinput.Controls `json:"controls"`
}

type managementPresetDeleteInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	PresetID    string           `json:"presetId"`
}

type managementPresetReviewInput struct {
	WorkspaceID workspaceShortID         `json:"workspaceId"`
	TargetID    workspaceShortID         `json:"targetId"`
	Controls    managementinput.Controls `json:"controls"`
}

type managementPresetApplyInput struct {
	WorkspaceID workspaceShortID         `json:"workspaceId"`
	TargetID    workspaceShortID         `json:"targetId"`
	Controls    managementinput.Controls `json:"controls"`
	ReviewToken string                   `json:"reviewToken"`
}

type managementPresetReviewOutput struct {
	ReviewToken      string                            `json:"reviewToken"`
	Revision         int64                             `json:"revision"`
	Controls         identity.ManagementPresetControls `json:"controls"`
	Connection       *identity.PresetConnectionSummary `json:"connection,omitempty"`
	RequiresApproval bool                              `json:"requiresApproval"`
}

type managementPresetOutput struct {
	ID          string                            `json:"id"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type managementPresetListOutput struct {
	Presets []managementPresetOutput `json:"presets"`
}

func managementPresetToolOutput(p identity.ManagementPreset) managementPresetOutput {
	return managementPresetOutput{ID: id.EncodeKey(id.TypeManagementPreset, p.ID), Name: p.Name, Description: p.Description, Controls: p.Controls}
}

func registerManagementPresetTools(h *handler, server *mcp.Server) {
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue}
	write := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &trueValue, IdempotentHint: false, OpenWorldHint: &falseValue}
	addTool(server, h, &mcp.Tool{Name: "management_presets_list_v1", Description: "List saved management presets without credentials.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedGrantOwnerInput) (managementPresetListOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managementPresetListOutput{}, run
		}
		presets, err := h.identity.ListManagementPresets(ctx, actor)
		run.err = managementToolError(err)
		out := managementPresetListOutput{Presets: make([]managementPresetOutput, 0, len(presets))}
		for _, preset := range presets {
			out.Presets = append(out.Presets, managementPresetToolOutput(preset))
		}
		return out, run
	})
	addTool(server, h, &mcp.Tool{Name: "management_presets_save_v1", Description: "Create or replace a saved preset. Changes affect future uses only.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managementPresetInput) (managementPresetOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managementPresetOutput{}, run
		}
		var key int64
		if input.PresetID != "" {
			var err error
			key, err = id.DecodeKey(id.TypeManagementPreset, input.PresetID)
			if err != nil {
				run.err = invalidParameters()
				return managementPresetOutput{}, run
			}
		}
		controls, valid := input.Controls.Snapshot()
		if !valid {
			run.err = invalidParameters()
			return managementPresetOutput{}, run
		}
		snapshot, _ := json.Marshal(input.Controls)
		pending, err := approvalGate(req, "management_presets_save_v1", input, fmt.Sprintf("Save preset %q with controls %s? Existing targets, proposals and invitations will not change.", input.Name, snapshot))
		if err != nil {
			run.err = err
			return managementPresetOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managementPresetOutput{}, run
		}
		preset, err := h.identity.SaveManagementPreset(ctx, actor, identity.ManagementPreset{ID: key, Name: input.Name, Description: input.Description, Controls: controls}, auditContext(req))
		run.err = managementToolError(err)
		return managementPresetToolOutput(preset), run
	})
	addTool(server, h, &mcp.Tool{Name: "management_presets_delete_v1", Description: "Delete a saved preset without changing existing targets, proposals or invitations.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managementPresetDeleteInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		key, err := id.DecodeKey(id.TypeManagementPreset, input.PresetID)
		if workspace == 0 || actor.WorkspaceID != workspace || err != nil {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		pending, err := approvalGate(req, "management_presets_delete_v1", input, "Delete this saved preset? Existing targets, proposals and invitations will not change.")
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		run.err = managementToolError(h.identity.DeleteManagementPreset(ctx, actor, key, auditContext(req)))
		return managedGrantMutationOutput{Status: "deleted"}, run
	})
	addTool(server, h, &mcp.Tool{Name: "management_preset_preview_v1", Description: "Validate and review one customized preset snapshot for a managed target.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managementPresetReviewInput) (managementPresetReviewOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		target := identity.ParseWorkspaceIDOrZero(string(input.TargetID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || target == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managementPresetReviewOutput{}, run
		}
		controls, valid := input.Controls.Snapshot()
		if !valid {
			run.err = invalidParameters()
			return managementPresetReviewOutput{}, run
		}
		preview, err := h.identity.PreviewManagementPreset(ctx, actor, target, controls)
		run.err = managementToolError(err)
		return managementPresetReviewOutput{ReviewToken: preview.Token, Revision: preview.Revision, Controls: preview.Controls, Connection: preview.Connection, RequiresApproval: preview.RequiresApproval}, run
	})
	addTool(server, h, &mcp.Tool{Name: "management_preset_apply_v1", Description: "Apply the exact reviewed snapshot, or request owner approval for the entire update.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managementPresetApplyInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		target := identity.ParseWorkspaceIDOrZero(string(input.TargetID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || target == 0 || actor.WorkspaceID != workspace || input.ReviewToken == "" || len(input.ReviewToken) > 4096 {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		controls, valid := input.Controls.Snapshot()
		if !valid {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		snapshot, _ := json.Marshal(input.Controls)
		pending, err := approvalGate(req, "management_preset_apply_v1", input, fmt.Sprintf("Apply reviewed controls to target %s: %s. Grant expansions hold the whole update pending owner approval.", input.TargetID, snapshot))
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		proposal, err := h.identity.ApplyManagementPreset(ctx, actor, target, controls, input.ReviewToken, auditContext(req))
		run.err = managementToolError(err)
		status := "updated"
		if proposal != nil {
			status = "approval_requested"
		}
		return managedGrantMutationOutput{Status: status}, run
	})
}
