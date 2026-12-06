package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type managedConnectionInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	TargetID    workspaceShortID `json:"targetId"`
}
type managedConnectionChange struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	TargetID    workspaceShortID `json:"targetId"`
	ReviewToken string           `json:"reviewToken"`
}
type connectionOutput struct {
	Configured      bool   `json:"configured"`
	Provider        string `json:"provider"`
	SenderAddress   string `json:"senderAddress"`
	SenderName      string `json:"senderName"`
	ManagerID       string `json:"managerId"`
	ManagerName     string `json:"managerName"`
	Locked          bool   `json:"locked"`
	InstanceDefault bool   `json:"instanceDefault"`
}
type managedConnectionOutput struct {
	TargetID        string            `json:"targetId"`
	TargetName      string            `json:"targetName"`
	ReviewToken     string            `json:"reviewToken"`
	Source          connectionOutput  `json:"source"`
	Effective       connectionOutput  `json:"effective"`
	Local           connectionOutput  `json:"local"`
	Applied         *connectionOutput `json:"applied"`
	AfterApply      connectionOutput  `json:"afterApply"`
	AfterRemoval    connectionOutput  `json:"afterRemoval"`
	AppliedOutdated bool              `json:"appliedOutdated"`
	DeliveryFailed  bool              `json:"deliveryFailed"`
}

func connectionOutputFor(s workspaceemail.ConnectionSummary) connectionOutput {
	manager := ""
	if s.ManagerID != 0 {
		manager = s.ManagerID.String()
	}
	return connectionOutput{s.Configured, s.Provider, s.SenderAddress, s.SenderName, manager, s.ManagerName, s.Locked, s.InstanceDefault}
}
func managedConnectionOutputFor(v workspaceemail.ManagedView) managedConnectionOutput {
	var applied *connectionOutput
	if v.Applied != nil {
		value := connectionOutputFor(*v.Applied)
		applied = &value
	}
	return managedConnectionOutput{v.Target.String(), v.TargetName, v.ReviewToken, connectionOutputFor(v.Source), connectionOutputFor(v.Effective), connectionOutputFor(v.Local), applied, connectionOutputFor(v.AfterApply), connectionOutputFor(v.AfterRemoval), v.AppliedOutdated, v.DeliveryFailed}
}
func managedConnectionError(err error) error {
	var login *workspaceemail.LoginError
	switch {
	case errors.Is(err, workspaceemail.ErrManagedReviewStale):
		return &toolError{category: "conflict", message: "the connection or authority changed; review again"}
	case errors.Is(err, workspaceemail.ErrInvalidInput), errors.Is(err, appmail.ErrNotConfigured), errors.As(err, &login):
		return &toolError{category: "invalid_parameters", message: "the connection could not be validated or is not configured"}
	default:
		return publicError(err)
	}
}

// WithManagedConnections exposes reviewed connection management.
func WithManagedConnections(service *workspaceemail.Service) Option {
	return func(h *handler, server *mcp.Server) {
		read := &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &falseValue, IdempotentHint: true, OpenWorldHint: &falseValue}
		write := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &trueValue, IdempotentHint: false, OpenWorldHint: &falseValue}
		addTool(server, h, &mcp.Tool{Name: "managed_connection_review_v1", Description: "Review managed email connection changes without revealing credentials.", Annotations: read}, nil, func(ctx context.Context, req *mcp.CallToolRequest, in managedConnectionInput) (managedConnectionOutput, toolRun) {
			actor := principal(req)
			workspace := identity.ParseWorkspaceIDOrZero(string(in.WorkspaceID))
			target := identity.ParseWorkspaceIDOrZero(string(in.TargetID))
			run := toolRun{workspaceID: workspace}
			if workspace == 0 || target == 0 || actor.WorkspaceID != workspace {
				run.err = publicError(identity.ErrForbidden)
				return managedConnectionOutput{}, run
			}
			view, err := service.Managed(ctx, actor, target)
			run.err = managedConnectionError(err)
			return managedConnectionOutputFor(view), run
		})
		for _, operation := range []string{"apply", "remove"} {
			name := "managed_connection_" + operation + "_v1"
			addTool(server, h, &mcp.Tool{Name: name, Description: "Confirm and " + operation + " the reviewed managed email connection.", Annotations: write}, nil, func(ctx context.Context, req *mcp.CallToolRequest, in managedConnectionChange) (managedGrantMutationOutput, toolRun) {
				actor := principal(req)
				workspace := identity.ParseWorkspaceIDOrZero(string(in.WorkspaceID))
				target := identity.ParseWorkspaceIDOrZero(string(in.TargetID))
				run := toolRun{workspaceID: workspace}
				if workspace == 0 || target == 0 || actor.WorkspaceID != workspace || len(in.ReviewToken) == 0 || len(in.ReviewToken) > 4096 {
					run.err = invalidParameters()
					return managedGrantMutationOutput{}, run
				}
				view, err := service.Managed(ctx, actor, target)
				if err != nil {
					run.err = managedConnectionError(err)
					return managedGrantMutationOutput{}, run
				}
				if view.ReviewToken != in.ReviewToken {
					run.err = managedConnectionError(workspaceemail.ErrManagedReviewStale)
					return managedGrantMutationOutput{}, run
				}
				after := view.AfterApply
				if operation == "remove" {
					after = view.AfterRemoval
				}
				beforeJSON, _ := json.Marshal(connectionOutputFor(view.Effective))
				afterJSON, _ := json.Marshal(connectionOutputFor(after))
				pending, err := approvalGate(req, name, in, fmt.Sprintf("%s connection for %s. Current: %s. After: %s. Confirm this change.", operation, view.TargetName, beforeJSON, afterJSON))
				if err != nil {
					run.err = err
					return managedGrantMutationOutput{}, run
				}
				if pending != nil {
					run.pending = pending
					return managedGrantMutationOutput{}, run
				}
				if operation == "apply" {
					err = service.ApplyManaged(ctx, actor, target, in.ReviewToken, auditContext(req))
				} else {
					err = service.RemoveManaged(ctx, actor, target, in.ReviewToken, auditContext(req))
				}
				run.err = managedConnectionError(err)
				return managedGrantMutationOutput{Status: "updated"}, run
			})
		}
	}
}
