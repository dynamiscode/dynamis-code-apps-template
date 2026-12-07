package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type lifecycleInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
}
type lifecycleScheduleInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	At          time.Time        `json:"at"`
}
type lifecycleChild struct {
	ID   identity.WorkspaceID `json:"id"`
	Name string               `json:"name"`
}
type lifecyclePreview struct {
	WorkspaceID      identity.WorkspaceID `json:"workspaceId"`
	WorkspaceName    string               `json:"workspaceName"`
	ManagerID        identity.WorkspaceID `json:"managerId"`
	ManagerName      string               `json:"managerName"`
	DirectChildren   []lifecycleChild     `json:"directChildren"`
	RecoveryDeadline time.Time            `json:"recoveryDeadline"`
	ScheduledAt      *time.Time           `json:"scheduledAt"`
	ConsequenceToken string               `json:"consequenceToken"`
	AffectedControls []string             `json:"affectedControls"`
}
type lifecycleRecovery struct {
	WorkspaceID       identity.WorkspaceID `json:"workspaceId"`
	WorkspaceName     string               `json:"workspaceName"`
	ManagerID         identity.WorkspaceID `json:"managerId"`
	ManagerName       string               `json:"managerName"`
	RecoveryDeadline  time.Time            `json:"recoveryDeadline"`
	UnavailableReason string               `json:"unavailableReason"`
}
type lifecycleRecoveryList struct {
	Workspaces []lifecycleRecovery `json:"workspaces"`
}

func lifecycleToolError(err error) error {
	switch {
	case errors.Is(err, identity.ErrNotFound), errors.Is(err, identity.ErrForbidden):
		return &toolError{category: "not_found", message: "workspace not found"}
	case errors.Is(err, identity.ErrWorkspaceDeletionRoot):
		return &toolError{category: "conflict", message: "an unmanaged root workspace cannot be deleted; contact an instance administrator for assistance"}
	case errors.Is(err, identity.ErrWorkspaceDeletionChanged):
		return &toolError{category: "conflict", message: "deletion consequences changed; review them again"}
	case errors.Is(err, identity.ErrWorkspaceRecoveryUnavailable):
		return &toolError{category: "conflict", message: "workspace recovery is unavailable"}
	case errors.Is(err, identity.ErrInvalidProfile):
		return invalidParameters()
	default:
		return publicError(err)
	}
}

func registerLifecycleTools(h *handler, server *mcp.Server) {
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue}
	write := &mcp.ToolAnnotations{DestructiveHint: &trueValue, OpenWorldHint: &falseValue}
	addTool(server, h, &mcp.Tool{Name: "workspace_deletion_preview_v1", Description: "Preview deletion and direct-child promotion as the workspace owner.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input lifecycleInput) (lifecyclePreview, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace {
			run.err = lifecycleToolError(identity.ErrNotFound)
			return lifecyclePreview{}, run
		}
		v, err := h.identity.PreviewWorkspaceDeletion(ctx, actor)
		run.err = lifecycleToolError(err)
		children := make([]lifecycleChild, 0, len(v.DirectChildren))
		for _, child := range v.DirectChildren {
			children = append(children, lifecycleChild{child.ID, child.Name})
		}
		return lifecyclePreview{v.WorkspaceID, v.WorkspaceName, v.ManagerID, v.ManagerName, children, v.RecoveryDeadline, v.ScheduledAt, v.ConsequenceToken, v.AffectedControls}, run
	})
	addTool(server, h, &mcp.Tool{Name: "workspace_deletion_schedule_v1", Description: "Schedule deletion; owner authority and consequences are rechecked at execution.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input lifecycleScheduleInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace || input.At.IsZero() {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		v, err := h.identity.PreviewWorkspaceDeletion(ctx, actor)
		if err != nil {
			run.err = lifecycleToolError(err)
			return managedGrantMutationOutput{}, run
		}
		binding := struct {
			Input lifecycleScheduleInput
			Token string
		}{input, v.ConsequenceToken}
		pending, err := approvalGate(req, "workspace_deletion_schedule_v1", binding, fmt.Sprintf("Schedule deletion of %s at %s. Direct children: %v. New manager: %s. Affected controls: %v. Children do not return on restoration. Authority and consequences will be rechecked.", v.WorkspaceName, input.At.Format(time.RFC3339), v.DirectChildren, v.ManagerName, v.AffectedControls))
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		run.err = lifecycleToolError(h.identity.ScheduleWorkspaceDeletion(ctx, actor, input.At, v.ConsequenceToken, auditContext(req)))
		return managedGrantMutationOutput{Status: "scheduled"}, run
	})
	addTool(server, h, &mcp.Tool{Name: "workspace_deletion_cancel_v1", Description: "Cancel scheduled workspace deletion.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input lifecycleInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace {
			run.err = lifecycleToolError(identity.ErrNotFound)
			return managedGrantMutationOutput{}, run
		}
		run.err = lifecycleToolError(h.identity.CancelWorkspaceDeletion(ctx, actor, auditContext(req)))
		return managedGrantMutationOutput{Status: "canceled"}, run
	})
	addTool(server, h, &mcp.Tool{Name: "workspace_delete_v1", Description: "Delete a workspace and promote its direct children.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input lifecycleInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace {
			run.err = lifecycleToolError(identity.ErrNotFound)
			return managedGrantMutationOutput{}, run
		}
		v, err := h.identity.PreviewWorkspaceDeletion(ctx, actor)
		if err != nil {
			run.err = lifecycleToolError(err)
			return managedGrantMutationOutput{}, run
		}
		binding := struct {
			Input lifecycleInput
			Token string
		}{input, v.ConsequenceToken}
		pending, err := approvalGate(req, "workspace_delete_v1", binding, fmt.Sprintf("Delete %s. Direct children: %v. New manager: %s. Affected controls: %v. Children do not return on restoration. Recovery deadline: %s.", v.WorkspaceName, v.DirectChildren, v.ManagerName, v.AffectedControls, v.RecoveryDeadline.Format(time.RFC3339)))
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		run.err = lifecycleToolError(h.identity.DeleteWorkspace(ctx, actor, v.ConsequenceToken, auditContext(req)))
		return managedGrantMutationOutput{Status: "deleted"}, run
	})
	addTool(server, h, &mcp.Tool{Name: "recoverable_workspaces_list_v1", Description: "List workspaces recoverable by the authenticated former owner without feature data.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input struct{}) (lifecycleRecoveryList, toolRun) {
		actor := principal(req)
		run := toolRun{workspaceID: actor.WorkspaceID}
		items, err := h.identity.ListRecoverableWorkspaces(ctx, actor)
		run.err = lifecycleToolError(err)
		result := make([]lifecycleRecovery, 0, len(items))
		for _, v := range items {
			result = append(result, lifecycleRecovery{v.WorkspaceID, v.WorkspaceName, v.ManagerID, v.ManagerName, v.RecoveryDeadline, v.UnavailableReason})
		}
		return lifecycleRecoveryList{result}, run
	})
	addTool(server, h, &mcp.Tool{Name: "workspace_restore_v1", Description: "Restore a recoverable workspace under its original manager; promoted children remain in place.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input lifecycleInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: actor.WorkspaceID}
		if workspace == 0 {
			run.err = lifecycleToolError(identity.ErrNotFound)
			return managedGrantMutationOutput{}, run
		}
		items, err := h.identity.ListRecoverableWorkspaces(ctx, actor)
		if err != nil {
			run.err = lifecycleToolError(err)
			return managedGrantMutationOutput{}, run
		}
		var found *identity.RecoverableWorkspace
		for i := range items {
			if items[i].WorkspaceID == workspace {
				found = &items[i]
				break
			}
		}
		if found == nil {
			run.err = lifecycleToolError(identity.ErrNotFound)
			return managedGrantMutationOutput{}, run
		}
		if found.UnavailableReason != "" {
			run.err = lifecycleToolError(identity.ErrWorkspaceRecoveryUnavailable)
			return managedGrantMutationOutput{}, run
		}
		pending, err := approvalGate(req, "workspace_restore_v1", input, fmt.Sprintf("Restore %s under %s. Promoted children remain in place. Restoration can exceed limits and block future growth.", found.WorkspaceName, found.ManagerName))
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		run.err = lifecycleToolError(h.identity.RestoreWorkspace(ctx, actor, workspace, auditContext(req)))
		return managedGrantMutationOutput{Status: "restored"}, run
	})
}
