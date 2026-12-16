package engagement

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

// AssistantTools returns the read-only engagement list use case available to
// the optional AI capability. It calls the same list service and shared route
// query validation as the engagements screen.
func (s *Service) AssistantTools() []workspacetools.Tool {
	return []workspacetools.Tool{
		{
			Name: "engagements_list_v1", Title: "List engagements",
			Description: "List one bounded page of authorized workspace engagements using the same query parameters as the engagements screen (q, stage, assignee, sort, direction, page).",
			Permission:  identity.Permission("engagements:read"), Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"query": map[string]any{"type": "string", "maxLength": 2048},
			}),
			Execute: s.assistantListEngagements,
		},
	}
}

func (s *Service) assistantListEngagements(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	values, err := url.ParseQuery(strings.TrimSpace(args.Query))
	if err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	input, err := ParseListQuery(values)
	if err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	if input.Limit > 20 {
		input.Limit = 20
	}
	page, err := s.List(ctx, actor, workspaceID, input)
	if err != nil {
		if err == ErrInvalidInput {
			return workspacetools.Result{}, workspacetools.ErrInvalidArguments
		}
		return workspacetools.Result{}, err
	}
	entries := make([]map[string]any, 0, len(page.Engagements))
	for _, item := range page.Engagements {
		assignee := ""
		if item.AssigneeID != 0 {
			assignee = item.AssigneeID.String()
		}
		entries = append(entries, map[string]any{
			"id": item.ID.String(), "name": item.Name, "clientId": item.ClientID.String(), "clientName": item.ClientName,
			"stageId": item.StageID.String(), "assigneeId": assignee,
		})
	}
	return workspacetools.Result{
		Output:  map[string]any{"engagements": entries, "total": page.Total, "page": input.Page},
		Summary: fmt.Sprintf("Listed %d of %d engagement(s).", len(entries), page.Total),
	}, nil
}
