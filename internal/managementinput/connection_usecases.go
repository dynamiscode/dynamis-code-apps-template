package managementinput

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type managedConnectionSummaryView struct {
	Configured      bool   `json:"configured"`
	Provider        string `json:"provider"`
	SenderAddress   string `json:"senderAddress"`
	SenderName      string `json:"senderName"`
	ManagerID       string `json:"managerId"`
	ManagerName     string `json:"managerName"`
	Locked          bool   `json:"locked"`
	InstanceDefault bool   `json:"instanceDefault"`
}

type managedConnectionsView struct {
	WorkspaceID     string                        `json:"workspaceId"`
	TargetID        string                        `json:"targetId"`
	TargetName      string                        `json:"targetName"`
	ReviewToken     string                        `json:"reviewToken"`
	Effective       managedConnectionSummaryView  `json:"effective"`
	Source          managedConnectionSummaryView  `json:"source"`
	Local           managedConnectionSummaryView  `json:"local"`
	Applied         *managedConnectionSummaryView `json:"applied"`
	AfterApply      managedConnectionSummaryView  `json:"afterApply"`
	AfterRemoval    managedConnectionSummaryView  `json:"afterRemoval"`
	AppliedOutdated bool                          `json:"appliedOutdated"`
	DeliveryFailed  bool                          `json:"deliveryFailed"`
}

type managedConnectionSummaryUIView struct {
	Configured      bool   `json:"configured"`
	Provider        string `json:"provider"`
	SenderAddress   string `json:"senderAddress"`
	SenderName      string `json:"senderName"`
	ManagerID       int64  `json:"managerId"`
	ManagerName     string `json:"managerName"`
	Locked          bool   `json:"locked"`
	InstanceDefault bool   `json:"instanceDefault"`
}

// managedConnectionsUIView matches the legacy private UI connection review
// contract: integer identifiers, target name, and no local-only snapshot.
type managedConnectionsUIView struct {
	WorkspaceID     int64                           `json:"workspaceId"`
	TargetID        int64                           `json:"targetId"`
	TargetName      string                          `json:"targetName"`
	ReviewToken     string                          `json:"reviewToken"`
	Effective       managedConnectionSummaryUIView  `json:"effective"`
	Source          managedConnectionSummaryUIView  `json:"source"`
	Applied         *managedConnectionSummaryUIView `json:"applied"`
	AfterApply      managedConnectionSummaryUIView  `json:"afterApply"`
	AfterRemoval    managedConnectionSummaryUIView  `json:"afterRemoval"`
	AppliedOutdated bool                            `json:"appliedOutdated"`
	DeliveryFailed  bool                            `json:"deliveryFailed"`
}

type managedConnectionInput struct {
	TargetID string `json:"targetId"`
}

type managedConnectionMutationInput struct {
	TargetID    string `json:"targetId"`
	ReviewToken string `json:"reviewToken"`
}

type managedConnectionMutationView struct {
	Status string `json:"status"`
}

// managedConnectionSummary exposes only the non-secret connection shape.
// Hosts, usernames, passwords, and account tokens never enter a use-case output.
func managedConnectionSummary(summary workspaceemail.ConnectionSummary) managedConnectionSummaryView {
	managerID := ""
	if summary.ManagerID != 0 {
		managerID = summary.ManagerID.String()
	}
	return managedConnectionSummaryView{
		Configured: summary.Configured, Provider: summary.Provider,
		SenderAddress: summary.SenderAddress, SenderName: summary.SenderName,
		ManagerID: managerID, ManagerName: summary.ManagerName,
		Locked: summary.Locked, InstanceDefault: summary.InstanceDefault,
	}
}

func managedConnectionSummaryUI(summary workspaceemail.ConnectionSummary) managedConnectionSummaryUIView {
	return managedConnectionSummaryUIView{
		Configured: summary.Configured, Provider: summary.Provider,
		SenderAddress: summary.SenderAddress, SenderName: summary.SenderName,
		ManagerID: int64(summary.ManagerID), ManagerName: summary.ManagerName,
		Locked: summary.Locked, InstanceDefault: summary.InstanceDefault,
	}
}

func managedConnectionsUIViewOf(workspaceID identity.WorkspaceID, view workspaceemail.ManagedView) managedConnectionsUIView {
	out := managedConnectionsUIView{
		WorkspaceID: int64(workspaceID), TargetID: int64(view.Target),
		TargetName: view.TargetName, ReviewToken: view.ReviewToken,
		Effective:       managedConnectionSummaryUI(view.Effective),
		Source:          managedConnectionSummaryUI(view.Source),
		AfterApply:      managedConnectionSummaryUI(view.AfterApply),
		AfterRemoval:    managedConnectionSummaryUI(view.AfterRemoval),
		AppliedOutdated: view.AppliedOutdated, DeliveryFailed: view.DeliveryFailed,
	}
	if view.Applied != nil {
		applied := managedConnectionSummaryUI(*view.Applied)
		out.Applied = &applied
	}
	return out
}

func managedConnectionsViewOf(workspaceID identity.WorkspaceID, view workspaceemail.ManagedView) managedConnectionsView {
	out := managedConnectionsView{
		WorkspaceID: workspaceID.String(), TargetID: view.Target.String(),
		TargetName: view.TargetName, ReviewToken: view.ReviewToken,
		Effective:       managedConnectionSummary(view.Effective),
		Source:          managedConnectionSummary(view.Source),
		Local:           managedConnectionSummary(view.Local),
		AfterApply:      managedConnectionSummary(view.AfterApply),
		AfterRemoval:    managedConnectionSummary(view.AfterRemoval),
		AppliedOutdated: view.AppliedOutdated, DeliveryFailed: view.DeliveryFailed,
	}
	if view.Applied != nil {
		applied := managedConnectionSummary(*view.Applied)
		out.Applied = &applied
	}
	return out
}

// ManagedConnectionUseCases registers managed email connection review and
// apply/remove actions. Every call rechecks the connections management grant
// through the workspace email service.
func ManagedConnectionUseCases(connections *workspaceemail.Service) ([]*usecases.Descriptor, error) {
	if connections == nil {
		return nil, errors.New("managed connection use cases require the workspace email service")
	}
	get, err := usecases.Define(
		readMeta("managed_connections_get_v1", "Review managed email connection",
			"Review managed email connection sources, effective fallback, and reviewed changes without revealing credentials.",
			identity.WorkspaceRead, usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedConnectionInput) (usecases.Reply[any], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			view, err := connections.Managed(ctx, ex.Actor, targetID)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      managedConnectionsUIViewOf(ex.WorkspaceID, view),
					Summary:   "Reviewed managed email connections for " + view.TargetName + ".",
					Reference: workspaceReference(targetID, view.TargetName),
				}, nil
			}
			out := managedConnectionsViewOf(ex.WorkspaceID, view)
			return usecases.Reply[any]{
				Data: out, Summary: "Reviewed managed email connections for " + view.TargetName + ".",
				Reference: workspaceReference(targetID, view.TargetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/connection",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	apply, err := usecases.Define(
		writeMeta("managed_connection_apply_v1", "Apply managed email connection",
			"Apply the reviewed managed email connection snapshot using its review token.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery),
			"managed_email.applied", "Remove the applied managed connection from the manager workspace.",
			usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedConnectionMutationInput) (usecases.Reply[managedConnectionMutationView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedConnectionMutationView]{}, err
			}
			token := strings.TrimSpace(input.ReviewToken)
			if token == "" || len(token) > 4096 {
				return usecases.Reply[managedConnectionMutationView]{}, invalidInput("reviewToken is required")
			}
			if err := connections.ApplyManaged(ctx, ex.Actor, targetID, token, auditOf(ex)); err != nil {
				return usecases.Reply[managedConnectionMutationView]{}, err
			}
			return usecases.Reply[managedConnectionMutationView]{
				Data:      managedConnectionMutationView{Status: "applied"},
				Summary:   "Applied managed email connection.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections/apply",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/connection",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	remove, err := usecases.Define(
		writeMeta("managed_connection_remove_v1", "Remove managed email connection",
			"Remove the reviewed managed email connection snapshot using its review token.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery),
			"managed_email.removed", "Apply the reviewed managed connection again from the manager workspace.",
			usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedConnectionMutationInput) (usecases.Reply[managedConnectionMutationView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedConnectionMutationView]{}, err
			}
			token := strings.TrimSpace(input.ReviewToken)
			if token == "" || len(token) > 4096 {
				return usecases.Reply[managedConnectionMutationView]{}, invalidInput("reviewToken is required")
			}
			if err := connections.RemoveManaged(ctx, ex.Actor, targetID, token, auditOf(ex)); err != nil {
				return usecases.Reply[managedConnectionMutationView]{}, err
			}
			return usecases.Reply[managedConnectionMutationView]{
				Data:      managedConnectionMutationView{Status: "removed"},
				Summary:   "Removed managed email connection.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections/remove",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path:          apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/connection",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	review, err := managedConnectionReviewLegacyUseCase(connections)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{get, apply, remove, review}, nil
}
