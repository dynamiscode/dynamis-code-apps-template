package engagement

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type engagementListInput struct {
	Query      string `json:"query,omitempty"`
	Search     string `json:"search,omitempty"`
	StageID    string `json:"stageId,omitempty"`
	AssigneeID string `json:"assigneeId,omitempty"`
	Sort       string `json:"sort,omitempty"`
	Direction  string `json:"direction,omitempty"`
	Page       int    `json:"page,omitempty"`
}

type engagementListItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	StageID    string `json:"stageId"`
	AssigneeID string `json:"assigneeId,omitempty"`
}

type engagementListResult struct {
	Engagements []engagementListItem `json:"engagements"`
	Total       int                  `json:"total"`
	Page        int                  `json:"page"`
}

type engagementGetInput struct {
	EngagementID  string `json:"engagementId"`
	ActivityPage  int    `json:"activityPage,omitempty"`
	AgreementPage int    `json:"agreementPage,omitempty"`
}

type engagementActivityInput struct {
	EngagementID string `json:"engagementId"`
	Page         int    `json:"page,omitempty"`
}

type engagementDueInput struct {
	Today  string `json:"today,omitempty"`
	Filter string `json:"filter,omitempty"`
	Owner  string `json:"owner,omitempty"`
	Page   int    `json:"page,omitempty"`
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

// AdditionalUseCases registers engagement read use cases on the shared
// registry with the same permissions and service authorization as the UI.
func (s *Service) AdditionalUseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("engagement use cases require the engagement service")
	}
	list, err := usecases.Define(usecases.Meta{
		ID: "engagements_list_v1", Version: "v1", Title: "List engagements",
		Description: "List one bounded page of authorized workspace engagements using the same query parameters as the engagements screen (q, stage, assignee, sort, direction, page).",
		Permissions: []identity.Permission{"engagements:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, input engagementListInput) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfacePrivateUI {
			view, err := s.engagementListUIView(ctx, ex, input)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			return usecases.Reply[any]{
				Data:      view,
				Summary:   fmt.Sprintf("Listed %d of %d engagement(s).", len(view.Engagements), view.Total),
				Reference: &usecases.Reference{Type: "engagements", ID: strings.TrimSpace(input.Query)},
			}, nil
		}
		values, err := url.ParseQuery(strings.TrimSpace(input.Query))
		if err != nil {
			return usecases.Reply[any]{}, fmt.Errorf("%w: query is invalid", usecases.ErrInvalidInput)
		}
		overlay := func(key, value string) {
			if value != "" {
				values.Set(key, value)
			}
		}
		overlay("q", input.Search)
		overlay("stage", input.StageID)
		overlay("assignee", input.AssigneeID)
		overlay("sort", input.Sort)
		overlay("direction", input.Direction)
		if input.Page != 0 {
			values.Set("page", strconv.Itoa(input.Page))
		}
		parsed, err := ParseListQuery(values)
		if err != nil {
			return usecases.Reply[any]{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
		}
		parsed.Limit = 20
		page, err := s.List(ctx, ex.Actor, ex.WorkspaceID, parsed)
		if err != nil {
			return usecases.Reply[any]{}, engagementUseCaseError(err)
		}
		items := make([]engagementListItem, 0, len(page.Engagements))
		for _, item := range page.Engagements {
			assignee := ""
			if item.AssigneeID != 0 {
				assignee = item.AssigneeID.String()
			}
			items = append(items, engagementListItem{
				ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
				ClientName: item.ClientName, StageID: item.StageID.String(), AssigneeID: assignee,
			})
		}
		return usecases.Reply[any]{
			Data:      engagementListResult{Engagements: items, Total: page.Total, Page: parsed.Page},
			Summary:   fmt.Sprintf("Listed %d of %d engagement(s).", len(items), page.Total),
			Reference: &usecases.Reference{Type: "engagements", ID: EncodeListQuery(parsed)},
		}, nil
	}, usecases.WithRoute(uiRoute(http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements", http.StatusOK, decodeEngagementListUIRoute)), usecases.WithRecordScopedPermissions())
	if err != nil {
		return nil, err
	}
	get, err := usecases.Define(usecases.Meta{
		ID: "engagements_get_v1", Version: "v1", Title: "Read engagement",
		Description: "Read one authorized engagement with its current stage, notes, and assignee.",
		Permissions: []identity.Permission{"engagements:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, input engagementGetInput) (usecases.Reply[any], error) {
		engagementID := ParseID(input.EngagementID)
		if engagementID <= 0 {
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, ErrNotFound)
			}
			return usecases.Reply[any]{}, fmt.Errorf("%w: engagementId is required", usecases.ErrInvalidInput)
		}
		if ex.Surface == usecases.SurfacePrivateUI {
			view, err := s.engagementDetailUIView(ctx, ex, input)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			return usecases.Reply[any]{
				Data: view, Summary: "Read engagement " + view.Engagement.Name + ".",
				Reference: &usecases.Reference{Type: "engagement", ID: engagementID.String()},
			}, nil
		}
		value, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, engagementID)
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
			}
			return usecases.Reply[any]{}, engagementUseCaseError(err)
		}
		if ex.Surface == usecases.SurfaceAPI {
			return usecases.Reply[any]{
				Data: value, Summary: "Read engagement " + value.Name + ".",
				Reference: &usecases.Reference{Type: "engagement", ID: value.ID.String()},
			}, nil
		}
		assignee := ""
		if value.AssigneeID != 0 {
			assignee = value.AssigneeID.String()
		}
		return usecases.Reply[any]{
			Data: engagementView{
				ID: value.ID.String(), Name: value.Name, ClientID: value.ClientID.String(),
				StageID: value.StageID.String(), Notes: value.Notes, AssigneeID: assignee,
			},
			Summary:   "Read engagement " + value.Name + ".",
			Reference: &usecases.Reference{Type: "engagement", ID: value.ID.String()},
		}, nil
	}, usecases.WithRoute(apiRoute(http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}", http.StatusOK, decodeEngagementGetAPIRoute)), usecases.WithRoute(uiRoute(http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail", http.StatusOK, decodeEngagementGetUIRoute)), usecases.WithRecordScopedPermissions())
	if err != nil {
		return nil, err
	}
	stages, err := usecases.Define(usecases.Meta{
		ID: "engagements_stages_list_v1", Version: "v1", Title: "List engagement stages",
		Description: "List the workspace's engagement stages in board order, including archived stages.",
		Permissions: []identity.Permission{"engagement_stages:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfacePrivateUI {
			view, err := engagementStagesUIViewOf(s, ctx, ex)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			return usecases.Reply[any]{
				Data: view, Summary: fmt.Sprintf("Listed %d engagement stage(s).", len(view.Stages)),
			}, nil
		}
		items, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
			}
			return usecases.Reply[any]{}, engagementUseCaseError(err)
		}
		if ex.Surface == usecases.SurfaceAPI {
			return usecases.Reply[any]{
				Data: items, Summary: fmt.Sprintf("Listed %d engagement stage(s).", len(items)),
			}, nil
		}
		views := make([]stageView, 0, len(items))
		for _, item := range items {
			views = append(views, stageView{ID: item.ID.String(), Name: item.Name, Kind: item.Kind, Archived: item.Archived})
		}
		return usecases.Reply[any]{Data: views, Summary: fmt.Sprintf("Listed %d engagement stage(s).", len(views))}, nil
	}, usecases.WithRoute(apiRoute(http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagement-stages", http.StatusOK, decodeEmptyRoute)), usecases.WithRoute(uiRoute(http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages", http.StatusOK, decodeEmptyRoute)))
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
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant},
	}, func(ctx context.Context, ex usecases.Execution, input engagementDueInput) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfacePrivateUI {
			view, err := s.engagementDueActionsUIView(ctx, ex, input)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			return usecases.Reply[any]{
				Data: view, Summary: fmt.Sprintf("Listed %d due action(s).", len(view.Entries)),
			}, nil
		}
		today := input.Today
		if today == "" {
			today = time.Now().UTC().Format("2006-01-02")
		}
		items, err := s.ListDue(ctx, ex.Actor, ex.WorkspaceID, today)
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{}, engagementContractError(ex.Surface, err)
			}
			return usecases.Reply[any]{}, engagementUseCaseError(err)
		}
		if ex.Surface == usecases.SurfaceAPI {
			return usecases.Reply[any]{
				Data: items, Summary: fmt.Sprintf("Listed %d due engagement(s).", len(items)),
			}, nil
		}
		views := make([]engagementView, 0, len(items))
		for _, item := range items {
			views = append(views, engagementView{
				ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
				StageID: item.StageID.String(), Notes: item.Notes,
			})
		}
		return usecases.Reply[any]{Data: views, Summary: fmt.Sprintf("Listed %d due engagement(s).", len(views))}, nil
	}, usecases.WithRoute(apiRoute(http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagements/due", http.StatusOK, decodeEmptyRoute)), usecases.WithRoute(uiRoute(http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/actions", http.StatusOK, decodeDueListUIRoute)), usecases.WithRecordScopedPermissions())
	if err != nil {
		return nil, err
	}
	contracts, err := s.contractReadUseCases()
	if err != nil {
		return nil, err
	}
	return append([]*usecases.Descriptor{list, get, stages, activity, due}, contracts...), nil
}
