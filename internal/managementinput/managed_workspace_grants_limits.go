package managementinput

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type managedGrantProposalView struct {
	ID         string                             `json:"id"`
	Grants     identity.ManagementGrants          `json:"grants"`
	Controls   *identity.ManagementPresetControls `json:"controls,omitempty"`
	Connection *identity.PresetConnectionSummary  `json:"connection,omitempty"`
	CreatedAt  time.Time                          `json:"createdAt"`
	ExpiresAt  *time.Time                         `json:"expiresAt,omitempty"`
	Expired    bool                               `json:"expired,omitempty"`
	Stale      bool                               `json:"stale"`
}

type managedGrantSourceView struct {
	WorkspaceID   string                    `json:"workspaceId"`
	WorkspaceName string                    `json:"workspaceName"`
	Grants        identity.ManagementGrants `json:"grants"`
}

type managedGrantChangeView struct {
	Action            string    `json:"action"`
	ActorID           string    `json:"actorId"`
	ManagingWorkspace string    `json:"managingWorkspace"`
	CreatedAt         time.Time `json:"createdAt"`
}

type managedGrantsView struct {
	WorkspaceID           string                    `json:"workspaceId"`
	ManagingWorkspaceID   string                    `json:"managingWorkspaceId"`
	ManagingWorkspaceName string                    `json:"managingWorkspaceName"`
	TargetName            string                    `json:"targetName,omitempty"`
	Manager               bool                      `json:"manager"`
	Revision              int64                     `json:"revision"`
	Direct                identity.ManagementGrants `json:"direct"`
	Effective             identity.ManagementGrants `json:"effective"`
	Pending               *managedGrantProposalView `json:"pending,omitempty"`
	Sources               []managedGrantSourceView  `json:"sources"`
	Changes               []managedGrantChangeView  `json:"changes"`
}

type managedGrantInput struct {
	TargetID string `json:"targetId"`
}

type managedGrantRevisionInput struct {
	TargetID string                    `json:"targetId"`
	Revision int64                     `json:"revision"`
	Grants   identity.ManagementGrants `json:"grants"`
}

type managedGrantApplyInput struct {
	TargetID    string                    `json:"targetId"`
	Revision    int64                     `json:"revision"`
	Grants      identity.ManagementGrants `json:"grants"`
	ReviewToken string                    `json:"reviewToken"`
}

type managedGrantPreviewView struct {
	ReviewToken string                    `json:"reviewToken"`
	Impact      identity.ManagementGrants `json:"impact"`
}

type managedGrantMutationView struct {
	Status    string `json:"status"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

type managementGrantResolveInput struct {
	ProposalID string `json:"proposalId"`
	Approve    bool   `json:"approve"`
}

type managedLimitsValuesView struct {
	Descendants   *int64 `json:"descendants"`
	Memberships   *int64 `json:"memberships"`
	Clients       *int64 `json:"clients"`
	RetainedBytes *int64 `json:"retainedBytes"`
}

type managedLimitSourceView struct {
	WorkspaceName string                  `json:"workspaceName"`
	Limits        managedLimitsValuesView `json:"limits"`
}

type managedLimitsView struct {
	WorkspaceID    string                   `json:"workspaceId"`
	TargetID       string                   `json:"targetId"`
	TargetName     string                   `json:"targetName"`
	Direct         managedLimitsValuesView  `json:"direct"`
	Inherited      []managedLimitSourceView `json:"inherited"`
	Editable       bool                     `json:"editable"`
	Revision       int64                    `json:"revision"`
	ClientsEnabled bool                     `json:"clientsEnabled"`
	FilesEnabled   bool                     `json:"filesEnabled"`
}

type managedLimitsRevisionView struct {
	Revision int64 `json:"revision"`
}

type managedLimitsPreviewView struct {
	ReviewToken string                  `json:"reviewToken"`
	Limits      managedLimitsValuesView `json:"limits"`
	Revision    int64                   `json:"revision"`
	ExpiresAt   string                  `json:"expiresAt"`
}

// managedLimitsSourceUIView flattens inherited ceilings like the legacy
// private UI contract instead of nesting them under a "limits" key.
type managedLimitsSourceUIView struct {
	WorkspaceName string `json:"workspaceName"`
	Descendants   *int64 `json:"descendants"`
	Memberships   *int64 `json:"memberships"`
	Clients       *int64 `json:"clients"`
	RetainedBytes *int64 `json:"retainedBytes"`
}

type managedLimitsUIView struct {
	WorkspaceID    int64                       `json:"workspaceId"`
	TargetID       int64                       `json:"targetId"`
	TargetName     string                      `json:"targetName"`
	Direct         managedLimitsValuesView     `json:"direct"`
	Inherited      []managedLimitsSourceUIView `json:"inherited"`
	Editable       bool                        `json:"editable"`
	Revision       int64                       `json:"revision"`
	ClientsEnabled bool                        `json:"clientsEnabled"`
	FilesEnabled   bool                        `json:"filesEnabled"`
}

type managedGrantUISourceView struct {
	WorkspaceID   int64                     `json:"workspaceId"`
	WorkspaceName string                    `json:"workspaceName"`
	Grants        identity.ManagementGrants `json:"grants"`
}

type managedGrantUIPendingView struct {
	Grants     identity.ManagementGrants          `json:"grants"`
	ExpiresAt  string                             `json:"expiresAt,omitempty"`
	Expired    bool                               `json:"expired"`
	Stale      bool                               `json:"stale"`
	Controls   *identity.ManagementPresetControls `json:"controls"`
	Connection *identity.PresetConnectionSummary  `json:"connection"`
}

type managedGrantUIChangeView struct {
	Action            string `json:"action"`
	ManagingWorkspace string `json:"managingWorkspace"`
	CreatedAt         string `json:"createdAt"`
}

type managedGrantsUIView struct {
	WorkspaceID           int64                      `json:"workspaceId"`
	TargetID              int64                      `json:"targetId"`
	TargetName            string                     `json:"targetName"`
	ManagingWorkspaceID   int64                      `json:"managingWorkspaceId"`
	ManagingWorkspaceName string                     `json:"managingWorkspaceName"`
	Manager               bool                       `json:"manager"`
	Revision              int64                      `json:"revision"`
	Direct                identity.ManagementGrants  `json:"direct"`
	Effective             identity.ManagementGrants  `json:"effective"`
	Sources               []managedGrantUISourceView `json:"sources"`
	Pending               *managedGrantUIPendingView `json:"pending"`
	Changes               []managedGrantUIChangeView `json:"changes"`
}

const grantsTimeLayout = "2006-01-02T15:04:05.000000000Z"

func limitsValuesView(limits identity.ManagedWorkspaceLimits) managedLimitsValuesView {
	return managedLimitsValuesView{
		Descendants: limits.Descendants, Memberships: limits.Memberships,
		Clients: limits.Clients, RetainedBytes: limits.RetainedBytes,
	}
}

func managedGrantsViewOf(view identity.ManagedGrantView) managedGrantsView {
	out := managedGrantsView{
		WorkspaceID:           view.WorkspaceID.String(),
		ManagingWorkspaceID:   view.ManagingWorkspaceID.String(),
		ManagingWorkspaceName: view.ManagingWorkspaceName,
		Revision:              view.Revision,
		Direct:                view.Direct,
		Effective:             view.Effective,
		Sources:               make([]managedGrantSourceView, 0, len(view.Sources)),
		Changes:               make([]managedGrantChangeView, 0, len(view.Changes)),
	}
	for _, source := range view.Sources {
		out.Sources = append(out.Sources, managedGrantSourceView{
			WorkspaceID: source.WorkspaceID.String(), WorkspaceName: source.WorkspaceName, Grants: source.Grants,
		})
	}
	for _, change := range view.Changes {
		out.Changes = append(out.Changes, managedGrantChangeView{
			Action: change.Action, ActorID: change.Actor.String(), ManagingWorkspace: change.ManagingWorkspace, CreatedAt: change.CreatedAt,
		})
	}
	if view.Pending != nil {
		pending := &managedGrantProposalView{
			ID:     id.EncodeKey(id.TypeManagedGrantProposal, view.Pending.ID),
			Grants: view.Pending.Grants, Controls: view.Pending.Controls, Connection: view.Pending.Connection,
			CreatedAt: view.Pending.CreatedAt, Stale: view.Pending.Stale, Expired: view.Pending.Expired,
		}
		if !view.Pending.ExpiresAt.IsZero() {
			at := view.Pending.ExpiresAt
			pending.ExpiresAt = &at
		}
		out.Pending = pending
	}
	return out
}

// managedGrantsUIViewOf renders the legacy private UI grants shape: integer
// identifiers, formatted timestamps, and no proposal ID or actor column.
func managedGrantsUIViewOf(workspaceID, targetID identity.WorkspaceID, targetName string, view identity.ManagedGrantView) managedGrantsUIView {
	out := managedGrantsUIView{
		WorkspaceID: int64(workspaceID), TargetID: int64(targetID), TargetName: targetName,
		ManagingWorkspaceID: int64(view.ManagingWorkspaceID), ManagingWorkspaceName: view.ManagingWorkspaceName,
		Manager: view.ManagingWorkspaceID == workspaceID, Revision: view.Revision,
		Direct: view.Direct, Effective: view.Effective,
		Sources: make([]managedGrantUISourceView, 0, len(view.Sources)),
		Changes: make([]managedGrantUIChangeView, 0, len(view.Changes)),
	}
	for _, source := range view.Sources {
		out.Sources = append(out.Sources, managedGrantUISourceView{
			WorkspaceID: int64(source.WorkspaceID), WorkspaceName: source.WorkspaceName, Grants: source.Grants,
		})
	}
	for _, change := range view.Changes {
		out.Changes = append(out.Changes, managedGrantUIChangeView{
			Action: change.Action, ManagingWorkspace: change.ManagingWorkspace,
			CreatedAt: change.CreatedAt.UTC().Format(grantsTimeLayout),
		})
	}
	if view.Pending != nil {
		pending := &managedGrantUIPendingView{
			Grants: view.Pending.Grants, Expired: view.Pending.Expired, Stale: view.Pending.Stale,
			Controls: view.Pending.Controls, Connection: view.Pending.Connection,
		}
		if !view.Pending.ExpiresAt.IsZero() {
			pending.ExpiresAt = view.Pending.ExpiresAt.UTC().Format(grantsTimeLayout)
		}
		out.Pending = pending
	}
	return out
}

func managedGrantTargetName(ctx context.Context, identityService *identity.Service, actor identity.Principal, view identity.ManagedGrantView, target identity.WorkspaceID) string {
	workspaces, err := identityService.ListWorkspaces(ctx, actor.UserID)
	if err == nil {
		for _, workspace := range workspaces {
			if workspace.ID == target {
				return workspace.Name
			}
		}
	}
	var managed []identity.WorkspaceSummary
	if view.ManagingWorkspaceID == actor.WorkspaceID {
		managed, err = identityService.ListManagedWorkspaces(ctx, actor)
	} else {
		managed, err = identityService.ListManagedWorkspaceDescendants(ctx, actor)
	}
	if err == nil {
		for _, workspace := range managed {
			if workspace.ID == target {
				return workspace.Name
			}
		}
	}
	return ""
}

func managedGrantsGetUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_grants_get_v1", "Read managed workspace grants",
			"Read direct, effective, inherited, and pending management grants for an authorized workspace.",
			identity.Permission("invitations:read"), usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedGrantInput) (usecases.Reply[any], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			view, err := identityService.ManagedWorkspaceGrants(ctx, ex.Actor, targetID)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			targetName := managedGrantTargetName(ctx, identityService, ex.Actor, view, targetID)
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      managedGrantsUIViewOf(ex.WorkspaceID, targetID, targetName, view),
					Summary:   "Read management grants for " + targetID.String() + ".",
					Reference: workspaceReference(targetID, targetName),
				}, nil
			}
			out := managedGrantsViewOf(view)
			out.Manager = view.ManagingWorkspaceID == ex.WorkspaceID
			out.TargetName = targetName
			return usecases.Reply[any]{
				Data: out, Summary: "Read management grants for " + targetID.String() + ".",
				Reference: workspaceReference(targetID, targetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/grants",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managedGrantsUpdateUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("managed_grants_update_v1", "Update managed workspace grants",
			"Narrow direct grants immediately, or request owner approval of an expansion using the current revision.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
			"managed_workspace.grants_update", "Update the grants again to the prior values using the latest revision.",
			usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedGrantRevisionInput) (usecases.Reply[managedGrantMutationView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedGrantMutationView]{}, err
			}
			if input.Revision < 0 {
				return usecases.Reply[managedGrantMutationView]{}, invalidInput("revision must be zero or greater")
			}
			proposal, err := identityService.UpdateManagedWorkspaceGrants(ctx, ex.Actor, targetID, input.Revision, input.Grants, auditOf(ex))
			if err != nil {
				return usecases.Reply[managedGrantMutationView]{}, err
			}
			result := managedGrantMutationView{Status: "updated"}
			if proposal != nil {
				result.Status = "approval_requested"
				if !proposal.ExpiresAt.IsZero() {
					result.ExpiresAt = proposal.ExpiresAt.Format(time.RFC3339Nano)
				}
			}
			return usecases.Reply[managedGrantMutationView]{
				Data: result, Summary: "Management grants " + strings.ReplaceAll(result.Status, "_", " ") + ".",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path: apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/grants",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managedGrantsPreviewUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_grants_preview_v1", "Preview managed workspace grants",
			"Preview downstream delegated authority affected by a proposed grant change without exposing descendant identities or data.",
			identity.WorkspaceRead, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input managedGrantRevisionInput) (usecases.Reply[managedGrantPreviewView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedGrantPreviewView]{}, err
			}
			if input.Revision < 0 {
				return usecases.Reply[managedGrantPreviewView]{}, invalidInput("revision must be zero or greater")
			}
			preview, err := identityService.PreviewManagedWorkspaceGrants(ctx, ex.Actor, targetID, input.Revision, input.Grants)
			if err != nil {
				return usecases.Reply[managedGrantPreviewView]{}, err
			}
			return usecases.Reply[managedGrantPreviewView]{
				Data:      managedGrantPreviewView{ReviewToken: preview.Token, Impact: preview.Impact},
				Summary:   "Previewed management grant impact.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants/preview",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managedGrantsApplyUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("managed_grants_apply_v1", "Apply reviewed managed workspace grants",
			"Apply the exact reviewed grant change using the preview token; expansions wait for owner approval.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
			"managed_workspace.grants_update", "Update the grants again to the prior values using the latest revision.",
			usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input managedGrantApplyInput) (usecases.Reply[managedGrantMutationView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedGrantMutationView]{}, err
			}
			if input.Revision < 0 || strings.TrimSpace(input.ReviewToken) == "" {
				return usecases.Reply[managedGrantMutationView]{}, invalidInput("revision and reviewToken are required")
			}
			proposal, err := identityService.UpdateReviewedManagedWorkspaceGrants(ctx, ex.Actor, targetID, input.Revision, input.Grants, identity.ManagedGrantPreview{Token: input.ReviewToken}, auditOf(ex))
			if err != nil {
				return usecases.Reply[managedGrantMutationView]{}, err
			}
			result := managedGrantMutationView{Status: "updated"}
			if proposal != nil {
				result.Status = "pending-approval"
				if !proposal.ExpiresAt.IsZero() {
					result.ExpiresAt = proposal.ExpiresAt.Format(time.RFC3339Nano)
				}
			}
			return usecases.Reply[managedGrantMutationView]{
				Data: result, Summary: "Applied reviewed management grants.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants/apply",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managementGrantsGetUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("management_grants_get_v1", "Read own management grants",
			"Read the current workspace's management relationship, effective grants, and pending request.",
			identity.WorkspaceRead, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[managedGrantsView], error) {
			view, err := identityService.ManagedWorkspaceGrants(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[managedGrantsView]{}, err
			}
			out := managedGrantsViewOf(view)
			out.TargetName = managedGrantTargetName(ctx, identityService, ex.Actor, view, ex.WorkspaceID)
			return usecases.Reply[managedGrantsView]{
				Data: out, Summary: "Read the current workspace management grants.",
				Reference: workspaceReference(ex.WorkspaceID, out.TargetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          apiPrefix + "/workspaces/{workspaceId}/management/grants",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func managementGrantsResolveUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("management_grants_resolve_v1", "Resolve management grant request",
			"Approve or reject one exact pending management grant request as the current workspace owner.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
			"management_grants_resolve", "Submit a new management grant request from the manager workspace.",
			usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementGrantResolveInput) (usecases.Reply[managedGrantMutationView], error) {
			proposal, err := id.DecodeKey(id.TypeManagedGrantProposal, input.ProposalID)
			if err != nil {
				return usecases.Reply[managedGrantMutationView]{}, invalidInput("proposalId is invalid")
			}
			if err := identityService.ResolveManagedWorkspaceGrants(ctx, ex.Actor, proposal, input.Approve, auditOf(ex)); err != nil {
				return usecases.Reply[managedGrantMutationView]{}, err
			}
			status := "rejected"
			if input.Approve {
				status = "approved"
			}
			return usecases.Reply[managedGrantMutationView]{
				Data:      managedGrantMutationView{Status: status},
				Summary:   "Management grant request " + status + ".",
				Reference: workspaceReference(ex.WorkspaceID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          apiPrefix + "/workspaces/{workspaceId}/management/grants/{proposalId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "proposalId")
			},
		}),
	)
}

func installedManagedFeatureSet(ctx context.Context, identityService *identity.Service) (map[string]bool, error) {
	features, err := identityService.InstalledManagedFeatures(ctx)
	if err != nil {
		return nil, err
	}
	enabled := make(map[string]bool, len(features))
	for _, feature := range features {
		enabled[feature] = true
	}
	return enabled, nil
}

func managedLimitsViews(ctx context.Context, identityService *identity.Service, actor identity.Principal, workspaceID, targetID identity.WorkspaceID) (managedLimitsView, managedLimitsUIView, identity.ManagedLimitView, error) {
	view, err := identityService.ManagedLimits(ctx, actor, targetID)
	if err != nil {
		return managedLimitsView{}, managedLimitsUIView{}, identity.ManagedLimitView{}, err
	}
	enabled, err := installedManagedFeatureSet(ctx, identityService)
	if err != nil {
		return managedLimitsView{}, managedLimitsUIView{}, identity.ManagedLimitView{}, err
	}
	out := managedLimitsView{
		WorkspaceID: workspaceID.String(), TargetID: targetID.String(), TargetName: view.WorkspaceName,
		Direct: limitsValuesView(view.Direct), Inherited: make([]managedLimitSourceView, 0, len(view.Inherited)),
		Editable: view.Editable, Revision: view.Revision,
		ClientsEnabled: enabled["clients"], FilesEnabled: enabled["files"],
	}
	uiOut := managedLimitsUIView{
		WorkspaceID: int64(workspaceID), TargetID: int64(targetID), TargetName: view.WorkspaceName,
		Direct: limitsValuesView(view.Direct), Inherited: make([]managedLimitsSourceUIView, 0, len(view.Inherited)),
		Editable: view.Editable, Revision: view.Revision,
		ClientsEnabled: enabled["clients"], FilesEnabled: enabled["files"],
	}
	for _, source := range view.Inherited {
		out.Inherited = append(out.Inherited, managedLimitSourceView{
			WorkspaceName: source.WorkspaceName, Limits: limitsValuesView(source.Limits),
		})
		uiOut.Inherited = append(uiOut.Inherited, managedLimitsSourceUIView{
			WorkspaceName: source.WorkspaceName,
			Descendants:   source.Limits.Descendants, Memberships: source.Limits.Memberships,
			Clients: source.Limits.Clients, RetainedBytes: source.Limits.RetainedBytes,
		})
	}
	return out, uiOut, view, nil
}

func managedLimitsContext(ctx context.Context, identityService *identity.Service, actor identity.Principal, workspaceID, targetID identity.WorkspaceID) (managedLimitsView, identity.ManagedLimitView, error) {
	out, _, view, err := managedLimitsViews(ctx, identityService, actor, workspaceID, targetID)
	return out, view, err
}

func managedLimitsGetUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_limits_get_v1", "Read managed workspace limits",
			"Read direct and inherited workspace and membership ceilings for an authorized target workspace.",
			identity.Permission("invitations:read"), usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managedGrantInput) (usecases.Reply[any], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			view, uiView, _, err := managedLimitsViews(ctx, identityService, ex.Actor, ex.WorkspaceID, targetID)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data: uiView, Summary: "Read managed workspace limits.",
					Reference: workspaceReference(targetID, uiView.TargetName),
				}, nil
			}
			return usecases.Reply[any]{
				Data: view, Summary: "Read managed workspace limits.",
				Reference: workspaceReference(targetID, view.TargetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/limits",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managedLimitsRevisionUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_limits_revision_get_v1", "Read managed limits revision",
			"Read the revision needed to update an authorized managed workspace's limits.",
			identity.Permission("invitations:create"), usecases.SurfaceAPI, usecases.SurfaceMCP),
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
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/limits/revision",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managementLimitsGetUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("management_limits_get_v1", "Read own managed limits",
			"Read the current workspace's direct and inherited management limits.",
			identity.WorkspaceRead, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[managedLimitsView], error) {
			view, _, err := managedLimitsContext(ctx, identityService, ex.Actor, ex.WorkspaceID, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[managedLimitsView]{}, err
			}
			return usecases.Reply[managedLimitsView]{
				Data: view, Summary: "Read the current workspace management limits.",
				Reference: workspaceReference(ex.WorkspaceID, view.TargetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          apiPrefix + "/workspaces/{workspaceId}/management/limits",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

type managedLimitsRawInput struct {
	TargetID         string          `json:"targetId"`
	ExpectedRevision json.RawMessage `json:"expectedRevision"`
	Revision         json.RawMessage `json:"revision"`
	Descendants      json.RawMessage `json:"descendants"`
	Memberships      json.RawMessage `json:"memberships"`
	Clients          json.RawMessage `json:"clients"`
	RetainedBytes    json.RawMessage `json:"retainedBytes"`
	ReviewToken      string          `json:"reviewToken,omitempty"`
}

const managedLimitsInputSchema = `{
  "type": "object",
  "properties": {
    "targetId": {"type": "string"},
    "expectedRevision": {"type": ["integer", "null"]},
    "revision": {"type": ["integer", "null"]},
    "descendants": {"type": ["integer", "string", "null"]},
    "memberships": {"type": ["integer", "string", "null"]},
    "clients": {"type": ["integer", "string", "null"]},
    "retainedBytes": {"type": ["integer", "string", "null"]}
  },
  "required": ["targetId"],
  "additionalProperties": false
}`

const managedLimitsApplySchema = `{
  "type": "object",
  "properties": {
    "targetId": {"type": "string"},
    "expectedRevision": {"type": ["integer", "null"]},
    "revision": {"type": ["integer", "null"]},
    "descendants": {"type": ["integer", "string", "null"]},
    "memberships": {"type": ["integer", "string", "null"]},
    "clients": {"type": ["integer", "string", "null"]},
    "retainedBytes": {"type": ["integer", "string", "null"]},
    "reviewToken": {"type": "string"}
  },
  "required": ["targetId", "reviewToken"],
  "additionalProperties": false
}`

func parseOptionalLimit(raw json.RawMessage) (bool, *int64, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return false, nil, nil
	}
	if trimmed == "null" {
		return true, nil, nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return false, nil, err
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return true, nil, nil
		}
		value, err := strconv.ParseInt(text, 10, 64)
		if err != nil || value < 0 {
			return false, nil, invalidInput("limit must be a non-negative whole number or unlimited")
		}
		return true, &value, nil
	}
	var value int64
	if err := json.Unmarshal(raw, &value); err != nil || value < 0 {
		return false, nil, invalidInput("limit must be a non-negative whole number or unlimited")
	}
	return true, &value, nil
}

func parseRevisionInput(expected, revision json.RawMessage) (int64, bool, error) {
	for _, raw := range []json.RawMessage{expected, revision} {
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" || trimmed == "null" {
			continue
		}
		var value int64
		if err := json.Unmarshal(raw, &value); err != nil || value < 0 {
			return 0, false, invalidInput("revision must be zero or greater")
		}
		return value, true, nil
	}
	return 0, false, nil
}

type managedLimitsFieldError struct {
	fields  map[string]string
	message string
}

func (e managedLimitsFieldError) Error() string { return e.message }

func (e managedLimitsFieldError) Unwrap() error { return usecases.ErrInvalidInput }

func (e managedLimitsFieldError) HTTPProblemFields() map[string]string { return e.fields }

type managedLimitsProposal struct {
	targetID     identity.WorkspaceID
	limits       identity.ManagedWorkspaceLimits
	revision     int64
	keepClients  bool
	keepRetained bool
}

func resolveManagedLimitsProposal(ctx context.Context, identityService *identity.Service, actor identity.Principal, workspaceID identity.WorkspaceID, input managedLimitsRawInput, surface usecases.Surface) (managedLimitsProposal, error) {
	targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
	if err != nil {
		if surface == usecases.SurfacePrivateUI {
			return managedLimitsProposal{}, privateUIBadRequest("invalid-target", "The target workspace is invalid.", nil, err)
		}
		return managedLimitsProposal{}, err
	}
	current, _, err := managedLimitsContext(ctx, identityService, actor, workspaceID, targetID)
	if err != nil {
		return managedLimitsProposal{}, err
	}
	if !current.Editable {
		if surface == usecases.SurfacePrivateUI {
			return managedLimitsProposal{}, privateUINotEditable(forbidden("only the direct managing workspace can change these limits"))
		}
		return managedLimitsProposal{}, forbidden("only the direct managing workspace can change these limits")
	}
	keepClients := !current.ClientsEnabled
	keepRetained := !current.FilesEnabled
	limits := identity.ManagedWorkspaceLimits{}
	fieldErrors := map[string]string{}
	fields := []struct {
		name   string
		raw    json.RawMessage
		target **int64
		keep   *bool
	}{
		{"descendants", input.Descendants, &limits.Descendants, nil},
		{"memberships", input.Memberships, &limits.Memberships, nil},
		{"clients", input.Clients, &limits.Clients, &keepClients},
		{"retainedBytes", input.RetainedBytes, &limits.RetainedBytes, &keepRetained},
	}
	for _, field := range fields {
		if field.keep != nil && *field.keep {
			continue
		}
		set, value, err := parseOptionalLimit(field.raw)
		if err != nil {
			if surface == usecases.SurfacePrivateUI {
				fieldErrors[field.name] = "Enter a non-negative whole number or leave the field blank."
				continue
			}
			return managedLimitsProposal{}, err
		}
		if set {
			*field.target = value
		} else if field.keep != nil {
			// Omitted clients/retainedBytes preserve the stored ceiling; explicit null (or "") clears it.
			*field.keep = true
		} else {
			*field.target = nil
		}
	}
	if len(fieldErrors) > 0 {
		return managedLimitsProposal{}, managedLimitsFieldError{fields: fieldErrors, message: "Check the highlighted fields, then try again."}
	}
	if keepClients {
		limits.Clients = current.Direct.Clients
	}
	if keepRetained {
		limits.RetainedBytes = current.Direct.RetainedBytes
	}
	revision, present, err := parseRevisionInput(input.ExpectedRevision, input.Revision)
	if err != nil {
		if surface == usecases.SurfacePrivateUI {
			return managedLimitsProposal{}, identity.ErrManagedLimitsStale
		}
		return managedLimitsProposal{}, err
	}
	if !present || revision < 0 || revision != current.Revision {
		if surface == usecases.SurfacePrivateUI {
			return managedLimitsProposal{}, identity.ErrManagedLimitsStale
		}
		if !present {
			return managedLimitsProposal{}, invalidInput("revision is required")
		}
		if revision < 0 {
			return managedLimitsProposal{}, invalidInput("revision must be zero or greater")
		}
		return managedLimitsProposal{}, identity.ErrManagedLimitsStale
	}
	return managedLimitsProposal{
		targetID: targetID, limits: limits, revision: revision,
		keepClients: keepClients, keepRetained: keepRetained,
	}, nil
}

type managedLimitsReviewClaims struct {
	ActorUserID int64                   `json:"actorUserId"`
	WorkspaceID int64                   `json:"workspaceId"`
	TargetID    int64                   `json:"targetId"`
	Revision    int64                   `json:"revision"`
	Limits      managedLimitsValuesView `json:"limits"`
	ExpiresAt   int64                   `json:"expiresAt"`
}

// shortcut: preview tokens use a per-process key, so multi-replica deployments
// need a shared review secret or DB-backed review tokens.
type managedLimitsReviewer struct {
	once sync.Once
	key  []byte
	ttl  time.Duration
	now  func() time.Time
}

func (r *managedLimitsReviewer) secret() []byte {
	r.once.Do(func() {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err == nil {
			r.key = key
		} else {
			r.key = []byte("dynamis-managed-limits-review-fallback")
		}
		if r.ttl <= 0 {
			r.ttl = 15 * time.Minute
		}
		if r.now == nil {
			r.now = time.Now
		}
	})
	return r.key
}

func (r *managedLimitsReviewer) issue(actor identity.Principal, workspaceID, targetID identity.WorkspaceID, limits identity.ManagedWorkspaceLimits, revision int64) (string, time.Time) {
	_ = r.secret()
	now := time.Now().UTC()
	if r.now != nil {
		now = r.now().UTC()
	}
	expires := now.Add(r.ttl)
	claims := managedLimitsReviewClaims{
		ActorUserID: int64(actor.UserID), WorkspaceID: int64(workspaceID), TargetID: int64(targetID),
		Revision: revision, Limits: limitsValuesView(limits), ExpiresAt: expires.Unix(),
	}
	payload, _ := json.Marshal(claims)
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, r.secret())
	mac.Write([]byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), expires
}

func (r *managedLimitsReviewer) verify(token string, actor identity.Principal, workspaceID, targetID identity.WorkspaceID, limits identity.ManagedWorkspaceLimits, revision int64) bool {
	encoded, signature, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	mac := hmac.New(sha256.New, r.secret())
	mac.Write([]byte(encoded))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(signature), []byte(expected)) != 1 {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	var claims managedLimitsReviewClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return false
	}
	_ = r.secret()
	now := time.Now().UTC()
	if r.now != nil {
		now = r.now().UTC()
	}
	if claims.ActorUserID != int64(actor.UserID) || claims.WorkspaceID != int64(workspaceID) ||
		claims.TargetID != int64(targetID) || claims.Revision != revision || claims.ExpiresAt <= now.Unix() {
		return false
	}
	want, _ := json.Marshal(limitsValuesView(limits))
	got, _ := json.Marshal(claims.Limits)
	return string(got) == string(want)
}

func managedLimitsResolveError(err error) error {
	var fields managedLimitsFieldError
	if errors.As(err, &fields) {
		return privateUIUnprocessable("limits-invalid", "Check the highlighted fields, then try again.", fields.fields, err)
	}
	return err
}

func managedLimitsUpdateUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	meta := writeMeta("managed_limits_update_v1", "Update managed workspace limits",
		"Replace direct workspace and membership ceilings. Omitted clients or retainedBytes preserve their ceilings; null means unlimited.",
		identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
		"managed_workspace.limits_updated", "Update the limits again using the latest revision.",
		usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP)
	return usecases.DefineRaw(meta, json.RawMessage(managedLimitsInputSchema), json.RawMessage(`{"type":"object"}`),
		func(ctx context.Context, ex usecases.Execution, raw json.RawMessage) (usecases.Response, error) {
			var input managedLimitsRawInput
			if err := json.Unmarshal(raw, &input); err != nil {
				return usecases.Response{}, invalidInput("limits input is invalid")
			}
			proposal, err := resolveManagedLimitsProposal(ctx, identityService, ex.Actor, ex.WorkspaceID, input, ex.Surface)
			if err != nil {
				return usecases.Response{}, managedLimitsResolveError(err)
			}
			if err := identityService.SetManagedLimitsIfUnchanged(ctx, ex.Actor, proposal.targetID, proposal.limits, proposal.revision, auditOf(ex), proposal.keepClients, proposal.keepRetained); err != nil {
				if ex.Surface == usecases.SurfacePrivateUI {
					switch {
					case errors.Is(err, identity.ErrInvalidProfile):
						return usecases.Response{}, privateUIUnprocessable("limits-invalid", "Check the highlighted fields, then try again.", map[string]string{"limits": "Enter a non-negative whole number or leave the field blank."}, err)
					case errors.Is(err, identity.ErrForbidden):
						return usecases.Response{}, privateUIProblem{status: http.StatusForbidden, code: "limits-denied", detail: "Limits could not be saved. Your management authority may have changed; contact the manager and try again.", cause: err}
					}
				}
				return usecases.Response{}, err
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				_, uiView, _, err := managedLimitsViews(ctx, identityService, ex.Actor, ex.WorkspaceID, proposal.targetID)
				if err != nil {
					return usecases.Response{}, err
				}
				return usecases.Response{
					Data:      uiView,
					Summary:   "Updated managed workspace limits.",
					Reference: workspaceReference(proposal.targetID, uiView.TargetName),
				}, nil
			}
			return usecases.Response{
				Data:      managedGrantMutationView{Status: "updated"},
				Summary:   "Updated managed workspace limits.",
				Reference: workspaceReference(proposal.targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/limits",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				raw, err := routeInput(r, "targetId")
				if err != nil {
					return nil, err
				}
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(raw, &fields); err != nil {
					return nil, err
				}
				for _, name := range []string{"expectedRevision", "descendants", "memberships"} {
					if _, ok := fields[name]; !ok {
						return nil, fmt.Errorf("%w: %s is required", usecases.ErrInvalidInput, name)
					}
				}
				return raw, nil
			},
		}),
	)
}

func managedLimitsPreviewUseCase(identityService *identity.Service, reviewer *managedLimitsReviewer) (*usecases.Descriptor, error) {
	meta := readMeta("managed_limits_preview_v1", "Preview managed workspace limits",
		"Validate and preview proposed ceilings for a directly managed workspace, returning a review token for apply.",
		identity.WorkspaceRead, usecases.SurfacePrivateUI)
	return usecases.DefineRaw(meta, json.RawMessage(managedLimitsInputSchema), json.RawMessage(`{"type":"object"}`),
		func(ctx context.Context, ex usecases.Execution, raw json.RawMessage) (usecases.Response, error) {
			var input managedLimitsRawInput
			if err := json.Unmarshal(raw, &input); err != nil {
				return usecases.Response{}, invalidInput("limits input is invalid")
			}
			proposal, err := resolveManagedLimitsProposal(ctx, identityService, ex.Actor, ex.WorkspaceID, input, ex.Surface)
			if err != nil {
				return usecases.Response{}, managedLimitsResolveError(err)
			}
			token, expires := reviewer.issue(ex.Actor, ex.WorkspaceID, proposal.targetID, proposal.limits, proposal.revision)
			return usecases.Response{
				Data: managedLimitsPreviewView{
					ReviewToken: token, Limits: limitsValuesView(proposal.limits),
					Revision: proposal.revision, ExpiresAt: expires.Format(time.RFC3339Nano),
				},
				Summary:   "Previewed managed workspace limits.",
				Reference: workspaceReference(proposal.targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits/preview",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managedLimitsApplyUseCase(identityService *identity.Service, reviewer *managedLimitsReviewer) (*usecases.Descriptor, error) {
	meta := writeMeta("managed_limits_apply_v1", "Apply reviewed managed workspace limits",
		"Apply the exact reviewed limits using the preview token and reviewed revision.",
		identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
		"managed_workspace.limits_updated", "Update the limits again using the latest revision.",
		usecases.SurfacePrivateUI)
	return usecases.DefineRaw(meta, json.RawMessage(managedLimitsApplySchema), json.RawMessage(`{"type":"object"}`),
		func(ctx context.Context, ex usecases.Execution, raw json.RawMessage) (usecases.Response, error) {
			var input managedLimitsRawInput
			if err := json.Unmarshal(raw, &input); err != nil {
				return usecases.Response{}, invalidInput("limits input is invalid")
			}
			if strings.TrimSpace(input.ReviewToken) == "" {
				return usecases.Response{}, privateUIProblem{status: http.StatusBadRequest, code: "limits-invalid", detail: "Review the limits before applying them.", cause: invalidInput("reviewToken is required")}
			}
			proposal, err := resolveManagedLimitsProposal(ctx, identityService, ex.Actor, ex.WorkspaceID, input, ex.Surface)
			if err != nil {
				return usecases.Response{}, managedLimitsResolveError(err)
			}
			if !reviewer.verify(input.ReviewToken, ex.Actor, ex.WorkspaceID, proposal.targetID, proposal.limits, proposal.revision) {
				return usecases.Response{}, identity.ErrManagedLimitsStale
			}
			if err := identityService.SetManagedLimitsIfUnchanged(ctx, ex.Actor, proposal.targetID, proposal.limits, proposal.revision, auditOf(ex), proposal.keepClients, proposal.keepRetained); err != nil {
				if errors.Is(err, identity.ErrInvalidProfile) {
					return usecases.Response{}, privateUIUnprocessable("limits-invalid", "Check the highlighted fields, then try again.", map[string]string{"limits": "Enter a non-negative whole number or leave the field blank."}, err)
				}
				if errors.Is(err, identity.ErrForbidden) {
					return usecases.Response{}, privateUIProblem{status: http.StatusForbidden, code: "limits-denied", detail: "Limits could not be saved. Your management authority may have changed; contact the manager and try again.", cause: err}
				}
				return usecases.Response{}, err
			}
			_, uiView, _, err := managedLimitsViews(ctx, identityService, ex.Actor, ex.WorkspaceID, proposal.targetID)
			if err != nil {
				return usecases.Response{}, err
			}
			return usecases.Response{
				Data:      uiView,
				Summary:   "Applied reviewed managed workspace limits.",
				Reference: workspaceReference(proposal.targetID, uiView.TargetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits/apply",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}
