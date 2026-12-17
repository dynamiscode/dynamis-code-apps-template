package engagement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type engagementMoveInput struct {
	EngagementID    string `json:"engagementId"`
	StageID         string `json:"stageId"`
	ExpectedStageID string `json:"expectedStageId,omitempty"`
}

type engagementRenameInput struct {
	EngagementID string `json:"engagementId"`
	Name         string `json:"name"`
}

type engagementAssigneeInput struct {
	EngagementID string `json:"engagementId"`
	AssigneeID   string `json:"assigneeId"`
}

type engagementActionResult struct {
	EngagementID string `json:"engagementId"`
	Summary      string `json:"summary,omitempty"`
}

// UseCases returns registry-backed engagement write actions. The same service
// methods, authorization checks and audit records apply regardless of whether
// a tool call arrives through MCP or the assistant.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("engagement use cases require the engagement service")
	}
	meta := func(id, title, description, auditAction, recovery string, permissions ...identity.Permission) usecases.Meta {
		surfaces := []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant}
		return usecases.Meta{
			ID: id, Version: "v1", Title: title, Description: description,
			Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
			Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
			AuditAction: auditAction, Recovery: recovery,
			SupportedSurfaces: surfaces,
			DefaultSurfaces:   surfaces,
		}
	}
	move, err := usecases.Define(meta(
		"engagements_move_v1", "Move engagement",
		"Move one authorized engagement to a different active stage.",
		"engagement.move", "Move the engagement back to its previous stage; stage history records both moves.",
		"engagements:read", "engagements:update", "engagement_stages:read",
	), func(ctx context.Context, ex usecases.Execution, input engagementMoveInput) (usecases.Reply[any], error) {
		engagementID := ParseID(input.EngagementID)
		stageID := ParseStageID(input.StageID)
		if engagementID <= 0 && ex.Surface == usecases.SurfacePrivateUI {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
		}
		if engagementID <= 0 || stageID <= 0 {
			return usecases.Reply[any]{}, fmt.Errorf("%w: engagementId and stageId are required", usecases.ErrInvalidInput)
		}
		audit := identity.AuditContext{RequestID: ex.RequestID}
		var moveErr error
		if ex.Surface == usecases.SurfacePrivateUI {
			moveErr = s.MoveIfStage(ctx, ex.Actor, ex.WorkspaceID, engagementID, stageID, ParseStageID(input.ExpectedStageID), audit)
		} else {
			moveErr = s.Move(ctx, ex.Actor, ex.WorkspaceID, engagementID, stageID, audit)
		}
		if moveErr != nil {
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, moveErr)
			}
			return usecases.Reply[any]{}, engagementUseCaseError(moveErr)
		}
		var data any = engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement moved."}
		if ex.Surface == usecases.SurfacePrivateUI {
			data = engagementSavedResult{EngagementID: input.EngagementID, Saved: true}
		}
		return usecases.Reply[any]{
			Data:      data,
			Summary:   "Moved the engagement to the selected stage.",
			Reference: &usecases.Reference{Type: "engagement", ID: input.EngagementID},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementMoveInput)
		engagementID := ParseID(input.EngagementID)
		stageID := ParseStageID(input.StageID)
		if engagementID <= 0 || stageID <= 0 {
			return nil, fmt.Errorf("%w: engagementId and stageId are required", usecases.ErrInvalidInput)
		}
		return s.moveProposal(ctx, ex, engagementID, stageID, input)
	}), usecases.WithRoute(apiRoute(http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/stage", http.StatusNoContent, decodeEngagementMoveAPIRoute)), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/stage", http.StatusOK, decodeEngagementMoveUIRoute)))
	if err != nil {
		return nil, err
	}
	rename, err := usecases.Define(meta(
		"engagements_rename_v1", "Rename engagement",
		"Rename one authorized engagement.",
		"engagement.name.update", "Rename the engagement again; the prior name is not retained in app history.",
		"engagements:read", "engagements:update",
	), func(ctx context.Context, ex usecases.Execution, input engagementRenameInput) (usecases.Reply[any], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
			}
			return usecases.Reply[any]{}, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		if err := s.SetName(ctx, ex.Actor, ex.WorkspaceID, engagementID, input.Name, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
			}
			return usecases.Reply[any]{}, engagementUseCaseError(err)
		}
		var data any = engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement renamed."}
		if ex.Surface == usecases.SurfacePrivateUI {
			data = engagementSavedResult{EngagementID: input.EngagementID, Saved: true}
		}
		return usecases.Reply[any]{
			Data:      data,
			Summary:   "Renamed the engagement.",
			Reference: &usecases.Reference{Type: "engagement", ID: input.EngagementID},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementRenameInput)
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		return s.renameProposal(ctx, ex, engagementID, input)
	}), usecases.WithRoute(apiRoute(http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/name", http.StatusNoContent, decodeEngagementRenameAPIRoute)), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/name", http.StatusOK, decodeEngagementRenameUIRoute)))
	if err != nil {
		return nil, err
	}
	assignee, err := usecases.Define(meta(
		"engagements_set_assignee_v1", "Assign engagement",
		"Assign one authorized engagement to a workspace member, or clear the assignee with an empty assigneeId.",
		"engagement.assignee.update", "Assign a different member or clear the assignee.",
		"engagements:read", "engagements:update",
	), func(ctx context.Context, ex usecases.Execution, input engagementAssigneeInput) (usecases.Reply[any], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
			}
			return usecases.Reply[any]{}, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		var assignee identity.UserID
		if input.AssigneeID != "" {
			parsed, parseErr := identity.ParseUserID(input.AssigneeID)
			if parseErr != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: assigneeId is invalid", usecases.ErrInvalidInput)
			}
			assignee = parsed
		}
		if err := s.SetAssignee(ctx, ex.Actor, ex.WorkspaceID, engagementID, assignee, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
			}
			return usecases.Reply[any]{}, engagementUseCaseError(err)
		}
		var data any = engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement assignee updated."}
		if ex.Surface == usecases.SurfacePrivateUI {
			data = engagementSavedResult{EngagementID: input.EngagementID, Saved: true}
		}
		return usecases.Reply[any]{
			Data:      data,
			Summary:   "Updated the engagement assignee.",
			Reference: &usecases.Reference{Type: "engagement", ID: input.EngagementID},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementAssigneeInput)
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		if input.AssigneeID != "" {
			if _, err := identity.ParseUserID(input.AssigneeID); err != nil {
				return nil, fmt.Errorf("%w: assigneeId is invalid", usecases.ErrInvalidInput)
			}
		}
		return s.assigneeProposal(ctx, ex, engagementID, input)
	}), usecases.WithRoute(apiRoute(http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/assignee", http.StatusNoContent, decodeEngagementAssigneeAPIRoute)), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/assignee", http.StatusOK, decodeEngagementAssigneeUIRoute)))
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{move, rename, assignee}, nil
}

func engagementUseCaseError(err error) error {
	switch {
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, ErrNotFound):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrInvalidName), errors.Is(err, ErrStaleStage):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func (s *Service) baseProposal(ctx context.Context, ex usecases.Execution, engagementID ID, targetSummary, consequences string, arguments any) (workspacetools.Proposal, Engagement, error) {
	engagement, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, engagementID)
	if err != nil {
		return workspacetools.Proposal{}, Engagement{}, engagementUseCaseError(err)
	}
	raw, err := json.Marshal(arguments)
	if err != nil {
		return workspacetools.Proposal{}, Engagement{}, err
	}
	precondition := fmt.Sprintf("%d|%s|%d|%s|%d", engagement.ID, engagement.Name, engagement.StageID, engagement.Notes, engagement.AssigneeID)
	sum := sha256.Sum256([]byte(precondition))
	return workspacetools.Proposal{
		TargetType: "engagement", TargetKey: int64(engagementID), TargetSummary: targetSummary,
		Consequences: consequences, PreconditionHash: hex.EncodeToString(sum[:]),
		PreconditionSummary: fmt.Sprintf("Reviewed engagement %q at stage %s.", engagement.Name, engagement.StageID.String()),
		Arguments:           raw,
	}, engagement, nil
}

func (s *Service) moveProposal(ctx context.Context, ex usecases.Execution, engagementID ID, stageID StageID, input engagementMoveInput) (workspacetools.Proposal, error) {
	proposal, engagement, err := s.baseProposal(ctx, ex, engagementID, "Move engagement", "Moves the engagement to another stage and records stage history.", input)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	proposal.TargetSummary = fmt.Sprintf("Move engagement %q", engagement.Name)
	proposal.Consequences = fmt.Sprintf("Changes the engagement stage from %s to %s and records stage history.", engagement.StageID.String(), stageID.String())
	return proposal, nil
}

func (s *Service) renameProposal(ctx context.Context, ex usecases.Execution, engagementID ID, input engagementRenameInput) (workspacetools.Proposal, error) {
	proposal, engagement, err := s.baseProposal(ctx, ex, engagementID, "Rename engagement", "Updates the engagement name. The prior name is replaced.", input)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	proposal.TargetSummary = fmt.Sprintf("Rename engagement %q to %q", engagement.Name, input.Name)
	return proposal, nil
}

func (s *Service) assigneeProposal(ctx context.Context, ex usecases.Execution, engagementID ID, input engagementAssigneeInput) (workspacetools.Proposal, error) {
	proposal, engagement, err := s.baseProposal(ctx, ex, engagementID, "Update engagement assignee", "Changes who is assigned to the engagement.", input)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	if input.AssigneeID == "" {
		proposal.TargetSummary = fmt.Sprintf("Clear assignee for engagement %q", engagement.Name)
	} else {
		proposal.TargetSummary = fmt.Sprintf("Assign engagement %q to %s", engagement.Name, input.AssigneeID)
	}
	return proposal, nil
}
