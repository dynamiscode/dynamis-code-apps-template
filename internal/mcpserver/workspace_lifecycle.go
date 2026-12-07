package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	ID   string `json:"id"`
	Name string `json:"name"`
}
type lifecyclePreview struct {
	WorkspaceID      string                              `json:"workspaceId"`
	WorkspaceName    string                              `json:"workspaceName"`
	ManagerID        string                              `json:"managerId"`
	ManagerName      string                              `json:"managerName"`
	DirectChildren   []lifecycleChild                    `json:"directChildren"`
	RecoveryDeadline time.Time                           `json:"recoveryDeadline"`
	ScheduledAt      *time.Time                          `json:"scheduledAt"`
	ConsequenceToken string                              `json:"consequenceToken"`
	AffectedControls []string                            `json:"affectedControls"`
	ControlDetails   []identity.WorkspaceDeletionControl `json:"controlDetails"`
}
type lifecycleRecovery struct {
	WorkspaceID       string    `json:"workspaceId"`
	WorkspaceName     string    `json:"workspaceName"`
	ManagerID         string    `json:"managerId"`
	ManagerName       string    `json:"managerName"`
	RecoveryDeadline  time.Time `json:"recoveryDeadline"`
	UnavailableReason string    `json:"unavailableReason"`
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

func (h *handler) deletionApproval(ctx context.Context, req *mcp.CallToolRequest, actor identity.Principal, tool string, input any, message func(identity.WorkspaceDeletionPreview) string) (string, *mcp.CallToolResult, error) {
	response, answered := req.Params.InputResponses[approvalInputID]
	bind := func(token string) string {
		return approvalState(tool, struct {
			Actor string
			Input any
			Token string
		}{actor.UserID.String(), input, token})
	}
	if answered {
		token, state, ok := strings.Cut(req.Params.RequestState, ".")
		if !ok || token == "" || state != bind(token) {
			return "", nil, lifecycleToolError(identity.ErrWorkspaceDeletionChanged)
		}
		if confirmed, ok := response.(*mcp.ElicitResult); !ok || confirmed.Action != "accept" || confirmed.Content["confirm"] != true {
			return "", nil, &toolError{category: "approval_declined", message: "human approval was declined"}
		}
		return token, nil, nil
	}
	preview, err := h.identity.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		return "", nil, lifecycleToolError(err)
	}
	return "", &mcp.CallToolResult{
		InputRequests: mcp.InputRequestMap{approvalInputID: &mcp.ElicitParams{Mode: "form", Message: message(preview), RequestedSchema: approvalSchema}},
		RequestState:  preview.ConsequenceToken + "." + bind(preview.ConsequenceToken),
	}, nil
}

func deletionChildNames(children []identity.WorkspaceSummary) []lifecycleChild {
	result := make([]lifecycleChild, 0, len(children))
	for _, child := range children {
		result = append(result, lifecycleChild{child.ID.String(), child.Name})
	}
	return result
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
			children = append(children, lifecycleChild{child.ID.String(), child.Name})
		}
		if v.AffectedControls == nil {
			v.AffectedControls = []string{}
		}
		if v.ControlDetails == nil {
			v.ControlDetails = []identity.WorkspaceDeletionControl{}
		}
		return lifecyclePreview{v.WorkspaceID.String(), v.WorkspaceName, v.ManagerID.String(), v.ManagerName, children, v.RecoveryDeadline, v.ScheduledAt, v.ConsequenceToken, v.AffectedControls, v.ControlDetails}, run
	})
	addTool(server, h, &mcp.Tool{Name: "workspace_deletion_schedule_v1", Description: "Schedule deletion; owner authority and consequences are rechecked at execution.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input lifecycleScheduleInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace || input.At.IsZero() {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		token, pending, err := h.deletionApproval(ctx, req, actor, "workspace_deletion_schedule_v1", input, func(v identity.WorkspaceDeletionPreview) string {
			return fmt.Sprintf("Schedule deletion of %s at %s. Direct children: %v. New manager: %s. Affected controls and connections: %+v. Children do not return on restoration. Authority and consequences will be rechecked.", v.WorkspaceName, input.At.Format(time.RFC3339), deletionChildNames(v.DirectChildren), v.ManagerName, v.ControlDetails)
		})
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		run.err = lifecycleToolError(h.identity.ScheduleWorkspaceDeletion(ctx, actor, input.At, token, auditContext(req)))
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
		token, pending, err := h.deletionApproval(ctx, req, actor, "workspace_delete_v1", input, func(v identity.WorkspaceDeletionPreview) string {
			return fmt.Sprintf("Delete %s. Direct children: %v. New manager: %s. Affected controls and connections: %+v. Children do not return on restoration. Recovery deadline: %s.", v.WorkspaceName, deletionChildNames(v.DirectChildren), v.ManagerName, v.ControlDetails, v.RecoveryDeadline.Format(time.RFC3339))
		})
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		run.err = lifecycleToolError(h.identity.DeleteWorkspace(ctx, actor, token, auditContext(req)))
		return managedGrantMutationOutput{Status: "deleted"}, run
	})
	addTool(server, h, &mcp.Tool{Name: "recoverable_workspaces_list_v1", Description: "List workspaces recoverable by the authenticated former owner without feature data.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input struct{}) (lifecycleRecoveryList, toolRun) {
		actor := principal(req)
		run := toolRun{workspaceID: actor.WorkspaceID}
		items, err := h.identity.ListRecoverableWorkspaces(ctx, actor)
		run.err = lifecycleToolError(err)
		result := make([]lifecycleRecovery, 0, len(items))
		for _, v := range items {
			result = append(result, lifecycleRecovery{v.WorkspaceID.String(), v.WorkspaceName, v.ManagerID.String(), v.ManagerName, v.RecoveryDeadline, v.UnavailableReason})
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
