package engagement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type engagementCreateInput struct {
	Name     string `json:"name"`
	ClientID string `json:"clientId"`
	StageID  string `json:"stageId,omitempty"`
	Notes    string `json:"notes,omitempty"`
}

type engagementNotesInput struct {
	EngagementID string  `json:"engagementId"`
	Notes        string  `json:"notes"`
	Revision     *string `json:"revision,omitempty"`
}

type engagementBulkMoveItem struct {
	EngagementID string `json:"engagementId"`
	StageID      string `json:"stageId"`
}

type engagementStageCreateInput struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type engagementStageRenameInput struct {
	StageID string `json:"stageId"`
	Name    string `json:"name"`
}

type engagementStageArchiveInput struct {
	StageID string `json:"stageId"`
}

type engagementStageResult struct {
	StageID string `json:"stageId"`
	Name    string `json:"name,omitempty"`
}

func engagementActionMeta(id, title, description, auditAction, recovery string, permissions ...identity.Permission) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}
}

// ActionUseCases registers the remaining engagement and stage write actions on
// the shared use-case registry so API, MCP, and assistant calls share one
// permission, validation, proposal, and audit path.
func (s *Service) ActionUseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("engagement action use cases require the engagement service")
	}
	create, err := usecases.Define(
		engagementActionMeta(
			"engagements_create_v1", "Create engagement",
			"Create one engagement for an authorized client in an active open stage. When stageId is omitted, the first open stage is used.",
			"engagement.create", "Delete the created engagement if deletion is available, or rename and move it to reflect the intended state.",
			"engagements:create", "engagement_stages:read", "clients:read",
		),
		func(ctx context.Context, ex usecases.Execution, input engagementCreateInput) (usecases.Reply[any], error) {
			clientID, err := clients.ParseClientID(input.ClientID)
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
			}
			stageID := ParseStageID(input.StageID)
			if input.StageID != "" && stageID <= 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: stageId is invalid", usecases.ErrInvalidInput)
			}
			if (ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI) && stageID <= 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: stageId is required", usecases.ErrInvalidInput)
			}
			if stageID == 0 {
				stages, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
				if err != nil {
					return usecases.Reply[any]{}, engagementUseCaseError(err)
				}
				for _, stage := range stages {
					if stage.Kind == "open" && !stage.Archived {
						stageID = stage.ID
						break
					}
				}
				if stageID == 0 {
					return usecases.Reply[any]{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, ErrNoOpenStage)
				}
			}
			value, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, Input{
				Name: input.Name, ClientID: clientID, StageID: stageID, Notes: input.Notes,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
				}
				return usecases.Reply[any]{}, engagementUseCaseError(err)
			}
			if ex.Surface == usecases.SurfaceAPI {
				visible := value
				if value.ID != 0 {
					loaded, loadErr := s.Get(ctx, ex.Actor, ex.WorkspaceID, value.ID)
					if loadErr != nil {
						visible = Engagement{}
					} else {
						visible = loaded
					}
				}
				return usecases.Reply[any]{
					Data: engagementCreateAPIResult{Engagement: visible}, Summary: "Created engagement " + value.Name + ".",
					Reference: &usecases.Reference{Type: "engagement", ID: value.ID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				view := engagementCreateUIResult{Engagement: engagementCreateResultView{
					ID: value.ID.String(), Name: value.Name, ClientID: value.ClientID.String(),
					StageID: value.StageID.String(), Notes: value.Notes,
				}}
				return usecases.Reply[any]{
					Data: view, Summary: "Created engagement " + value.Name + ".",
					Reference: &usecases.Reference{Type: "engagement", ID: value.ID.String()},
				}, nil
			}
			return usecases.Reply[any]{
				Data:      engagementActionResult{EngagementID: value.ID.String(), Summary: "Engagement created."},
				Summary:   "Created engagement " + value.Name + ".",
				Reference: &usecases.Reference{Type: "engagement", ID: value.ID.String()},
			}, nil
		},
		usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			input := value.(engagementCreateInput)
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			return workspacetools.Proposal{
				TargetType: "engagement", TargetSummary: "Create engagement " + input.Name,
				Consequences:        "Creates one engagement record under the selected client and records creation audit.",
				PreconditionHash:    "create-engagement-v1",
				PreconditionSummary: "Client and stage are validated when the action executes.",
				Arguments:           raw,
			}, nil
		}),
		usecases.WithRoute(apiRoute(http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagements", http.StatusCreated, decodeEngagementCreateAPIRoute)),
		usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/new", http.StatusCreated, decodeEngagementCreateUIRoute)),
	)
	if err != nil {
		return nil, err
	}
	notes, err := usecases.Define(
		engagementActionMeta(
			"engagements_notes_set_v1", "Update engagement notes",
			"Replace the notes on one authorized engagement, optionally requiring the current notes revision.",
			"engagement.notes.update", "Replace the notes with the previous text; prior notes are not retained in app history.",
			"engagements:read", "engagements:update",
		),
		func(ctx context.Context, ex usecases.Execution, input engagementNotesInput) (usecases.Reply[any], error) {
			engagementID := ParseID(input.EngagementID)
			if engagementID <= 0 {
				if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
				}
				return usecases.Reply[any]{}, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
			}
			if ex.Surface == usecases.SurfacePrivateUI && input.Revision == nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: notes revision is required", usecases.ErrInvalidInput)
			}
			if err := s.SetNotes(ctx, ex.Actor, ex.WorkspaceID, engagementID, input.Notes, input.Revision, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				if ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
				}
				return usecases.Reply[any]{}, engagementUseCaseError(err)
			}
			data := any(engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement notes updated."})
			if ex.Surface == usecases.SurfacePrivateUI {
				data = engagementSavedResult{EngagementID: input.EngagementID, Saved: true}
			}
			return usecases.Reply[any]{
				Data:      data,
				Summary:   "Updated the engagement notes.",
				Reference: &usecases.Reference{Type: "engagement", ID: input.EngagementID},
			}, nil
		},
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(engagementNotesInput)
			engagementID := ParseID(input.EngagementID)
			if engagementID <= 0 {
				return nil, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
			}
			proposal, engagement, err := s.baseProposal(ctx, ex, engagementID, "Update engagement notes", "Replaces the engagement notes with the supplied text.", input)
			if err != nil {
				return nil, err
			}
			proposal.TargetSummary = fmt.Sprintf("Update notes for engagement %q", engagement.Name)
			return proposal, nil
		}),
		usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/notes", http.StatusOK, decodeEngagementNotesUIRoute)),
	)
	if err != nil {
		return nil, err
	}
	bulk, err := usecases.Define(
		func() usecases.Meta {
			meta := engagementActionMeta(
				"engagements_bulk_move_v1", "Move engagements in bulk",
				"Move up to 100 authorized engagements to selected open stages. Each item is validated and reported independently.",
				"engagement.bulk_move", "Move each engagement back to the stage named in the item's recorded previous state.",
				"engagements:read", "engagements:update", "engagement_stages:read",
			)
			meta.Idempotent = false
			meta.Batch = &usecases.BatchSpec{Action: "engagements_move_v1", MaxItems: 100, Mode: usecases.BatchModePartial, Deduplicate: true}
			meta.SupportedSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP}
			meta.DefaultSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP}
			return meta
		}(),
		func(ctx context.Context, ex usecases.Execution, input usecases.BatchInput[engagementBulkMoveItem]) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfacePrivateUI {
				ids := make([]ID, 0, len(input.Items))
				seen := map[ID]bool{}
				var stageID StageID
				for _, item := range input.Items {
					engagementID := ParseID(item.EngagementID)
					parsedStage := ParseStageID(item.StageID)
					if engagementID <= 0 || parsedStage <= 0 {
						return usecases.Reply[any]{}, fmt.Errorf("%w: engagementId and stageId are required", usecases.ErrInvalidInput)
					}
					if stageID == 0 {
						stageID = parsedStage
					} else if stageID != parsedStage {
						return usecases.Reply[any]{}, fmt.Errorf("%w: bulk move requires one stage", usecases.ErrInvalidInput)
					}
					if !seen[engagementID] {
						seen[engagementID] = true
						ids = append(ids, engagementID)
					}
				}
				if len(ids) == 0 {
					return usecases.Reply[any]{}, fmt.Errorf("%w: engagementIds are required", usecases.ErrInvalidInput)
				}
				if err := s.MoveMany(ctx, ex.Actor, ex.WorkspaceID, ids, stageID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
				}
				return usecases.Reply[any]{
					Data:    engagementBulkMoveUIResult{Moved: len(ids), StageID: stageID.String()},
					Summary: fmt.Sprintf("Moved %d engagement(s).", len(ids)),
				}, nil
			}
			reply := usecases.BatchReply[engagementActionResult]{Mode: usecases.BatchModePartial, Items: make([]usecases.BatchItem[engagementActionResult], 0, len(input.Items))}
			for index, item := range input.Items {
				engagementID := ParseID(item.EngagementID)
				stageID := ParseStageID(item.StageID)
				if engagementID <= 0 || stageID <= 0 {
					reply.Items = append(reply.Items, usecases.BatchItem[engagementActionResult]{Index: index, Status: "failed", Code: "invalid_input", Error: "engagementId and stageId are required"})
					continue
				}
				if err := s.Move(ctx, ex.Actor, ex.WorkspaceID, engagementID, stageID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					code, status := "failed", "failed"
					switch {
					case errors.Is(err, identity.ErrForbidden):
						code, status = "forbidden", "skipped"
					case errors.Is(err, ErrNotFound):
						code, status = "not_found", "skipped"
					case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrInvalidStage), errors.Is(err, ErrStaleStage):
						code, status = "invalid_input", "failed"
					}
					reply.Items = append(reply.Items, usecases.BatchItem[engagementActionResult]{Index: index, Status: status, Code: code, Error: err.Error()})
					continue
				}
				result := usecases.Reply[engagementActionResult]{
					Data:      engagementActionResult{EngagementID: item.EngagementID, Summary: "Engagement moved."},
					Summary:   "Moved engagement to the selected stage.",
					Reference: &usecases.Reference{Type: "engagement", ID: item.EngagementID},
				}
				reply.Items = append(reply.Items, usecases.BatchItem[engagementActionResult]{Index: index, Status: "moved", Result: &result})
			}
			return usecases.Reply[any]{
				Data: reply, Summary: fmt.Sprintf("Processed %d item(s).", len(reply.Items)),
			}, nil
		},
		usecases.WithRoute(apiRoute(http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagements/bulk-move", http.StatusOK, usecases.DefaultJSONRoute)),
		usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/bulk-move", http.StatusOK, decodeEngagementBulkMoveUIRoute)),
	)
	if err != nil {
		return nil, err
	}
	stageCreate, err := usecases.Define(
		engagementActionMeta(
			"engagement_stages_create_v1", "Create engagement stage",
			"Create an engagement stage with a name and kind (open, won, or lost).",
			"engagement_stage.create", "Archive the newly created stage if it has no engagements; otherwise move engagements first.",
			"engagement_stages:create",
		),
		func(ctx context.Context, ex usecases.Execution, input engagementStageCreateInput) (usecases.Reply[any], error) {
			value, err := s.CreateStage(ctx, ex.Actor, ex.WorkspaceID, StageInput{Name: input.Name, Kind: input.Kind}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
				}
				return usecases.Reply[any]{}, engagementUseCaseError(err)
			}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{
					Data: engagementStageCreateAPIResult{Stage: value}, Summary: "Created engagement stage " + value.Name + ".",
					Reference: &usecases.Reference{Type: "engagement_stage", ID: value.ID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      engagementStageSavedResult{Stage: stageViewPointerOf(value), Saved: true},
					Summary:   "Created engagement stage " + value.Name + ".",
					Reference: &usecases.Reference{Type: "engagement_stage", ID: value.ID.String()},
				}, nil
			}
			return usecases.Reply[any]{
				Data:      engagementStageResult{StageID: value.ID.String(), Name: value.Name},
				Summary:   "Created engagement stage " + value.Name + ".",
				Reference: &usecases.Reference{Type: "engagement_stage", ID: value.ID.String()},
			}, nil
		},
		usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			input := value.(engagementStageCreateInput)
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			return workspacetools.Proposal{
				TargetType: "engagement_stage", TargetSummary: "Create engagement stage " + input.Name,
				Consequences:        "Adds one stage to the workspace engagement board.",
				PreconditionHash:    "create-engagement-stage-v1",
				PreconditionSummary: "No existing stage precondition.",
				Arguments:           raw,
			}, nil
		}),
		usecases.WithRoute(apiRoute(http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagement-stages", http.StatusCreated, decodeStageCreateAPIRoute)),
		usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages", http.StatusCreated, decodeStageCreateUIRoute)),
	)
	if err != nil {
		return nil, err
	}
	stageRename, err := usecases.Define(
		engagementActionMeta(
			"engagement_stages_rename_v1", "Rename engagement stage",
			"Rename one authorized engagement stage.",
			"engagement_stage.rename", "Rename the stage again; the previous name is not retained in app history.",
			"engagement_stages:update",
		),
		func(ctx context.Context, ex usecases.Execution, input engagementStageRenameInput) (usecases.Reply[any], error) {
			stageID := ParseStageID(input.StageID)
			if stageID <= 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: stageId is required", usecases.ErrInvalidInput)
			}
			value, err := s.RenameStage(ctx, ex.Actor, ex.WorkspaceID, stageID, input.Name, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
				}
				return usecases.Reply[any]{}, engagementUseCaseError(err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      engagementStageSavedResult{Stage: stageViewPointerOf(value), Saved: true},
					Summary:   "Renamed engagement stage to " + value.Name + ".",
					Reference: &usecases.Reference{Type: "engagement_stage", ID: value.ID.String()},
				}, nil
			}
			return usecases.Reply[any]{
				Data:      engagementStageResult{StageID: value.ID.String(), Name: value.Name},
				Summary:   "Renamed engagement stage to " + value.Name + ".",
				Reference: &usecases.Reference{Type: "engagement_stage", ID: value.ID.String()},
			}, nil
		},
		usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			input := value.(engagementStageRenameInput)
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			stageID := ParseStageID(input.StageID)
			return workspacetools.Proposal{
				TargetType: "engagement_stage", TargetKey: int64(stageID),
				TargetSummary:       "Rename engagement stage " + input.StageID,
				Consequences:        "Replaces the stage name used across the board and settings.",
				PreconditionHash:    "rename-engagement-stage-v1:" + input.StageID + ":" + input.Name,
				PreconditionSummary: "Name is validated when the action executes.",
				Arguments:           raw,
			}, nil
		}),
		usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/rename", http.StatusOK, decodeStageRenameUIRoute)),
	)
	if err != nil {
		return nil, err
	}
	stageArchive, err := usecases.Define(
		engagementActionMeta(
			"engagement_stages_archive_v1", "Archive engagement stage",
			"Archive one authorized engagement stage that has no active engagements.",
			"engagement_stage.archive", "Create or restore an equivalent stage; archived stages cannot be reopened from the app.",
			"engagement_stages:archive",
		),
		func(ctx context.Context, ex usecases.Execution, input engagementStageArchiveInput) (usecases.Reply[any], error) {
			stageID := ParseStageID(input.StageID)
			if stageID <= 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: stageId is required", usecases.ErrInvalidInput)
			}
			if err := s.ArchiveStage(ctx, ex.Actor, ex.WorkspaceID, stageID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
				}
				return usecases.Reply[any]{}, engagementUseCaseError(err)
			}
			data := any(engagementStageResult{StageID: input.StageID})
			if ex.Surface == usecases.SurfacePrivateUI {
				data = engagementStageSavedResult{Saved: true}
			}
			return usecases.Reply[any]{
				Data:      data,
				Summary:   "Archived engagement stage.",
				Reference: &usecases.Reference{Type: "engagement_stage", ID: input.StageID},
			}, nil
		},
		usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			input := value.(engagementStageArchiveInput)
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			stageID := ParseStageID(input.StageID)
			return workspacetools.Proposal{
				TargetType: "engagement_stage", TargetKey: int64(stageID),
				TargetSummary:       "Archive engagement stage " + input.StageID,
				Consequences:        "Archiving removes the stage from active board choices and cannot be undone from the app.",
				PreconditionHash:    "archive-engagement-stage-v1:" + input.StageID,
				PreconditionSummary: "The stage must be empty and valid when the action executes.",
				Arguments:           raw,
			}, nil
		}),
		usecases.WithRoute(apiRoute(http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagement-stages/{stageId}/archive", http.StatusNoContent, decodeStageArchiveAPIRoute)),
		usecases.WithRoute(uiRoute(http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/archive", http.StatusOK, decodeStageArchiveUIRoute)),
	)
	if err != nil {
		return nil, err
	}
	contracts, err := s.contractActionUseCases()
	if err != nil {
		return nil, err
	}
	return append([]*usecases.Descriptor{create, notes, bulk, stageCreate, stageRename, stageArchive}, contracts...), nil
}
