package mcpserver

import (
	"context"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
