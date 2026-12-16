package clients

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

// RegisterAssistantReferences registers the client record and client list
// reference handlers with the assistant reference resolver.
func (s *Service) RegisterAssistantReferences(resolver *assistantrefs.Resolver) {
	resolver.RegisterRecord(assistantrefs.TypeClient, s.resolveAssistantClientReference)
	resolver.RegisterList(assistantrefs.TypeClients, s.resolveAssistantClientsListReference)
}

func (s *Service) resolveAssistantClientReference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, rawID string) (string, string, json.RawMessage, bool) {
	clientID := ParseClientIDOrZero(rawID)
	if clientID == 0 {
		return "", "", nil, false
	}
	client, err := s.Get(ctx, actor, workspaceID, clientID)
	if err != nil {
		return "", "", nil, false
	}
	label := strings.TrimSpace(client.DisplayName)
	if label == "" {
		label = "Client"
	}
	summary := "Client"
	if client.ArchivedAt != nil {
		summary = "Client · archived"
	}
	contextJSON, _ := json.Marshal(map[string]any{
		"recordType": "client", "id": client.ID.String(), "label": label, "archived": client.ArchivedAt != nil,
	})
	return label, summary, contextJSON, true
}

func (s *Service) assistantClientFieldsAndChoices(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]Field, map[string][]Option) {
	choices := map[string][]Option{}
	fields, err := s.ListFields(ctx, actor, workspaceID, ListFieldsInput{})
	if err != nil {
		return nil, choices
	}
	for _, field := range fields {
		if field.Type != FieldTypeSingleChoice {
			continue
		}
		options, optErr := s.ListOptions(ctx, actor, workspaceID, field.ID)
		if optErr != nil {
			return nil, map[string][]Option{}
		}
		choices[field.ID.String()] = options
	}
	return fields, choices
}

func assistantClientFieldLabel(field string, fields []Field) string {
	switch field {
	case FieldDisplayName:
		return "Display name"
	case FieldEmail:
		return "Email"
	case FieldPhone:
		return "Phone"
	case FieldNotes:
		return "Notes"
	case FieldCreatedAt:
		return "Created"
	case FieldUpdatedAt:
		return "Updated"
	}
	for _, custom := range fields {
		if custom.ID.String() == field {
			if custom.Label != "" {
				return custom.Label
			}
			return "custom field"
		}
	}
	return "field"
}

func assistantOpLabel(op string) string {
	switch op {
	case OpEquals:
		return "equals"
	case OpContains:
		return "contains"
	case OpBefore:
		return "before"
	case OpAfter:
		return "after"
	case OpBetween:
		return "between"
	case OpIsEmpty:
		return "is empty"
	}
	return op
}

func assistantClientFilterValue(field, value string, fields []Field, choices map[string][]Option) string {
	if value == "" {
		return ""
	}
	for _, custom := range fields {
		if custom.ID.String() != field {
			continue
		}
		switch custom.Type {
		case FieldTypeYesNo:
			if value == "true" {
				return "yes"
			}
			if value == "false" {
				return "no"
			}
		case FieldTypeSingleChoice:
			labels := map[string]string{}
			for _, option := range choices[field] {
				labels[option.ID.String()] = option.Label
			}
			parts := strings.Split(value, ",")
			for i, part := range parts {
				if label, ok := labels[part]; ok {
					parts[i] = label
				}
			}
			return assistantrefs.Truncate(strings.Join(parts, ", "), 40)
		}
	}
	if parts := strings.SplitN(value, ",", 2); len(parts) == 2 {
		return assistantrefs.Truncate(parts[0], 40) + " to " + assistantrefs.Truncate(parts[1], 40)
	}
	return assistantrefs.Truncate(value, 40)
}

func assistantDescribeClients(input ListInput, fields []Field, choices map[string][]Option) string {
	parts := []string{}
	if input.Archived == ArchivedOnly {
		parts = append(parts, "archived")
	} else if input.Archived == ArchivedAll {
		parts = append(parts, "all records")
	}
	if search := strings.TrimSpace(input.Search); search != "" {
		parts = append(parts, fmt.Sprintf("search “%s”", assistantrefs.Truncate(search, 40)))
	}
	for _, filter := range input.Filters {
		label := assistantClientFieldLabel(filter.Field, fields)
		if filter.Op == OpIsEmpty {
			parts = append(parts, label+" is empty")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s %s", label, assistantOpLabel(filter.Op), assistantClientFilterValue(filter.Field, filter.Value, fields, choices)))
	}
	if input.Match == MatchAny && len(input.Filters) > 0 {
		parts = append(parts, "match any")
	}
	if input.Sort.Field != "" {
		direction := "asc"
		if input.Sort.Descending {
			direction = "desc"
		}
		parts = append(parts, fmt.Sprintf("sort %s %s", assistantClientFieldLabel(input.Sort.Field, fields), direction))
	}
	if len(parts) == 0 {
		return "Clients · active"
	}
	return assistantrefs.Truncate("Clients · "+strings.Join(parts, " · "), 200)
}

func (s *Service) resolveAssistantClientsListReference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, values url.Values) (string, string, string, json.RawMessage, bool) {
	fields, choices := s.assistantClientFieldsAndChoices(ctx, actor, workspaceID)
	parsed, err := ParseListQuery(values, fields, choices)
	if err != nil {
		return "", "", "", nil, false
	}
	parsed.Input.Page = 1
	parsed.Input.Limit = referenceSampleLimit
	page, err := s.List(ctx, actor, workspaceID, parsed.Input)
	if err != nil {
		return "", "", "", nil, false
	}
	label := assistantDescribeClients(parsed.Input, fields, choices)
	sample := make([]map[string]any, 0, len(page.Clients))
	for _, client := range page.Clients {
		sample = append(sample, map[string]any{"id": client.ID.String(), "displayName": client.DisplayName, "archived": client.ArchivedAt != nil})
	}
	query := EncodeListQuery(parsed.Input)
	contextJSON, _ := json.Marshal(map[string]any{"query": query, "total": page.Total, "sample": sample})
	return label, assistantrefs.MatchSummary(page.Total, "client", "clients"), query, contextJSON, true
}
