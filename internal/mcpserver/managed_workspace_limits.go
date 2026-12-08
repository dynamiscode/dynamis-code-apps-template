package mcpserver

import (
	"context"
	"encoding/json"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type managedLimitsInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	TargetID    workspaceShortID `json:"targetId"`
}
type managedLimitsUpdateInput struct {
	WorkspaceID      workspaceShortID `json:"workspaceId"`
	TargetID         workspaceShortID `json:"targetId"`
	ExpectedRevision *int64           `json:"expectedRevision"`
	Descendants      *int64           `json:"descendants"`
	Memberships      *int64           `json:"memberships"`
	Clients          *int64           `json:"clients,omitempty"`
	RetainedBytes    *int64           `json:"retainedBytes,omitempty"`
}
type managedLimitsValues struct {
	Descendants   *int64 `json:"descendants"`
	Memberships   *int64 `json:"memberships"`
	Clients       *int64 `json:"clients"`
	RetainedBytes *int64 `json:"retainedBytes"`
}
type managedLimitsSource struct {
	WorkspaceName string              `json:"workspaceName"`
	Limits        managedLimitsValues `json:"limits"`
}
type managedLimitsOutput struct {
	Direct    managedLimitsValues   `json:"direct"`
	Inherited []managedLimitsSource `json:"inherited"`
	Editable  bool                  `json:"editable"`
	Revision  int64                 `json:"revision"`
}
type managedLimitsRevisionOutput struct {
	Revision int64 `json:"revision"`
}

func limitsToolOutput(view identity.ManagedLimitView) managedLimitsOutput {
	out := managedLimitsOutput{Direct: managedLimitsValues{view.Direct.Descendants, view.Direct.Memberships, view.Direct.Clients, view.Direct.RetainedBytes}, Inherited: make([]managedLimitsSource, 0, len(view.Inherited)), Editable: view.Editable, Revision: view.Revision}
	for _, source := range view.Inherited {
		out.Inherited = append(out.Inherited, managedLimitsSource{source.WorkspaceName, managedLimitsValues{source.Limits.Descendants, source.Limits.Memberships, source.Limits.Clients, source.Limits.RetainedBytes}})
	}
	return out
}
func registerManagedLimitTools(h *handler, server *mcp.Server) {
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue}
	write := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue}
	addTool(server, h, &mcp.Tool{Name: "managed_limits_get_v1", Description: "Read direct and inherited limits for an authorized managed workspace.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedLimitsInput) (managedLimitsOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		target := identity.ParseWorkspaceIDOrZero(string(input.TargetID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || target == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managedLimitsOutput{}, run
		}
		view, err := h.identity.ManagedLimits(ctx, actor, target)
		run.err = managementToolError(err)
		return limitsToolOutput(view), run
	})
	addTool(server, h, &mcp.Tool{Name: "managed_limits_revision_v1", Description: "Read the revision needed to update an authorized managed workspace's limits.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedLimitsInput) (managedLimitsRevisionOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		target := identity.ParseWorkspaceIDOrZero(string(input.TargetID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || target == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managedLimitsRevisionOutput{}, run
		}
		revision, err := h.identity.ManagedLimitsRevisionForWrite(ctx, actor, target)
		run.err = managementToolError(err)
		return managedLimitsRevisionOutput{Revision: revision}, run
	})
	addTool(server, h, &mcp.Tool{Name: "management_limits_get_v1", Description: "Read the current workspace's direct and inherited limits.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedGrantOwnerInput) (managedLimitsOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || actor.WorkspaceID != workspace {
			run.err = publicError(identity.ErrForbidden)
			return managedLimitsOutput{}, run
		}
		view, err := h.identity.ManagedLimits(ctx, actor, workspace)
		run.err = managementToolError(err)
		return limitsToolOutput(view), run
	})
	addTool(server, h, &mcp.Tool{Name: "managed_limits_update_v1", Description: "Replace direct workspace and membership ceilings. Omit clients or retainedBytes to preserve their ceilings; null means unlimited. Existing resources remain if a ceiling is below usage, but further growth is blocked.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, input managedLimitsUpdateInput) (managedGrantMutationOutput, toolRun) {
		actor := principal(req)
		workspace := identity.ParseWorkspaceIDOrZero(string(input.WorkspaceID))
		target := identity.ParseWorkspaceIDOrZero(string(input.TargetID))
		run := toolRun{workspaceID: workspace}
		if workspace == 0 || target == 0 || actor.WorkspaceID != workspace || input.ExpectedRevision == nil || *input.ExpectedRevision < 0 || input.Descendants != nil && *input.Descendants < 0 || input.Memberships != nil && *input.Memberships < 0 || input.Clients != nil && *input.Clients < 0 || input.RetainedBytes != nil && *input.RetainedBytes < 0 {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		var raw struct {
			Clients       json.RawMessage `json:"clients"`
			RetainedBytes json.RawMessage `json:"retainedBytes"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &raw); err != nil {
			run.err = invalidParameters()
			return managedGrantMutationOutput{}, run
		}
		clientsSpecified := len(raw.Clients) != 0
		retainedSpecified := len(raw.RetainedBytes) != 0
		view, err := h.identity.ManagedLimits(ctx, actor, target)
		if err != nil {
			run.err = managementToolError(err)
			return managedGrantMutationOutput{}, run
		}
		if !view.Editable {
			run.err = publicError(identity.ErrForbidden)
			return managedGrantMutationOutput{}, run
		}
		approval := struct {
			Input             managedLimitsUpdateInput
			ClientsSpecified  bool
			RetainedSpecified bool
		}{input, clientsSpecified, retainedSpecified}
		pending, err := approvalGate(req, "managed_limits_update_v1", approval, "Save limits? Existing resources remain if a limit is below current usage, but further growth is blocked.")
		if err != nil {
			run.err = err
			return managedGrantMutationOutput{}, run
		}
		if pending != nil {
			run.pending = pending
			return managedGrantMutationOutput{}, run
		}
		limits := identity.ManagedWorkspaceLimits{Descendants: input.Descendants, Memberships: input.Memberships, Clients: input.Clients, RetainedBytes: input.RetainedBytes}
		err = h.identity.SetManagedLimitsIfUnchanged(ctx, actor, target, limits, *input.ExpectedRevision, auditContext(req), !clientsSpecified, !retainedSpecified)
		if errors.Is(err, identity.ErrManagedLimitsStale) {
			run.err = &toolError{category: "conflict", message: "the limits changed; review current limits"}
		} else {
			run.err = managementToolError(err)
		}
		return managedGrantMutationOutput{Status: "updated"}, run
	})
}
