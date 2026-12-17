package managementinput

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type managedWorkspaceSummaryView struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Locale string `json:"locale"`
}

type managedInvitationSummaryView struct {
	ID              int64     `json:"id"`
	Email           string    `json:"email"`
	Status          string    `json:"status"`
	ExpiresAt       time.Time `json:"expiresAt"`
	DeliveryFailed  bool      `json:"deliveryFailed"`
	DeliveryUnknown bool      `json:"deliveryUnknown"`
}

type managedWorkspacesOverviewView struct {
	WorkspaceID int64                          `json:"workspaceId"`
	Role        identity.Role                  `json:"role"`
	ModeEnabled bool                           `json:"modeEnabled"`
	Workspaces  []managedWorkspaceSummaryView  `json:"workspaces"`
	Descendants []managedWorkspaceSummaryView  `json:"descendants"`
	Invitations []managedInvitationSummaryView `json:"invitations"`
}

type managedFeatureRestrictionView struct {
	ManagingWorkspaceID   int64  `json:"managingWorkspaceId"`
	ManagingWorkspaceName string `json:"managingWorkspaceName"`
	Direct                bool   `json:"direct"`
}

type managedFeatureView struct {
	Name         string                          `json:"name"`
	Restricted   bool                            `json:"restricted"`
	Direct       bool                            `json:"direct"`
	Revision     int64                           `json:"revision"`
	Restrictions []managedFeatureRestrictionView `json:"restrictions"`
}

type managedFeaturesView struct {
	WorkspaceID int64                `json:"workspaceId"`
	TargetID    int64                `json:"targetId"`
	TargetName  string               `json:"targetName"`
	Manager     bool                 `json:"manager"`
	Features    []managedFeatureView `json:"features"`
}

type managedFeatureInput struct {
	TargetID string `json:"targetId"`
}

type managedFeatureSetInput struct {
	TargetID   string `json:"targetId"`
	Feature    string `json:"feature"`
	Restricted *bool  `json:"restricted"`
	Revision   *int64 `json:"revision,omitempty"`
}

func managedWorkspaceSummaryViews(items []identity.WorkspaceSummary) []managedWorkspaceSummaryView {
	result := make([]managedWorkspaceSummaryView, 0, len(items))
	for _, item := range items {
		result = append(result, managedWorkspaceSummaryView{ID: int64(item.ID), Name: item.Name, Locale: item.Locale})
	}
	return result
}

func managedFeaturesContext(ctx context.Context, identityService *identity.Service, actor identity.Principal, workspaceID, targetID identity.WorkspaceID) (managedFeaturesView, error) {
	view, err := identityService.ManagedWorkspaceGrants(ctx, actor, targetID)
	if err != nil {
		return managedFeaturesView{}, err
	}
	restrictions, revisions, err := identityService.ManagedFeatureSnapshot(ctx, actor, targetID)
	if err != nil {
		return managedFeaturesView{}, err
	}
	installed, err := identityService.InstalledManagedFeatures(ctx)
	if err != nil {
		return managedFeaturesView{}, err
	}
	manager := view.ManagingWorkspaceID == workspaceID
	var managed []identity.WorkspaceSummary
	if manager {
		managed, err = identityService.ListManagedWorkspaces(ctx, actor)
	} else {
		managed, err = identityService.ListManagedWorkspaceDescendants(ctx, actor)
	}
	if err != nil {
		return managedFeaturesView{}, err
	}
	targetName := ""
	for _, item := range managed {
		if item.ID == targetID {
			targetName = item.Name
			break
		}
	}
	result := managedFeaturesView{
		WorkspaceID: int64(workspaceID), TargetID: int64(targetID),
		TargetName: targetName, Manager: manager,
		Features: make([]managedFeatureView, 0, len(installed)),
	}
	for _, feature := range installed {
		entry := managedFeatureView{
			Name: feature, Revision: revisions[feature],
			Restrictions: make([]managedFeatureRestrictionView, 0),
		}
		for _, restriction := range restrictions {
			if restriction.Feature != feature {
				continue
			}
			entry.Restricted = true
			if restriction.Direct {
				entry.Direct = true
			}
			entry.Restrictions = append(entry.Restrictions, managedFeatureRestrictionView{
				ManagingWorkspaceID:   int64(restriction.ManagingWorkspaceID),
				ManagingWorkspaceName: restriction.ManagingWorkspaceName,
				Direct:                restriction.Direct,
			})
		}
		result.Features = append(result.Features, entry)
	}
	return result, nil
}

func managedWorkspaceOverviewUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_workspaces_overview_get_v1", "Read managed workspaces overview",
			"List direct managed workspaces, delegated descendants, and creation invitations for a managing owner or administrator.",
			identity.WorkspaceRead, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[managedWorkspacesOverviewView], error) {
			current, err := identityService.AuthorizePrincipal(ctx, ex.Actor, ex.WorkspaceID, "invitations:read")
			if err != nil || (current.Role != identity.Owner && current.Role != identity.Admin) {
				return usecases.Reply[managedWorkspacesOverviewView]{}, forbidden("managing owner or administrator access is required")
			}
			workspaces, err := identityService.ListManagedWorkspaces(ctx, current)
			if err != nil {
				return usecases.Reply[managedWorkspacesOverviewView]{}, err
			}
			invitations, err := identityService.ListManagedWorkspaceInvitations(ctx, current)
			if err != nil {
				return usecases.Reply[managedWorkspacesOverviewView]{}, err
			}
			descendants, err := identityService.ListManagedWorkspaceDescendants(ctx, current)
			if err != nil {
				return usecases.Reply[managedWorkspacesOverviewView]{}, err
			}
			listedInvitations := make([]managedInvitationSummaryView, 0, len(invitations))
			for _, invitation := range invitations {
				listedInvitations = append(listedInvitations, managedInvitationSummaryView{
					ID: int64(invitation.ID), Email: invitation.Email, Status: invitation.Status,
					ExpiresAt: invitation.ExpiresAt, DeliveryFailed: invitation.DeliveryFailed,
					DeliveryUnknown: invitation.DeliveryUnknown,
				})
			}
			return usecases.Reply[managedWorkspacesOverviewView]{
				Data: managedWorkspacesOverviewView{
					WorkspaceID: int64(ex.WorkspaceID), Role: current.Role,
					ModeEnabled: identityService.WorkspaceCreationEnabled(),
					Workspaces:  managedWorkspaceSummaryViews(workspaces),
					Descendants: managedWorkspaceSummaryViews(descendants),
					Invitations: listedInvitations,
				},
				Summary:   "Loaded managed workspaces overview.",
				Reference: workspaceReference(ex.WorkspaceID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          uiPrefix + "/workspaces/{workspaceId}/managed-workspaces",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func managedFeaturesGetUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("managed_features_get_v1", "Read managed feature restrictions",
			"Read installed feature controls and inherited or direct restrictions for one authorized target workspace.",
			identity.WorkspaceRead, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input managedFeatureInput) (usecases.Reply[managedFeaturesView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedFeaturesView]{}, err
			}
			view, err := managedFeaturesContext(ctx, identityService, ex.Actor, ex.WorkspaceID, targetID)
			if err != nil {
				return usecases.Reply[managedFeaturesView]{}, err
			}
			return usecases.Reply[managedFeaturesView]{
				Data: view, Summary: "Loaded managed feature restrictions.",
				Reference: workspaceReference(targetID, view.TargetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managedFeatureSetUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("managed_feature_set_v1", "Set managed feature restriction",
			"Restrict or restore one installed feature for a directly managed target using the reviewed revision.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
			"managed_workspace.feature_restriction", "Set the feature to its prior restriction state using the current revision.",
			usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input managedFeatureSetInput) (usecases.Reply[managedFeaturesView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managedFeaturesView]{}, err
			}
			if input.Feature == "" || input.Restricted == nil || (input.Revision != nil && *input.Revision < 0) {
				return usecases.Reply[managedFeaturesView]{}, privateUIBadRequest("invalid-request", "The restriction change is invalid.", nil, invalidInput("feature, restricted, and a non-negative revision are required"))
			}
			if input.Revision == nil {
				return usecases.Reply[managedFeaturesView]{}, privateUIConflict("managed-feature-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", identity.ErrManagedFeatureStale)
			}
			current, err := identityService.ManagedWorkspaceGrants(ctx, ex.Actor, targetID)
			if err != nil {
				return usecases.Reply[managedFeaturesView]{}, err
			}
			if current.ManagingWorkspaceID != ex.WorkspaceID {
				return usecases.Reply[managedFeaturesView]{}, forbidden("only the direct manager can change feature restrictions")
			}
			if err := identityService.SetManagedFeatureRestrictionIfRevision(ctx, ex.Actor, targetID, input.Feature, *input.Restricted, *input.Revision, auditOf(ex)); err != nil {
				if errors.Is(err, identity.ErrManagedFeatureStale) {
					return usecases.Reply[managedFeaturesView]{}, err
				}
				return usecases.Reply[managedFeaturesView]{}, err
			}
			view, err := managedFeaturesContext(ctx, identityService, ex.Actor, ex.WorkspaceID, targetID)
			if err != nil {
				return usecases.Reply[managedFeaturesView]{}, err
			}
			return usecases.Reply[managedFeaturesView]{
				Data: view, Summary: "Updated managed feature restrictions.",
				Reference: workspaceReference(targetID, view.TargetName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}
