package engagement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type engagementGetInput struct {
	EngagementID string `json:"engagementId"`
}

type engagementActivityInput struct {
	EngagementID string `json:"engagementId"`
	Page         int    `json:"page,omitempty"`
}

type engagementDueInput struct {
	Today string `json:"today,omitempty"`
}

type engagementView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ClientID   string `json:"clientId"`
	StageID    string `json:"stageId"`
	Notes      string `json:"notes,omitempty"`
	AssigneeID string `json:"assigneeId,omitempty"`
}

type stageView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}

// AdditionalUseCases registers engagement read use cases and create action on
// the shared registry. Reads are exposed to both MCP and the assistant; the
// create action uses the standard approval proposal path.
func (s *Service) AdditionalUseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("engagement use cases require the engagement service")
	}
	get, err := usecases.Define(usecases.Meta{
		ID: "engagements_get_v1", Version: "v1", Title: "Read engagement",
		Description: "Read one authorized engagement with its current stage, notes, and assignee.",
		Permissions: []identity.Permission{"engagements:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, input engagementGetInput) (usecases.Reply[engagementView], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return usecases.Reply[engagementView]{}, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		value, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, engagementID)
		if err != nil {
			return usecases.Reply[engagementView]{}, engagementUseCaseError(err)
		}
		assignee := ""
		if value.AssigneeID != 0 {
			assignee = value.AssigneeID.String()
		}
		return usecases.Reply[engagementView]{
			Data: engagementView{
				ID: value.ID.String(), Name: value.Name, ClientID: value.ClientID.String(),
				StageID: value.StageID.String(), Notes: value.Notes, AssigneeID: assignee,
			},
			Summary:   "Read engagement " + value.Name + ".",
			Reference: &usecases.Reference{Type: "engagement", ID: value.ID.String()},
		}, nil
	})
	if err != nil {
		return nil, err
	}
	stages, err := usecases.Define(usecases.Meta{
		ID: "engagements_stages_list_v1", Version: "v1", Title: "List engagement stages",
		Description: "List the workspace's engagement stages in board order, including archived stages.",
		Permissions: []identity.Permission{"engagement_stages:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[[]stageView], error) {
		items, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[[]stageView]{}, engagementUseCaseError(err)
		}
		views := make([]stageView, 0, len(items))
		for _, item := range items {
			views = append(views, stageView{ID: item.ID.String(), Name: item.Name, Kind: item.Kind, Archived: item.Archived})
		}
		return usecases.Reply[[]stageView]{Data: views, Summary: fmt.Sprintf("Listed %d engagement stage(s).", len(views))}, nil
	})
	if err != nil {
		return nil, err
	}
	activity, err := usecases.Define(usecases.Meta{
		ID: "engagements_activity_list_v1", Version: "v1", Title: "List engagement activity",
		Description: "List one page of an authorized engagement's action and stage history.",
		Permissions: []identity.Permission{"engagements:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, input engagementActivityInput) (usecases.Reply[map[string]any], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			return usecases.Reply[map[string]any]{}, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		page := input.Page
		if page == 0 {
			page = 1
		}
		items, hasMore, err := s.ListActivity(ctx, ex.Actor, ex.WorkspaceID, engagementID, page)
		if err != nil {
			return usecases.Reply[map[string]any]{}, engagementUseCaseError(err)
		}
		entries := make([]map[string]any, 0, len(items))
		for _, item := range items {
			entries = append(entries, map[string]any{
				"kind": item.Kind, "text": item.Text, "dueDate": item.DueDate, "ownerName": item.OwnerName,
				"outcome": item.Outcome, "actorName": item.ActorName, "createdAt": item.CreatedAt,
				"fromStageId": item.FromStageID.String(), "toStageId": item.ToStageID.String(),
			})
		}
		return usecases.Reply[map[string]any]{
			Data:    map[string]any{"entries": entries, "page": page, "hasMore": hasMore},
			Summary: fmt.Sprintf("Listed %d activity entr(ies).", len(entries)),
		}, nil
	})
	if err != nil {
		return nil, err
	}
	due, err := usecases.Define(usecases.Meta{
		ID: "engagements_due_list_v1", Version: "v1", Title: "List due engagements",
		Description: "List authorized engagements whose next action is due on or before a date, defaulting to today.",
		Permissions: []identity.Permission{"engagements:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, input engagementDueInput) (usecases.Reply[[]engagementView], error) {
		today := input.Today
		if today == "" {
			today = time.Now().UTC().Format("2006-01-02")
		}
		items, err := s.ListDue(ctx, ex.Actor, ex.WorkspaceID, today)
		if err != nil {
			return usecases.Reply[[]engagementView]{}, engagementUseCaseError(err)
		}
		views := make([]engagementView, 0, len(items))
		for _, item := range items {
			views = append(views, engagementView{
				ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
				StageID: item.StageID.String(), Notes: item.Notes,
			})
		}
		return usecases.Reply[[]engagementView]{Data: views, Summary: fmt.Sprintf("Listed %d due engagement(s).", len(views))}, nil
	})
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{get, stages, activity, due}, nil
}
