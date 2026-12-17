package managementinput

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type deletionPreviewChild struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type deletionPreviewView struct {
	WorkspaceID      string                              `json:"workspaceId"`
	WorkspaceName    string                              `json:"workspaceName"`
	ManagerID        string                              `json:"managerId"`
	ManagerName      string                              `json:"managerName"`
	DirectChildren   []deletionPreviewChild              `json:"directChildren"`
	RecoveryDeadline time.Time                           `json:"recoveryDeadline"`
	ScheduledAt      *time.Time                          `json:"scheduledAt"`
	ConsequenceToken string                              `json:"consequenceToken"`
	AffectedControls []string                            `json:"affectedControls"`
	ControlDetails   []identity.WorkspaceDeletionControl `json:"controlDetails"`
}

type deletionPreviewUIChild struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// deletionPreviewUIView matches the legacy private UI workspace deletion
// preview shape: integer workspace and user identifiers.
type deletionPreviewUIView struct {
	WorkspaceID      int64                               `json:"workspaceId"`
	WorkspaceName    string                              `json:"workspaceName"`
	ManagerID        int64                               `json:"managerId"`
	ManagerName      string                              `json:"managerName"`
	DirectChildren   []deletionPreviewUIChild            `json:"directChildren"`
	RecoveryDeadline time.Time                           `json:"recoveryDeadline"`
	ScheduledAt      *time.Time                          `json:"scheduledAt"`
	ConsequenceToken string                              `json:"consequenceToken"`
	AffectedControls []string                            `json:"affectedControls"`
	ControlDetails   []identity.WorkspaceDeletionControl `json:"controlDetails"`
}

type deletionMutationInput struct {
	Confirm          *bool      `json:"confirm,omitempty"`
	At               *time.Time `json:"at,omitempty"`
	ConsequenceToken string     `json:"consequenceToken,omitempty"`
}

type lifecycleMutationView struct {
	WorkspaceID string     `json:"workspaceId"`
	Status      string     `json:"status"`
	ScheduledAt *time.Time `json:"scheduledAt,omitempty"`
}

type workspaceDeletionScheduledView struct {
	WorkspaceID int64     `json:"workspaceId"`
	Scheduled   bool      `json:"scheduled"`
	ScheduledAt time.Time `json:"scheduledAt"`
}

type workspaceDeletionCanceledView struct {
	WorkspaceID int64 `json:"workspaceId"`
	Canceled    bool  `json:"canceled"`
}

type workspaceDeletedView struct {
	WorkspaceID int64 `json:"workspaceId"`
	Deleted     bool  `json:"deleted"`
}

type recoverableWorkspaceView struct {
	WorkspaceID       string    `json:"workspaceId"`
	WorkspaceName     string    `json:"workspaceName"`
	ManagerID         string    `json:"managerId"`
	ManagerName       string    `json:"managerName"`
	RecoveryDeadline  time.Time `json:"recoveryDeadline"`
	UnavailableReason string    `json:"unavailableReason"`
}

type recoverableWorkspacesView struct {
	Workspaces []recoverableWorkspaceView `json:"workspaces"`
}

type recoverableWorkspaceUIView struct {
	WorkspaceID       int64     `json:"workspaceId"`
	WorkspaceName     string    `json:"workspaceName"`
	ManagerID         int64     `json:"managerId"`
	ManagerName       string    `json:"managerName"`
	RecoveryDeadline  time.Time `json:"recoveryDeadline"`
	UnavailableReason string    `json:"unavailableReason"`
}

type recoverableWorkspacesUIView struct {
	Workspaces []recoverableWorkspaceUIView `json:"workspaces"`
}

type recoverableWorkspacesInput struct {
	SessionSecret string `json:"sessionSecret,omitempty"`
}

type workspaceRestoreInput struct {
	WorkspaceID   string `json:"workspaceId"`
	Confirm       *bool  `json:"confirm,omitempty"`
	SessionSecret string `json:"sessionSecret,omitempty"`
}

type workspaceRestoreView struct {
	WorkspaceID string `json:"workspaceId"`
	Status      string `json:"status"`
}

type workspaceRestoreUIView struct {
	WorkspaceID int64 `json:"workspaceId"`
	Restored    bool  `json:"restored"`
}

func lifecycleError(err error) error {
	switch {
	case errors.Is(err, identity.ErrInvalidProfile):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, identity.ErrInvalidWorkspaceID):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func lifecycleErrorFor(surface usecases.Surface, err error) error {
	if surface == usecases.SurfacePrivateUI {
		switch {
		case errors.Is(err, identity.ErrInvalidProfile), errors.Is(err, identity.ErrInvalidWorkspaceID):
			return privateUIUnprocessable("invalid-deletion", "Check the confirmation and future deletion date, then try again.", nil, err)
		case errors.Is(err, identity.ErrWorkspaceDeletionRoot):
			return privateUIProblem{status: http.StatusConflict, code: "workspace-deletion-root", detail: "An unmanaged root workspace cannot be deleted. Contact an instance administrator for assistance.", cause: err}
		case errors.Is(err, identity.ErrWorkspaceDeletionChanged):
			return privateUIProblem{status: http.StatusConflict, code: "workspace-deletion-changed", detail: "Deletion consequences changed. Review them again.", cause: err}
		case errors.Is(err, identity.ErrForbidden):
			return privateUIProblem{status: http.StatusForbidden, code: "workspace-forbidden", detail: "The requested workspace is not available.", cause: err}
		}
	}
	return lifecycleError(err)
}

func recoverySessionError(err error) error {
	if err == nil {
		return nil
	}
	return forbidden("a valid recovery session is required")
}

func recoveryOperator(identityService *identity.Service, ctx context.Context, ex usecases.Execution, sessionSecret string) (identity.Principal, error) {
	if ex.Surface != usecases.SurfacePrivateUI {
		return ex.Actor, nil
	}
	actor, err := identityService.AuthenticateRecoverySession(ctx, sessionSecret)
	if err != nil {
		return identity.Principal{}, recoverySessionError(err)
	}
	return actor, nil
}

func deletionPreviewViews(value identity.WorkspaceDeletionPreview) (deletionPreviewView, deletionPreviewUIView) {
	children := make([]deletionPreviewChild, 0, len(value.DirectChildren))
	uiChildren := make([]deletionPreviewUIChild, 0, len(value.DirectChildren))
	for _, child := range value.DirectChildren {
		children = append(children, deletionPreviewChild{ID: child.ID.String(), Name: child.Name})
		uiChildren = append(uiChildren, deletionPreviewUIChild{ID: int64(child.ID), Name: child.Name})
	}
	controls := value.AffectedControls
	if controls == nil {
		controls = []string{}
	}
	details := value.ControlDetails
	if details == nil {
		details = []identity.WorkspaceDeletionControl{}
	}
	view := deletionPreviewView{
		WorkspaceID: value.WorkspaceID.String(), WorkspaceName: value.WorkspaceName,
		ManagerID: value.ManagerID.String(), ManagerName: value.ManagerName,
		DirectChildren: children, RecoveryDeadline: value.RecoveryDeadline,
		ScheduledAt: value.ScheduledAt, ConsequenceToken: value.ConsequenceToken,
		AffectedControls: controls, ControlDetails: details,
	}
	uiView := deletionPreviewUIView{
		WorkspaceID: int64(value.WorkspaceID), WorkspaceName: value.WorkspaceName,
		ManagerID: int64(value.ManagerID), ManagerName: value.ManagerName,
		DirectChildren: uiChildren, RecoveryDeadline: value.RecoveryDeadline,
		ScheduledAt: value.ScheduledAt, ConsequenceToken: value.ConsequenceToken,
		AffectedControls: controls, ControlDetails: details,
	}
	return view, uiView
}

// WorkspaceLifecycleUseCases registers workspace deletion, recovery, and
// portability-safe lifecycle actions on the shared use-case registry.
func WorkspaceLifecycleUseCases(identityService *identity.Service) ([]*usecases.Descriptor, error) {
	if identityService == nil {
		return nil, errors.New("workspace lifecycle use cases require the identity service")
	}
	preview, err := usecases.Define(
		readMeta("workspace_deletion_preview_v1", "Preview workspace deletion",
			"Preview deletion consequences, direct-child promotion, and the confirmation token for the current workspace owner.",
			identity.WorkspaceDelete, usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[any], error) {
			value, err := identityService.PreviewWorkspaceDeletion(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[any]{}, lifecycleErrorFor(ex.Surface, err)
			}
			view, uiView := deletionPreviewViews(value)
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data: uiView, Summary: "Previewed workspace deletion consequences for " + value.WorkspaceName + ".",
					Reference: workspaceReference(value.WorkspaceID, value.WorkspaceName),
				}, nil
			}
			return usecases.Reply[any]{
				Data: view, Summary: "Previewed workspace deletion consequences for " + value.WorkspaceName + ".",
				Reference: workspaceReference(value.WorkspaceID, value.WorkspaceName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/deletion",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          apiPrefix + "/workspaces/{workspaceId}/deletion",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	schedule, err := usecases.Define(
		writeMeta("workspace_deletion_schedule_v1", "Schedule workspace deletion",
			"Schedule workspace deletion at a future time using the exact reviewed consequence token.",
			identity.WorkspaceDelete, usecases.HighRiskAction(usecases.ActionCategoryDestructive),
			"workspace.deletion_scheduled", "Cancel the scheduled deletion before it runs; a deleted workspace can be restored while its recovery window remains open.",
			usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input deletionMutationInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfacePrivateUI {
				if input.Confirm == nil || !*input.Confirm || input.ConsequenceToken == "" {
					return usecases.Reply[any]{}, privateUIUnprocessable("confirmation-required", "Check the confirmation and future deletion date, then try again.", nil, invalidInput("confirmation is required"))
				}
				if input.At == nil {
					return usecases.Reply[any]{}, privateUIUnprocessable("invalid-deletion", "Check the confirmation and future deletion date, then try again.", nil, invalidInput("at is required"))
				}
			} else if input.At == nil || input.ConsequenceToken == "" {
				return usecases.Reply[any]{}, invalidInput("at and consequenceToken are required")
			}
			at := input.At.UTC()
			if err := identityService.ScheduleWorkspaceDeletion(ctx, ex.Actor, at, input.ConsequenceToken, auditOf(ex)); err != nil {
				return usecases.Reply[any]{}, lifecycleErrorFor(ex.Surface, err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      workspaceDeletionScheduledView{WorkspaceID: int64(ex.WorkspaceID), Scheduled: true, ScheduledAt: at},
					Summary:   "Scheduled workspace deletion for " + formatWorkspaceTime(at) + ".",
					Reference: workspaceReference(ex.WorkspaceID, ""),
				}, nil
			}
			return usecases.Reply[any]{
				Data:      lifecycleMutationView{WorkspaceID: ex.WorkspaceID.String(), Status: "scheduled", ScheduledAt: &at},
				Summary:   "Scheduled workspace deletion for " + formatWorkspaceTime(at) + ".",
				Reference: workspaceReference(ex.WorkspaceID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/deletion/schedule",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          apiPrefix + "/workspaces/{workspaceId}/deletion",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	cancel, err := usecases.Define(
		writeMeta("workspace_deletion_cancel_v1", "Cancel workspace deletion",
			"Cancel a scheduled deletion for the current workspace owner.",
			identity.WorkspaceDelete, usecases.OrdinaryAction(),
			"workspace.deletion_canceled", "Schedule deletion again if the workspace still needs to be removed.",
			usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[any], error) {
			if err := identityService.CancelWorkspaceDeletion(ctx, ex.Actor, auditOf(ex)); err != nil {
				return usecases.Reply[any]{}, lifecycleErrorFor(ex.Surface, err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      workspaceDeletionCanceledView{WorkspaceID: int64(ex.WorkspaceID), Canceled: true},
					Summary:   "Canceled scheduled workspace deletion.",
					Reference: workspaceReference(ex.WorkspaceID, ""),
				}, nil
			}
			return usecases.Reply[any]{
				Data:      lifecycleMutationView{WorkspaceID: ex.WorkspaceID.String(), Status: "canceled"},
				Summary:   "Canceled scheduled workspace deletion.",
				Reference: workspaceReference(ex.WorkspaceID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/deletion/cancel",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path:          apiPrefix + "/workspaces/{workspaceId}/deletion",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	remove, err := usecases.Define(
		writeMeta("workspace_delete_v1", "Delete workspace",
			"Delete the current workspace and promote its direct children using the exact reviewed consequence token.",
			identity.WorkspaceDelete, usecases.HighRiskAction(usecases.ActionCategoryDestructive),
			"workspace.deleted", "Restore the workspace from the recoverable list while its recovery window and manager remain available.",
			usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input deletionMutationInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfacePrivateUI {
				if input.Confirm == nil || !*input.Confirm || input.ConsequenceToken == "" {
					return usecases.Reply[any]{}, privateUIUnprocessable("confirmation-required", "Check the confirmation and future deletion date, then try again.", nil, invalidInput("confirmation is required"))
				}
			} else if input.ConsequenceToken == "" {
				return usecases.Reply[any]{}, invalidInput("consequenceToken is required")
			}
			if err := identityService.DeleteWorkspace(ctx, ex.Actor, input.ConsequenceToken, auditOf(ex)); err != nil {
				return usecases.Reply[any]{}, lifecycleErrorFor(ex.Surface, err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      workspaceDeletedView{WorkspaceID: int64(ex.WorkspaceID), Deleted: true},
					Summary:   "Deleted workspace and promoted its direct children.",
					Reference: workspaceReference(ex.WorkspaceID, ""),
				}, nil
			}
			return usecases.Reply[any]{
				Data:      lifecycleMutationView{WorkspaceID: ex.WorkspaceID.String(), Status: "deleted"},
				Summary:   "Deleted workspace and promoted its direct children.",
				Reference: workspaceReference(ex.WorkspaceID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/deletion/delete",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          apiPrefix + "/workspaces/{workspaceId}/deletion",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	listRecoverableMeta := readMeta("recoverable_workspaces_list_v1", "List recoverable workspaces",
		"List workspaces deleted by the authenticated former owner that remain inside their recovery window.",
		identity.WorkspaceRead, usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP)
	// The identity service enforces deletion-owner recovery authority and
	// session MFA; the private UI route exchanges its session cookie for a
	// recovery principal inside the handler.
	listRecoverableMeta.Scope = usecases.ScopeSelf
	listRecoverableMeta.Permissions = nil
	listRecoverable, err := usecases.Define(
		listRecoverableMeta,
		func(ctx context.Context, ex usecases.Execution, input recoverableWorkspacesInput) (usecases.Reply[any], error) {
			actor, err := recoveryOperator(identityService, ctx, ex, input.SessionSecret)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			items, err := identityService.ListRecoverableWorkspaces(ctx, actor)
			if err != nil {
				return usecases.Reply[any]{}, lifecycleErrorFor(ex.Surface, err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				workspaces := make([]recoverableWorkspaceUIView, 0, len(items))
				for _, item := range items {
					workspaces = append(workspaces, recoverableWorkspaceUIView{
						WorkspaceID: int64(item.WorkspaceID), WorkspaceName: item.WorkspaceName,
						ManagerID: int64(item.ManagerID), ManagerName: item.ManagerName,
						RecoveryDeadline: item.RecoveryDeadline, UnavailableReason: item.UnavailableReason,
					})
				}
				return usecases.Reply[any]{
					Data:    recoverableWorkspacesUIView{Workspaces: workspaces},
					Summary: fmt.Sprintf("Listed %d recoverable workspace(s).", len(workspaces)),
				}, nil
			}
			workspaces := make([]recoverableWorkspaceView, 0, len(items))
			for _, item := range items {
				workspaces = append(workspaces, recoverableWorkspaceView{
					WorkspaceID: item.WorkspaceID.String(), WorkspaceName: item.WorkspaceName,
					ManagerID: item.ManagerID.String(), ManagerName: item.ManagerName,
					RecoveryDeadline: item.RecoveryDeadline, UnavailableReason: item.UnavailableReason,
				})
			}
			return usecases.Reply[any]{
				Data:    recoverableWorkspacesView{Workspaces: workspaces},
				Summary: fmt.Sprintf("Listed %d recoverable workspace(s).", len(workspaces)),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          uiPrefix + "/workspaces/recoverable",
			DecodeRequest: sessionInputDecoder(),
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          apiPrefix + "/recoverable-workspaces",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	restoreMeta := writeMeta("workspace_restore_v1", "Restore workspace",
		"Restore a recoverable workspace under its original manager. Promoted children remain in place.",
		identity.WorkspaceUpdate, usecases.OrdinaryAction(),
		"workspace.restore", "Delete the restored workspace again through the deletion flow.",
		usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP)
	// Recovery authority is the deletion-owner roster plus session MFA (UI)
	// or a scoped API token (API), rechecked transactionally by the identity
	// service; the private UI route accepts the legacy {workspaceId} path
	// segment for a workspace the caller is no longer an active member of.
	restoreMeta.Scope = usecases.ScopeSelf
	restoreMeta.Permissions = nil
	restore, err := usecases.Define(
		restoreMeta,
		func(ctx context.Context, ex usecases.Execution, input workspaceRestoreInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfacePrivateUI && (input.Confirm == nil || !*input.Confirm) {
				return usecases.Reply[any]{}, invalidInput("confirmation is required")
			}
			actor, err := recoveryOperator(identityService, ctx, ex, input.SessionSecret)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			workspace, err := parseWorkspaceRefInput(input.WorkspaceID, "workspaceId")
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			if err := identityService.RestoreWorkspace(ctx, actor, workspace, auditOf(ex)); err != nil {
				return usecases.Reply[any]{}, lifecycleErrorFor(ex.Surface, err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      workspaceRestoreUIView{WorkspaceID: int64(workspace), Restored: true},
					Summary:   "Restored workspace " + workspace.String() + ".",
					Reference: workspaceReference(workspace, ""),
				}, nil
			}
			return usecases.Reply[any]{
				Data:      workspaceRestoreView{WorkspaceID: workspace.String(), Status: "restored"},
				Summary:   "Restored workspace " + workspace.String() + ".",
				Reference: workspaceReference(workspace, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/recoverable/{workspaceId}/restore",
			DecodeRequest: sessionInputDecoder("workspaceId"),
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          apiPrefix + "/recoverable-workspaces/{workspaceId}/restore",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "workspaceId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{preview, schedule, cancel, remove, listRecoverable, restore}, nil
}
