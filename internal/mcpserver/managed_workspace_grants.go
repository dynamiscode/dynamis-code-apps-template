package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type managedGrantInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	TargetID    workspaceShortID `json:"targetId"`
}
type managedGrantUpdateInput struct {
	WorkspaceID workspaceShortID          `json:"workspaceId"`
	TargetID    workspaceShortID          `json:"targetId"`
	Revision    int64                     `json:"revision"`
	Grants      identity.ManagementGrants `json:"grants"`
}
type managedGrantOwnerInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
}
type managedGrantResolveInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	ProposalID  string           `json:"proposalId"`
	Approve     bool             `json:"approve"`
}
type managedGrantProposalOutput struct {
	ID         string                             `json:"id"`
	Grants     identity.ManagementGrants          `json:"grants"`
	Controls   *identity.ManagementPresetControls `json:"controls,omitempty"`
	Connection *identity.PresetConnectionSummary  `json:"connection,omitempty"`
	CreatedAt  time.Time                          `json:"createdAt"`
	ExpiresAt  *time.Time                         `json:"expiresAt,omitempty"`
	Expired    bool                               `json:"expired,omitempty"`
	Stale      bool                               `json:"stale"`
}
type managedGrantSourceOutput struct {
	WorkspaceID   string                    `json:"workspaceId"`
	WorkspaceName string                    `json:"workspaceName"`
	Grants        identity.ManagementGrants `json:"grants"`
}
type managedGrantChangeOutput struct {
	Action            string    `json:"action"`
	ActorID           string    `json:"actorId"`
	ManagingWorkspace string    `json:"managingWorkspace"`
	CreatedAt         time.Time `json:"createdAt"`
}
type managedGrantOutput struct {
	WorkspaceID           string                      `json:"workspaceId"`
	ManagingWorkspaceID   string                      `json:"managingWorkspaceId"`
	ManagingWorkspaceName string                      `json:"managingWorkspaceName"`
	Revision              int64                       `json:"revision"`
	Direct                identity.ManagementGrants   `json:"direct"`
	Effective             identity.ManagementGrants   `json:"effective"`
	Pending               *managedGrantProposalOutput `json:"pending,omitempty"`
	Sources               []managedGrantSourceOutput  `json:"sources"`
	Changes               []managedGrantChangeOutput  `json:"changes"`
}
type managedGrantMutationOutput struct {
	Status string `json:"status"`
}

func managementGrantOutput(view identity.ManagedGrantView) managedGrantOutput {
	out := managedGrantOutput{WorkspaceID: view.WorkspaceID.String(), ManagingWorkspaceID: view.ManagingWorkspaceID.String(), ManagingWorkspaceName: view.ManagingWorkspaceName, Revision: view.Revision, Direct: view.Direct, Effective: view.Effective, Sources: make([]managedGrantSourceOutput, 0, len(view.Sources)), Changes: make([]managedGrantChangeOutput, 0, len(view.Changes))}
	if view.Pending != nil {
		out.Pending = &managedGrantProposalOutput{ID: id.EncodeKey(id.TypeManagedGrantProposal, view.Pending.ID), Grants: view.Pending.Grants, Controls: view.Pending.Controls, Connection: view.Pending.Connection, CreatedAt: view.Pending.CreatedAt, Stale: view.Pending.Stale}
		out.Pending.Expired = view.Pending.Expired
		if !view.Pending.ExpiresAt.IsZero() {
			out.Pending.ExpiresAt = &view.Pending.ExpiresAt
		}
	}
	for _, source := range view.Sources {
		out.Sources = append(out.Sources, managedGrantSourceOutput{WorkspaceID: source.WorkspaceID.String(), WorkspaceName: source.WorkspaceName, Grants: source.Grants})
	}
	for _, change := range view.Changes {
		out.Changes = append(out.Changes, managedGrantChangeOutput{Action: change.Action, ActorID: change.Actor.String(), ManagingWorkspace: change.ManagingWorkspace, CreatedAt: change.CreatedAt})
	}
	return out
}
func managementToolError(err error) error {
	if errors.Is(err, identity.ErrManagedGrantExpired) {
		return &toolError{category: "conflict", message: "the request expired; the manager must submit a new request"}
	}
	if errors.Is(err, identity.ErrManagedGrantStale) {
		return &toolError{category: "conflict", message: "the request or authority changed; review current grants"}
	}
	if errors.Is(err, identity.ErrManagementPresetUnavailable) {
		control := strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
		return &toolError{category: "invalid_parameters", message: "the " + control + " control is unavailable; remove it or install the required feature"}
	}
	if errors.Is(err, identity.ErrInvalidProfile) {
		return &toolError{category: "invalid_parameters", message: "the preset name or controls are invalid"}
	}
	return publicError(err)
}

// WithManagement exposes grant management without granting workspace membership.
func WithManagement() Option {
	return registerManagementTools
}

func registerManagementTools(h *handler, server *mcp.Server) {
	registerManagedLimitTools(h, server)
	registerLifecycleTools(h, server)
	registerManagementPresetTools(h, server)
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue}
	write := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &falseValue, IdempotentHint: false, OpenWorldHint: &falseValue}
	addTool(server, h, &mcp.Tool{Name: "managed_grants_get_v1", Description: "Read management grants for an authorized managed workspace without accessing its data.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedGrantInput) (managedGrantOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		target := identity.ParseWorkspaceIDOrZero(string(input.TargetID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || target == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managedGrantOutput{}, run
		}
		view, err := h.identity.ManagedWorkspaceGrants(ctx, actor, target)
		run.err = managementToolError(err)
		return managementGrantOutput(view), run
	})
	addTool(server, h, &mcp.Tool{Name: "managed_grants_update_v1", Description: "Narrow direct grants immediately, or request owner approval of the complete expansion.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedGrantUpdateInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		target := identity.ParseWorkspaceIDOrZero(string(input.TargetID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || target == 0 || actor.WorkspaceID != workspace || input.Revision < 0 {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		view, err := h.identity.ManagedWorkspaceGrants(ctx, actor, target)
		if err != nil {
			run.err = managementToolError(err)
			return managedGrantMutationOutput{}, run
		}
		if view.Revision != input.Revision || view.ManagingWorkspaceID != workspace {
			run.err = managementToolError(identity.ErrManagedGrantStale)
			return managedGrantMutationOutput{}, run
		}
		response, answered := req.Params.InputResponses[approvalInputID]
		if !answered {
			preview, err := h.identity.PreviewManagedWorkspaceGrants(ctx, actor, target, input.Revision, input.Grants)
			if err != nil {
				run.err = managementToolError(err)
				return managedGrantMutationOutput{}, run
			}
			before, _ := json.Marshal(view.Direct)
			after, _ := json.Marshal(input.Grants)
			consequence := "Changes take effect immediately. Applied settings remain."
			if input.Grants.Expands(view.Direct) {
				consequence = "Nothing changes until the owner approves the entire request. Applied settings remain. If downstream authority impact changes, the request must be reviewed again."
			}
			impactText := "No downstream delegated authority is currently affected."
			if preview.Impact != (identity.ManagementGrants{}) {
				affected, _ := json.Marshal(preview.Impact)
				impactText = fmt.Sprintf("Affected downstream authority by category: %s.", affected)
			}
			message := fmt.Sprintf("Current grants: %s. Proposed grants: %s. %s %s", before, after, consequence, impactText)
			run.pending = &mcp.CallToolResult{
				InputRequests: mcp.InputRequestMap{approvalInputID: &mcp.ElicitParams{Mode: "form", Message: message, RequestedSchema: approvalSchema}},
				RequestState:  preview.Token + "." + approvalState("managed_grants_update_v1", input),
			}
			return managedGrantMutationOutput{}, run
		}
		token, state, ok := strings.Cut(req.Params.RequestState, ".")
		if !ok || state != approvalState("managed_grants_update_v1", input) {
			run.err = managementToolError(identity.ErrManagedGrantStale)
			return managedGrantMutationOutput{}, run
		}
		if confirmed, ok := response.(*mcp.ElicitResult); !ok || confirmed.Action != "accept" || confirmed.Content["confirm"] != true {
			run.err = &toolError{category: "approval_declined", message: "human approval was declined"}
			return managedGrantMutationOutput{}, run
		}
		proposal, err := h.identity.UpdateReviewedManagedWorkspaceGrants(ctx, actor, target, input.Revision, input.Grants, identity.ManagedGrantPreview{Token: token}, auditContext(req))
		run.err = managementToolError(err)
		status := "updated"
		if proposal != nil {
			status = "approval_requested"
		}
		return managedGrantMutationOutput{Status: status}, run
	})
	addTool(server, h, &mcp.Tool{Name: "management_grants_get_v1", Description: "Read the current workspace's management relationship and pending request.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedGrantOwnerInput) (managedGrantOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managedGrantOutput{}, run
		}
		view, err := h.identity.ManagedWorkspaceGrants(ctx, actor, workspace)
		run.err = managementToolError(err)
		return managementGrantOutput(view), run
	})
	addTool(server, h, &mcp.Tool{Name: "management_grants_resolve_v1", Description: "As a current owner, approve or reject one exact pending management grant request.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedGrantResolveInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		proposal, err := id.DecodeKey(id.TypeManagedGrantProposal, input.ProposalID)
		if workspace == 0 || actor.WorkspaceID != workspace || err != nil {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		current, err := h.identity.AuthorizePrincipal(ctx, actor, workspace, identity.WorkspaceUpdate)
		if err != nil || current.Role != identity.Owner {
			run.err = publicError(identity.ErrForbidden)
			return managedGrantMutationOutput{}, run
		}
		view, err := h.identity.ManagedWorkspaceGrants(ctx, actor, workspace)
		if err != nil {
			run.err = managementToolError(err)
			return managedGrantMutationOutput{}, run
		}
		if view.Pending != nil && view.Pending.ID == proposal && view.Pending.Expired {
			run.err = managementToolError(identity.ErrManagedGrantExpired)
			return managedGrantMutationOutput{}, run
		}
		if view.Pending == nil || view.Pending.ID != proposal || view.Pending.Stale {
			run.err = managementToolError(identity.ErrManagedGrantStale)
			return managedGrantMutationOutput{}, run
		}
		before, _ := json.Marshal(view.Direct)
		after, _ := json.Marshal(view.Pending.Grants)
		message := fmt.Sprintf("Manager %s requests these grants. Current: %s. Proposed: %s. Confirm your decision.", view.ManagingWorkspaceName, before, after)
		if view.Pending.Controls != nil {
			controls, _ := json.Marshal(view.Pending.Controls)
			connection, _ := json.Marshal(view.Pending.Connection)
			message = fmt.Sprintf("Manager %s requests an entire preset update. Current grants: %s. Proposed grants: %s. Other proposed controls: %s. Connection: %s. Confirm your decision.", view.ManagingWorkspaceName, before, after, controls, connection)
		}
		pending, err := approvalGate(req, "management_grants_resolve_v1", input, message)
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		err = h.identity.ResolveManagedWorkspaceGrants(ctx, actor, proposal, input.Approve, auditContext(req))
		run.err = managementToolError(err)
		status := "rejected"
		if input.Approve {
			status = "approved"
		}
		return managedGrantMutationOutput{Status: status}, run
	})
}
