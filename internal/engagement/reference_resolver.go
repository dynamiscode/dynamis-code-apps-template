package engagement

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"example.com/dynamis-code/apps-template/internal/assistantrefs"
	"example.com/dynamis-code/apps-template/internal/identity"
)

const referenceSampleLimit = 5

// RegisterAssistantReferences registers the engagement record and list
// reference handlers with the assistant reference resolver.
func (s *Service) RegisterAssistantReferences(resolver *assistantrefs.Resolver) {
	resolver.RegisterRecord(assistantrefs.TypeEngagement, s.resolveAssistantEngagementReference)
	resolver.RegisterList(assistantrefs.TypeEngagements, s.resolveAssistantEngagementsListReference)
}

func (s *Service) resolveAssistantEngagementReference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, rawID string) (string, string, json.RawMessage, bool) {
	engagementID := ParseID(rawID)
	if engagementID == 0 {
		return "", "", nil, false
	}
	item, err := s.Get(ctx, actor, workspaceID, engagementID)
	if err != nil {
		return "", "", nil, false
	}
	label := strings.TrimSpace(item.Name)
	if label == "" {
		label = "Engagement"
	}
	contextJSON, _ := json.Marshal(map[string]any{"recordType": "engagement", "id": item.ID.String(), "label": label})
	return label, "Engagement", contextJSON, true
}

func assistantDescribeEngagements(input ListInput, stages []Stage, members []identity.MemberSummary) string {
	parts := []string{}
	if search := strings.TrimSpace(input.Search); search != "" {
		parts = append(parts, fmt.Sprintf("search “%s”", assistantrefs.Truncate(search, 40)))
	}
	if input.StageID != 0 {
		stageName := ""
		for _, stage := range stages {
			if stage.ID == input.StageID {
				stageName = stage.Name
				break
			}
		}
		if stageName == "" {
			stageName = "selected stage"
		}
		parts = append(parts, "stage "+assistantrefs.Truncate(stageName, 40))
	}
	if input.AssigneeID != nil {
		if *input.AssigneeID == 0 {
			parts = append(parts, "unassigned")
		} else {
			email := ""
			for _, member := range members {
				if member.UserID == *input.AssigneeID {
					email = member.Email
					break
				}
			}
			if email == "" {
				email = "selected member"
			}
			parts = append(parts, "assignee "+assistantrefs.Truncate(email, 40))
		}
	}
	if input.Sort != "" {
		parts = append(parts, fmt.Sprintf("sort %s %s", input.Sort, input.Direction))
	}
	if len(parts) == 0 {
		return "Engagements · all"
	}
	return assistantrefs.Truncate("Engagements · "+strings.Join(parts, " · "), 200)
}

func (s *Service) resolveAssistantEngagementsListReference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, values url.Values) (string, string, string, json.RawMessage, bool) {
	parsed, err := ParseListQuery(values)
	if err != nil {
		return "", "", "", nil, false
	}
	parsed.Page = 1
	parsed.Limit = referenceSampleLimit
	page, err := s.List(ctx, actor, workspaceID, parsed)
	if err != nil {
		return "", "", "", nil, false
	}
	stages, stageErr := s.ListStages(ctx, actor, workspaceID)
	if stageErr != nil {
		stages = nil
	}
	var members []identity.MemberSummary
	if s.auth != nil {
		memberActor := actor
		memberActor.WorkspaceID = workspaceID
		if listed, listErr := s.auth.ListMembers(ctx, memberActor); listErr == nil {
			members = listed
		}
	}
	sample := make([]map[string]any, 0, len(page.Engagements))
	for _, item := range page.Engagements {
		sample = append(sample, map[string]any{"id": item.ID.String(), "name": item.Name, "clientName": item.ClientName})
	}
	query := EncodeListQuery(parsed)
	contextJSON, _ := json.Marshal(map[string]any{"query": query, "total": page.Total, "sample": sample})
	return assistantDescribeEngagements(parsed, stages, members), assistantrefs.MatchSummary(page.Total, "engagement", "engagements"), query, contextJSON, true
}
