package engagement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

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
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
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
		func(ctx context.Context, ex usecases.Execution, input engagementCreateInput) (usecases.Reply[engagementActionResult], error) {
			clientID, err := clients.ParseClientID(input.ClientID)
			if err != nil {
				return usecases.Reply[engagementActionResult]{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
			}
			stageID := ParseStageID(input.StageID)
			if input.StageID != "" && stageID <= 0 {
				return usecases.Reply[engagementActionResult]{}, fmt.Errorf("%w: stageId is invalid", usecases.ErrInvalidInput)
			}
			if stageID == 0 {
				stages, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
				if err != nil {
					return usecases.Reply[engagementActionResult]{}, engagementUseCaseError(err)
				}
				for _, stage := range stages {
					if stage.Kind == "open" && !stage.Archived {
						stageID = stage.ID
						break
					}
				}
				if stageID == 0 {
					return usecases.Reply[engagementActionResult]{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, ErrNoOpenStage)
				}
			}
			value, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, Input{
				Name: input.Name, ClientID: clientID, StageID: stageID, Notes: input.Notes,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[engagementActionResult]{}, engagementUseCaseError(err)
			}
			return usecases.Reply[engagementActionResult]{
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
		func(ctx context.Context, ex usecases.Execution, input engagementNotesInput) (usecases.Reply[engagementActionResult], error) {
			engagementID := ParseID(input.EngagementID)
			if engagementID <= 0 {
				return usecases.Reply[engagementActionResult]{}, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
			}
			if err := s.SetNotes(ctx, ex.Actor, ex.WorkspaceID, engagementID, input.Notes, input.Revision, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[engagementActionResult]{}, engagementUseCaseError(err)
			}
			return usecases.Reply[engagementActionResult]{
				Data:      engagementActionResult{EngagementID: input.EngagementID, Summary: "Engagement notes updated."},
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
	)
	if err != nil {
		return nil, err
	}
	bulk, err := usecases.DefineBatch(
		func() usecases.Meta {
			meta := engagementActionMeta(
				"engagements_bulk_move_v1", "Move engagements in bulk",
				"Move up to 100 authorized engagements to selected open stages. Each item is validated and reported independently.",
				"engagement.bulk_move", "Move each engagement back to the stage named in the item's recorded previous state.",
				"engagements:read", "engagements:update", "engagement_stages:read",
			)
			meta.Idempotent = false
			meta.Batch = &usecases.BatchSpec{Action: "engagements_move_v1", MaxItems: 100, Mode: usecases.BatchModePartial, Deduplicate: true}
			return meta
		}(),
		func(ctx context.Context, ex usecases.Execution, input usecases.BatchInput[engagementBulkMoveItem]) (usecases.BatchReply[engagementActionResult], error) {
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
			return reply, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "POST",
			Path:          "/api/v1/workspaces/{workspaceId}/engagements/bulk-move",
			SuccessStatus: 200, DecodeRequest: usecases.DefaultJSONRoute,
		}),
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
		func(ctx context.Context, ex usecases.Execution, input engagementStageCreateInput) (usecases.Reply[engagementStageResult], error) {
			value, err := s.CreateStage(ctx, ex.Actor, ex.WorkspaceID, StageInput{Name: input.Name, Kind: input.Kind}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[engagementStageResult]{}, engagementUseCaseError(err)
			}
			return usecases.Reply[engagementStageResult]{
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
		func(ctx context.Context, ex usecases.Execution, input engagementStageRenameInput) (usecases.Reply[engagementStageResult], error) {
			stageID := ParseStageID(input.StageID)
			if stageID <= 0 {
				return usecases.Reply[engagementStageResult]{}, fmt.Errorf("%w: stageId is required", usecases.ErrInvalidInput)
			}
			value, err := s.RenameStage(ctx, ex.Actor, ex.WorkspaceID, stageID, input.Name, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[engagementStageResult]{}, engagementUseCaseError(err)
			}
			return usecases.Reply[engagementStageResult]{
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
		func(ctx context.Context, ex usecases.Execution, input engagementStageArchiveInput) (usecases.Reply[engagementStageResult], error) {
			stageID := ParseStageID(input.StageID)
			if stageID <= 0 {
				return usecases.Reply[engagementStageResult]{}, fmt.Errorf("%w: stageId is required", usecases.ErrInvalidInput)
			}
			if err := s.ArchiveStage(ctx, ex.Actor, ex.WorkspaceID, stageID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[engagementStageResult]{}, engagementUseCaseError(err)
			}
			return usecases.Reply[engagementStageResult]{
				Data:      engagementStageResult{StageID: input.StageID},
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
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{create, notes, bulk, stageCreate, stageRename, stageArchive}, nil
}
