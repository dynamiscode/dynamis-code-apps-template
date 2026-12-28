package engagement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func contractRouteMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, surfaces []usecases.Surface, permissions ...identity.Permission) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: usecases.OrdinaryAction(),
		AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
	}
}

func contractProposal(targetType string, targetKey int64, summary, consequences, precondition string, arguments any) (workspacetools.Proposal, error) {
	raw, err := json.Marshal(arguments)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: targetType, TargetKey: targetKey, TargetSummary: summary,
		Consequences: consequences, PreconditionHash: precondition,
		PreconditionSummary: summary, Arguments: raw,
	}, nil
}

func (s *Service) contractReadUseCases() ([]*usecases.Descriptor, error) {
	privateUI := []usecases.Surface{usecases.SurfacePrivateUI}
	api := []usecases.Surface{usecases.SurfaceAPI}
	desc := make([]*usecases.Descriptor, 0, 4)

	recovery, err := usecases.Define(contractRouteMeta(
		"engagements_due_recovery_get", "Read due-action recovery",
		"Read the active next action and version for one authorized engagement before completing, rescheduling, or reopening it.",
		"", "", usecases.RiskRead, privateUI, "engagements:read",
	), func(ctx context.Context, ex usecases.Execution, input engagementGetInput) (usecases.Reply[engagementDueRecoveryResult], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return usecases.Reply[engagementDueRecoveryResult]{}, engagementContractError(ex.Surface, ErrNotFound)
		}
		item, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, engagementID)
		if err != nil {
			return usecases.Reply[engagementDueRecoveryResult]{}, engagementContractError(ex.Surface, err)
		}
		if err := s.AuthorizeClientEngagementUpdate(ctx, ex.Actor, ex.WorkspaceID, item.ClientID, item.ID); err != nil {
			return usecases.Reply[engagementDueRecoveryResult]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[engagementDueRecoveryResult]{
			Data: engagementDueRecoveryResult{
				EngagementID: item.ID.String(), Name: item.Name,
				ActionText: item.NextAction.Text, DueDate: item.NextAction.DueDate, Version: item.NextAction.Version,
			},
			Summary:   "Read the next action for engagement " + item.Name + ".",
			Reference: &usecases.Reference{Type: "engagement", ID: item.ID.String()},
		}, nil
	}, usecases.WithRoute(uiRoute(http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/actions/{engagementId}/recovery", http.StatusOK, decodeDueRecoveryUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, recovery)

	stageCount, err := usecases.Define(contractRouteMeta(
		"engagement_stages_count_get", "Count stage engagements",
		"Return the number of engagements currently in an active stage for kind-change confirmation.",
		"", "", usecases.RiskRead, api, "engagement_stages:read",
	), func(ctx context.Context, ex usecases.Execution, input engagementStageCountInput) (usecases.Reply[engagementStageCountResult], error) {
		stageID := ParseStageID(input.StageID)
		if stageID <= 0 {
			return usecases.Reply[engagementStageCountResult]{}, fmt.Errorf("%w: stageId is required", usecases.ErrInvalidInput)
		}
		count, err := s.StageEngagementCount(ctx, ex.Actor, ex.WorkspaceID, stageID)
		if err != nil {
			return usecases.Reply[engagementStageCountResult]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[engagementStageCountResult]{
			Data: engagementStageCountResult{Count: count},
		}, nil
	}, usecases.WithRoute(apiRoute(http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagement-stages/{stageId}/engagement-count", http.StatusOK, decodeStageCountAPIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, stageCount)

	labelGet, err := usecases.Define(contractRouteMeta(
		"engagement_label_get", "Read engagement label",
		"Read the workspace work-item label.",
		"", "", usecases.RiskRead, api, identity.WorkspaceRead,
	), func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[engagementLabelResult], error) {
		label, err := s.Label(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[engagementLabelResult]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[engagementLabelResult]{Data: engagementLabelResult{Label: label}}, nil
	}, usecases.WithRoute(apiRoute(http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagement-label", http.StatusOK, decodeEmptyRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, labelGet)

	board, err := usecases.Define(contractRouteMeta(
		"engagement_board_get", "Read engagement board",
		"Read the workspace engagement board columns and move targets for one stage kind.",
		"", "", usecases.RiskRead, privateUI, "engagements:read",
	), func(ctx context.Context, ex usecases.Execution, input engagementBoardInput) (usecases.Reply[engagementBoardUIView], error) {
		view, err := s.engagementBoardUIView(ctx, ex, input)
		if err != nil {
			return usecases.Reply[engagementBoardUIView]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[engagementBoardUIView]{
			Data:    view,
			Summary: fmt.Sprintf("Listed %d board column(s).", len(view.Columns)),
		}, nil
	}, usecases.WithRoute(uiRoute(http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/board", http.StatusOK, decodeBoardGetUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, board)
	return desc, nil
}

func (s *Service) contractActionUseCases() ([]*usecases.Descriptor, error) {
	apiAndUI := []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI}
	privateUI := []usecases.Surface{usecases.SurfacePrivateUI}
	api := []usecases.Surface{usecases.SurfaceAPI}
	desc := make([]*usecases.Descriptor, 0, 9)

	nextAction, err := usecases.Define(contractRouteMeta(
		"engagements_set_next_action", "Set engagement next action",
		"Replace or clear the next action on one authorized engagement.",
		"engagement.next_action.update", "Set the previous action text, due date, and owner again.", usecases.RiskWrite, apiAndUI, "engagements:update",
	), func(ctx context.Context, ex usecases.Execution, input engagementNextActionUseCaseInput) (usecases.Reply[any], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
		}
		var owner identity.UserID
		if input.OwnerID != "" {
			parsed, err := identity.ParseUserID(input.OwnerID)
			if err != nil || parsed == 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: ownerId is invalid", usecases.ErrInvalidInput)
			}
			owner = parsed
		}
		action := NextAction{Text: input.Text, DueDate: input.DueDate, OwnerID: owner}
		if input.Clear {
			action = NextAction{}
		}
		var err error
		audit := identity.AuditContext{RequestID: ex.RequestID}
		if input.Version != nil {
			err = s.SetNextActionIfVersion(ctx, ex.Actor, ex.WorkspaceID, engagementID, action, *input.Version, audit)
		} else {
			err = s.SetNextAction(ctx, ex.Actor, ex.WorkspaceID, engagementID, action, audit)
		}
		if err != nil {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
		}
		var data any = engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement next action updated."}
		if ex.Surface == usecases.SurfacePrivateUI {
			data = engagementSavedResult{EngagementID: input.EngagementID, Saved: true}
		}
		return usecases.Reply[any]{
			Data: data, Summary: "Updated the engagement next action.",
			Reference: &usecases.Reference{Type: "engagement", ID: input.EngagementID},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementNextActionUseCaseInput)
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		proposal, _, err := s.baseProposal(ctx, ex, engagementID, "Update engagement next action", "Replaces or clears the engagement's active next action.", input)
		return proposal, err
	}), usecases.WithRoute(apiRoute(http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/next-action", http.StatusNoContent, decodeSetNextActionAPIRoute)), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/next-action", http.StatusOK, decodeSetNextActionUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, nextAction)

	quote, err := usecases.Define(contractRouteMeta(
		"engagements_set_quote", "Set engagement quote",
		"Replace the quote status, amount, and sent date on one authorized engagement.",
		"engagement.quote.update", "Set the previous quote status, amount, and date again.", usecases.RiskWrite, apiAndUI, "engagements:update",
	), func(ctx context.Context, ex usecases.Execution, input engagementQuoteUseCaseInput) (usecases.Reply[any], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
		}
		err := s.SetQuote(ctx, ex.Actor, ex.WorkspaceID, engagementID, Quote{
			Status: input.Status, Amount: input.Amount, DateSent: input.DateSent,
		}, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
		}
		var data any = engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement quote updated."}
		if ex.Surface == usecases.SurfacePrivateUI {
			data = engagementSavedResult{EngagementID: input.EngagementID, Saved: true}
		}
		return usecases.Reply[any]{
			Data: data, Summary: "Updated the engagement quote.",
			Reference: &usecases.Reference{Type: "engagement", ID: input.EngagementID},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementQuoteUseCaseInput)
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		proposal, _, err := s.baseProposal(ctx, ex, engagementID, "Update engagement quote", "Replaces the engagement's quote status, amount, and sent date.", input)
		return proposal, err
	}), usecases.WithRoute(apiRoute(http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/quote", http.StatusNoContent, decodeSetQuoteAPIRoute)), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/quote", http.StatusOK, decodeSetQuoteUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, quote)

	agreement, err := usecases.Define(contractRouteMeta(
		"engagements_set_agreement", "Set engagement agreement",
		"Record or clear the agreement flag and linked file on one authorized engagement.",
		"engagement.agreement.update", "Set the previous agreement flag and file again.", usecases.RiskWrite, apiAndUI, "engagements:update",
	), func(ctx context.Context, ex usecases.Execution, input engagementAgreementUseCaseInput) (usecases.Reply[any], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
		}
		err := s.SetAgreement(ctx, ex.Actor, ex.WorkspaceID, engagementID, Agreement{
			Recorded: input.Recorded, FileID: input.FileID,
		}, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
		}
		var data any = engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement agreement updated."}
		if ex.Surface == usecases.SurfacePrivateUI {
			data = engagementSavedResult{EngagementID: input.EngagementID, Saved: true}
		}
		return usecases.Reply[any]{
			Data: data, Summary: "Updated the engagement agreement.",
			Reference: &usecases.Reference{Type: "engagement", ID: input.EngagementID},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementAgreementUseCaseInput)
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		proposal, _, err := s.baseProposal(ctx, ex, engagementID, "Update engagement agreement", "Changes the engagement's agreement flag and linked file.", input)
		return proposal, err
	}), usecases.WithRoute(apiRoute(http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/agreement", http.StatusNoContent, decodeSetAgreementAPIRoute)), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/agreement", http.StatusOK, decodeSetAgreementUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, agreement)

	dueAction, err := usecases.Define(contractRouteMeta(
		"engagements_due_action", "Apply due action",
		"Complete, reschedule, or reopen the active next action on one authorized engagement.",
		"engagement.next_action.update", "Complete, reschedule, or reopen the action again using its new version.", usecases.RiskWrite, privateUI, "engagements:update",
	), func(ctx context.Context, ex usecases.Execution, input engagementDueActionInput) (usecases.Reply[engagementDueActionSavedResult], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 || input.Version < 1 {
			return usecases.Reply[engagementDueActionSavedResult]{}, fmt.Errorf("%w: engagementId and version are required", usecases.ErrInvalidInput)
		}
		audit := identity.AuditContext{RequestID: ex.RequestID}
		var err error
		switch input.Operation {
		case "complete":
			err = s.CompleteNextAction(ctx, ex.Actor, ex.WorkspaceID, engagementID, input.Version, audit)
		case "reschedule":
			if input.DueDate == nil {
				return usecases.Reply[engagementDueActionSavedResult]{}, fmt.Errorf("%w: dueDate is required", usecases.ErrInvalidInput)
			}
			err = s.RescheduleNextAction(ctx, ex.Actor, ex.WorkspaceID, engagementID, input.Version, *input.DueDate, audit)
		case "reopen":
			if input.HistoryID < 1 {
				return usecases.Reply[engagementDueActionSavedResult]{}, fmt.Errorf("%w: historyId is required", usecases.ErrInvalidInput)
			}
			err = s.ReopenNextAction(ctx, ex.Actor, ex.WorkspaceID, engagementID, input.HistoryID, input.Version, audit)
		default:
			return usecases.Reply[engagementDueActionSavedResult]{}, fmt.Errorf("%w: operation is invalid", usecases.ErrNotExposed)
		}
		if err != nil {
			return usecases.Reply[engagementDueActionSavedResult]{}, engagementDueActionError(ex.Surface, err)
		}
		return usecases.Reply[engagementDueActionSavedResult]{
			Data:      engagementDueActionSavedResult{EngagementID: engagementID.String(), Operation: input.Operation, Saved: true},
			Summary:   "Updated the engagement due action.",
			Reference: &usecases.Reference{Type: "engagement", ID: engagementID.String()},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementDueActionInput)
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		proposal, _, err := s.baseProposal(ctx, ex, engagementID, "Apply due action", "Completes, reschedules, or reopens the engagement's active next action.", input)
		return proposal, err
	}), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/actions/{operation}", http.StatusOK, decodeDueActionUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, dueAction)

	stageBatch, err := usecases.Define(contractRouteMeta(
		"engagement_stages_batch_create", "Create engagement stage configuration",
		"Create the initial active engagement stage list atomically.",
		"engagement_stage.create", "Archive the created stages if they have no engagements.", usecases.RiskWrite, privateUI, "engagement_stages:create",
	), func(ctx context.Context, ex usecases.Execution, input engagementStageBatchCreateInput) (usecases.Reply[engagementStageBatchResult], error) {
		stages, err := s.CreateStageConfiguration(ctx, ex.Actor, ex.WorkspaceID, input.Stages, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			return usecases.Reply[engagementStageBatchResult]{}, engagementStageReorderError(ex.Surface, err)
		}
		views := make([]stageView, 0, len(stages))
		for _, stage := range stages {
			views = append(views, stageViewOf(stage))
		}
		return usecases.Reply[engagementStageBatchResult]{
			Data:    engagementStageBatchResult{Saved: true, Stages: views},
			Summary: fmt.Sprintf("Created %d engagement stage(s).", len(views)),
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(engagementStageBatchCreateInput)
		return contractProposal("engagement_stage", 0, "Create engagement stage configuration",
			"Adds the initial active engagement stage list.", "create-engagement-stage-configuration-v1", input)
	}), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/batch", http.StatusOK, decodeStageBatchCreateUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, stageBatch)

	stageReorder, err := usecases.Define(contractRouteMeta(
		"engagement_stages_reorder", "Reorder engagement stages",
		"Move one active engagement stage using the complete ordered snapshot; kind changes require confirmation and the current engagement count.",
		"engagement_stage.reorder", "Move the stage back to its previous position and kind.", usecases.RiskWrite, apiAndUI, "engagement_stages:update",
	), func(ctx context.Context, ex usecases.Execution, input engagementStageReorderInput) (usecases.Reply[any], error) {
		movedID := ParseStageID(input.MovedID)
		if movedID <= 0 || len(input.Snapshot) == 0 || len(input.IDs) == 0 {
			return usecases.Reply[any]{}, fmt.Errorf("%w: stage move requires a snapshot", usecases.ErrInvalidInput)
		}
		snapshot := make([]Stage, len(input.Snapshot))
		for i, entry := range input.Snapshot {
			snapshot[i] = Stage{ID: ParseStageID(entry.ID), Name: entry.Name, Kind: entry.Kind, Archived: entry.Archived}
		}
		ids := make([]StageID, len(input.IDs))
		for i, raw := range input.IDs {
			ids[i] = ParseStageID(raw)
		}
		audit := identity.AuditContext{RequestID: ex.RequestID}
		if ex.Surface == usecases.SurfacePrivateUI {
			var moved Stage
			for _, stage := range snapshot {
				if stage.ID == movedID {
					moved = stage
					break
				}
			}
			if moved.ID == 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: stage move is invalid", usecases.ErrInvalidInput)
			}
			count := 0
			if input.Confirmed {
				count = input.ExpectedCount
			}
			if moved.Kind != input.NewKind && !input.Confirmed {
				current, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
				if err != nil {
					return usecases.Reply[any]{}, engagementStageReorderError(ex.Surface, err)
				}
				currentBytes, err := json.Marshal(current)
				if err != nil {
					return usecases.Reply[any]{}, err
				}
				if string(currentBytes) != input.SnapshotRaw {
					return usecases.Reply[any]{}, engagementStageReorderError(ex.Surface, fmt.Errorf("%w: stage snapshot is stale", ErrStaleStages))
				}
				currentCount, err := s.StageEngagementCount(ctx, ex.Actor, ex.WorkspaceID, movedID)
				if err != nil {
					return usecases.Reply[any]{}, engagementStageReorderError(ex.Surface, err)
				}
				return usecases.Reply[any]{
					Data: engagementStageReorderResult{
						Saved: false, ConfirmationRequired: true, Stage: stageViewPointerOf(moved),
						NewKind: input.NewKind, Count: currentCount, BeforeID: input.BeforeID,
					},
					Summary: "Stage kind change requires confirmation.",
				}, nil
			}
			if err := s.MoveStages(ctx, ex.Actor, ex.WorkspaceID, snapshot, ids, movedID, input.NewKind, count, input.Confirmed, audit); err != nil {
				return usecases.Reply[any]{}, engagementStageReorderError(ex.Surface, err)
			}
			return usecases.Reply[any]{
				Data: engagementStageReorderResult{
					Saved: true, ConfirmationRequired: false, Stage: stageViewPointerOf(moved),
					NewKind: input.NewKind, Count: count, BeforeID: input.BeforeID,
				},
				Summary:   "Reordered engagement stages.",
				Reference: &usecases.Reference{Type: "engagement_stage", ID: movedID.String()},
			}, nil
		}
		if err := s.MoveStages(ctx, ex.Actor, ex.WorkspaceID, snapshot, ids, movedID, input.NewKind, input.ExpectedCount, input.Confirmed, audit); err != nil {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[any]{
			Summary:   "Reordered engagement stages.",
			Reference: &usecases.Reference{Type: "engagement_stage", ID: movedID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(engagementStageReorderInput)
		stageID := ParseStageID(input.MovedID)
		precondition := input.SnapshotRaw
		if precondition == "" {
			raw, _ := json.Marshal(input.Snapshot)
			precondition = string(raw)
		}
		return contractProposal("engagement_stage", int64(stageID), "Reorder engagement stages",
			"Moves one engagement stage and can change its kind after confirmation.", precondition, input)
	}), usecases.WithRoute(apiRoute(http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagement-stages/reorder", http.StatusNoContent, decodeStageReorderAPIRoute)), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/reorder", http.StatusOK, decodeStageReorderUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, stageReorder)

	stageLabel, err := usecases.Define(contractRouteMeta(
		"engagement_stages_label_set", "Set work-item label",
		"Set or reset the workspace work-item singular label.",
		"engagement_label.update", "Set the previous label again.", usecases.RiskWrite, privateUI, identity.WorkspaceUpdate,
	), func(ctx context.Context, ex usecases.Execution, input engagementStageLabelSetInput) (usecases.Reply[engagementStageLabelResult], error) {
		if err := s.SetLabel(ctx, ex.Actor, ex.WorkspaceID, input.Label, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
			return usecases.Reply[engagementStageLabelResult]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[engagementStageLabelResult]{
			Data: engagementStageLabelResult{Saved: true, Label: strings.TrimSpace(input.Label)},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(engagementStageLabelSetInput)
		return contractProposal("workspace", 0, "Set work-item label", "Changes the workspace work-item label.", "engagement-label:"+input.Label, input)
	}), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/label", http.StatusOK, decodeStageLabelSetUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, stageLabel)

	labelSet, err := usecases.Define(contractRouteMeta(
		"engagement_label_set", "Set engagement label",
		"Set or reset the workspace work-item label.",
		"engagement_label.update", "Set the previous label again.", usecases.RiskWrite, api, identity.WorkspaceUpdate,
	), func(ctx context.Context, ex usecases.Execution, input engagementLabelSetInput) (usecases.Reply[any], error) {
		if err := s.SetLabel(ctx, ex.Actor, ex.WorkspaceID, input.Label, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
			return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[any]{Summary: "Updated the engagement label."}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(engagementLabelSetInput)
		return contractProposal("workspace", 0, "Set engagement label", "Changes the workspace engagement label.", "engagement-label:"+input.Label, input)
	}), usecases.WithRoute(apiRoute(http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagement-label", http.StatusNoContent, decodeLabelSetAPIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, labelSet)

	boardMove, err := usecases.Define(contractRouteMeta(
		"engagement_board_move", "Move engagement board item",
		"Move one authorized engagement to another active stage from the board.",
		"engagement.move", "Move the engagement back to its previous stage; stage history records both moves.", usecases.RiskWrite, privateUI,
		"engagements:read", "engagements:update", "engagement_stages:read",
	), func(ctx context.Context, ex usecases.Execution, input engagementBoardMoveInput) (usecases.Reply[engagementBoardMoveResult], error) {
		engagementID := ParseID(input.EngagementID)
		stageID := ParseStageID(input.StageID)
		if engagementID <= 0 || stageID <= 0 {
			return usecases.Reply[engagementBoardMoveResult]{}, fmt.Errorf("%w: engagementId and stageId are required", usecases.ErrInvalidInput)
		}
		current, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, engagementID)
		if err != nil {
			return usecases.Reply[engagementBoardMoveResult]{}, engagementContractError(ex.Surface, err)
		}
		expected := current.StageID
		if input.ExpectedStageID != "" {
			expected = ParseStageID(input.ExpectedStageID)
		}
		err = s.MoveIfStage(ctx, ex.Actor, ex.WorkspaceID, engagementID, stageID, expected, identity.AuditContext{RequestID: ex.RequestID})
		if errors.Is(err, ErrStaleStage) {
			return usecases.Reply[engagementBoardMoveResult]{}, engagementStageProblem{status: http.StatusConflict, code: "engagement-board-stale", detail: "This engagement has already moved. Review the current board and try again.", cause: err}
		}
		if err != nil {
			return usecases.Reply[engagementBoardMoveResult]{}, engagementContractError(ex.Surface, err)
		}
		return usecases.Reply[engagementBoardMoveResult]{
			Data:      engagementBoardMoveResult{EngagementID: engagementID.String(), StageID: stageID.String(), Saved: true},
			Summary:   "Moved the engagement board item.",
			Reference: &usecases.Reference{Type: "engagement", ID: engagementID.String()},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(engagementBoardMoveInput)
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		proposal, _, err := s.baseProposal(ctx, ex, engagementID, "Move engagement board item", "Moves the engagement to another active stage.", input)
		return proposal, err
	}), usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/board/move", http.StatusOK, decodeBoardMoveUIRoute)))
	if err != nil {
		return nil, err
	}
	desc = append(desc, boardMove)
	return desc, nil
}
