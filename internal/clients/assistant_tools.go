package clients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

// AssistantTools returns the read-only client use cases available to the
// optional AI capability. Each tool calls this package's workspace-scoped
// service so current authorization, masking, and feature checks still apply;
// it never reads the database directly. The catalog is independent of MCP.
func (s *Service) AssistantTools() []workspacetools.Tool {
	return []workspacetools.Tool{
		{
			Name: "clients_list_v1", Title: "List clients",
			Description: "List one bounded page of authorized workspace clients, optionally filtered by search text and archived state.",
			Permission:  clientRead, Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"query":    map[string]any{"type": "string", "maxLength": 2048},
				"search":   map[string]any{"type": "string", "maxLength": 200},
				"archived": map[string]any{"type": "string", "enum": []any{"active", "archived", "all"}},
				"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
				"page":     map[string]any{"type": "integer", "minimum": 1, "maximum": 1000000},
			}),
			Execute: s.assistantListClients,
		},
		{
			Name: "clients_get_v1", Title: "Read client",
			Description: "Read one authorized client record by its short ID.",
			Permission:  clientRead, Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"clientId": map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
			}, "clientId"),
			Execute: s.assistantGetClient,
		},
		{
			Name: "clients_values_list_v1", Title: "List client custom values",
			Description: "List one authorized client's values for active custom fields.",
			Permission:  clientFieldsRead, Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"clientId": map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
			}, "clientId"),
			Execute: s.assistantListValues,
		},
		{
			Name: "client_fields_list_v1", Title: "List custom fields",
			Description: "List the workspace's custom field definitions, optionally including archived fields.",
			Permission:  clientFieldsRead, Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"includeArchived": map[string]any{"type": "boolean"},
			}),
			Execute: s.assistantListFields,
		},
		{
			Name: "client_field_options_list_v1", Title: "List custom field options",
			Description: "List the choices of one authorized single-choice custom field.",
			Permission:  clientFieldsRead, Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"fieldId": map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
			}, "fieldId"),
			Execute: s.assistantListOptions,
		},
		{
			Name: "clients_timeline_list_v1", Title: "List client timeline",
			Description: "List one bounded page of an authorized client's timeline entries.",
			Permission:  clientRead, Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"clientId": map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
				"page":     map[string]any{"type": "integer", "minimum": 1, "maximum": 1000000},
			}, "clientId"),
			Execute: s.assistantListTimeline,
		},
		{
			Name: "clients_update_v1", Title: "Update client",
			Description:    "Propose an update to specific fields of one authorized client. The change does not run until a member approves this exact proposal.",
			Permission:     clientUpdate,
			Risk:           workspacetools.RiskWrite,
			Classification: workspacetools.OrdinaryAction(),
			Schema: workspacetools.ObjectSchema(map[string]any{
				"clientId":        map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"expectedVersion": map[string]any{"type": "integer", "minimum": 1},
				"displayName":     map[string]any{"type": "string", "maxLength": maxDisplayNameRunes},
				"email":           map[string]any{"type": "string", "maxLength": maxEmailBytes},
				"phone":           map[string]any{"type": "string", "maxLength": maxPhoneRunes},
				"notes":           map[string]any{"type": "string", "maxLength": maxNotesRunes},
			}, "clientId", "expectedVersion"),
			Propose: s.assistantProposeUpdateClient,
			Execute: s.assistantUpdateClient,
		},
	}
}

type assistantClientUpdateArgs struct {
	ClientID        string  `json:"clientId"`
	ExpectedVersion int64   `json:"expectedVersion"`
	DisplayName     *string `json:"displayName"`
	Email           *string `json:"email"`
	Phone           *string `json:"phone"`
	Notes           *string `json:"notes"`
}

func decodeClientUpdateArgs(raw json.RawMessage) (assistantClientUpdateArgs, error) {
	var args assistantClientUpdateArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return assistantClientUpdateArgs{}, workspacetools.ErrInvalidArguments
	}
	if args.ExpectedVersion < 1 || (args.DisplayName == nil && args.Email == nil && args.Phone == nil && args.Notes == nil) {
		return assistantClientUpdateArgs{}, workspacetools.ErrInvalidArguments
	}
	return args, nil
}

func clientPrecondition(client Client) (string, string) {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d|%d", client.Version, client.UpdatedAt.UTC().UnixNano())))
	return hex.EncodeToString(hash[:]), fmt.Sprintf("Client version %d, last updated %s.", client.Version, client.UpdatedAt.UTC().Format(time.RFC3339))
}

func (s *Service) assistantProposeUpdateClient(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Proposal, error) {
	args, err := decodeClientUpdateArgs(raw)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	clientID := ParseClientIDOrZero(args.ClientID)
	client, err := s.Get(ctx, actor, workspaceID, clientID)
	if err != nil {
		return workspacetools.Proposal{}, assistantToolError(err)
	}
	hash, summary := clientPrecondition(client)
	fields := make([]string, 0, 4)
	if args.DisplayName != nil {
		fields = append(fields, "displayName")
	}
	if args.Email != nil {
		fields = append(fields, "email")
	}
	if args.Phone != nil {
		fields = append(fields, "phone")
	}
	if args.Notes != nil {
		fields = append(fields, "notes")
	}
	name := strings.TrimSpace(client.DisplayName)
	if runes := []rune(name); len(runes) > 80 {
		name = string(runes[:80])
	}
	if name == "" {
		name = client.ID.String()
	}
	canonical := map[string]any{"clientId": client.ID.String(), "expectedVersion": client.Version}
	if args.DisplayName != nil {
		canonical["displayName"] = *args.DisplayName
	}
	if args.Email != nil {
		canonical["email"] = *args.Email
	}
	if args.Phone != nil {
		canonical["phone"] = *args.Phone
	}
	if args.Notes != nil {
		canonical["notes"] = *args.Notes
	}
	encoded, err := json.Marshal(canonical)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "client", TargetKey: int64(client.ID),
		TargetSummary:       fmt.Sprintf("Client %s (%s)", name, client.ID),
		Consequences:        fmt.Sprintf("Updates %s on client %s. No other client fields change. The client must still be at version %d.", strings.Join(fields, ", "), name, client.Version),
		PreconditionHash:    hash,
		PreconditionSummary: summary,
		Arguments:           encoded,
	}, nil
}

func (s *Service) assistantUpdateClient(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeClientUpdateArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	clientID := ParseClientIDOrZero(args.ClientID)
	updated, err := s.Update(ctx, actor, workspaceID, clientID, args.ExpectedVersion, UpdateInput{
		DisplayName: args.DisplayName, Email: args.Email, Phone: args.Phone, Notes: args.Notes,
	}, identity.AuditContext{})
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	name := strings.TrimSpace(updated.DisplayName)
	if name == "" {
		name = updated.ID.String()
	}
	return workspacetools.Result{
		Output:     map[string]any{"clientId": updated.ID, "version": updated.Version},
		Summary:    "Updated client " + name + ".",
		TargetType: "client", TargetKey: int64(updated.ID),
	}, nil
}

type assistantClientsArgs struct {
	ClientID string `json:"clientId"`
	FieldID  string `json:"fieldId"`
	Query    string `json:"query"`
	Search   string `json:"search"`
	Archived string `json:"archived"`
	Limit    int    `json:"limit"`
	Page     int    `json:"page"`
}

type assistantFieldSummary struct {
	ID         FieldID    `json:"id"`
	Label      string     `json:"label"`
	Type       string     `json:"type"`
	ArchivedAt *time.Time `json:"archivedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

func decodeAssistantArgs(arguments json.RawMessage) (assistantClientsArgs, error) {
	var args assistantClientsArgs
	if err := json.Unmarshal(arguments, &args); err != nil {
		return assistantClientsArgs{}, workspacetools.ErrInvalidArguments
	}
	return args, nil
}

func (s *Service) assistantListClients(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeAssistantArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	var input ListInput
	if strings.TrimSpace(args.Query) != "" {
		values, parseErr := url.ParseQuery(strings.TrimSpace(args.Query))
		if parseErr != nil {
			return workspacetools.Result{}, workspacetools.ErrInvalidArguments
		}
		fields, _ := s.ListFields(ctx, actor, workspaceID, ListFieldsInput{})
		choices := map[string][]Option{}
		for _, field := range fields {
			if field.Type != FieldTypeSingleChoice {
				continue
			}
			if options, optErr := s.ListOptions(ctx, actor, workspaceID, field.ID); optErr == nil {
				choices[field.ID.String()] = options
			}
		}
		parsed, parseErr := ParseListQuery(values, fields, choices)
		if parseErr != nil {
			return workspacetools.Result{}, workspacetools.ErrInvalidArguments
		}
		input = parsed.Input
		if input.Limit > 20 {
			input.Limit = 20
		}
	} else {
		limit, page := args.Limit, args.Page
		if limit == 0 {
			limit = 20
		}
		if page == 0 {
			page = 1
		}
		input = ListInput{Limit: limit, Page: page, Search: strings.TrimSpace(args.Search), Archived: args.Archived}
	}
	pageResult, err := s.List(ctx, actor, workspaceID, input)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	summary := fmt.Sprintf("Found %d matching client(s) (%d total).", len(pageResult.Clients), pageResult.Total)
	return workspacetools.Result{Output: pageResult, Summary: summary}, nil
}

func (s *Service) assistantGetClient(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeAssistantArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	clientID := ParseClientIDOrZero(args.ClientID)
	client, err := s.Get(ctx, actor, workspaceID, clientID)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	summary := "Read one authorized client record."
	if name := strings.TrimSpace(client.DisplayName); name != "" {
		if runes := []rune(name); len(runes) > 80 {
			name = string(runes[:80])
		}
		summary = "Read client " + name + "."
	}
	return workspacetools.Result{Output: client, Summary: summary, TargetType: "client", TargetKey: int64(clientID)}, nil
}

func (s *Service) assistantListValues(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeAssistantArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	clientID := ParseClientIDOrZero(args.ClientID)
	values, err := s.ListValues(ctx, actor, workspaceID, clientID)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	return workspacetools.Result{
		Output: map[string]any{"values": values}, TargetType: "client", TargetKey: int64(clientID),
		Summary: fmt.Sprintf("Listed %d custom field value(s).", len(values)),
	}, nil
}

func (s *Service) assistantListFields(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	var args struct {
		IncludeArchived bool `json:"includeArchived"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	fields, err := s.ListFields(ctx, actor, workspaceID, ListFieldsInput{IncludeArchived: args.IncludeArchived})
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	summaries := make([]assistantFieldSummary, 0, len(fields))
	for _, field := range fields {
		summaries = append(summaries, assistantFieldSummary{
			ID: field.ID, Label: field.Label, Type: field.Type,
			ArchivedAt: field.ArchivedAt, CreatedAt: field.CreatedAt, UpdatedAt: field.UpdatedAt,
		})
	}
	return workspacetools.Result{
		Output:  map[string]any{"fields": summaries},
		Summary: fmt.Sprintf("Listed %d custom field definition(s).", len(summaries)),
	}, nil
}

func (s *Service) assistantListOptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeAssistantArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	fieldID := ParseFieldIDOrZero(args.FieldID)
	options, err := s.ListOptions(ctx, actor, workspaceID, fieldID)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	return workspacetools.Result{
		Output: map[string]any{"options": options}, TargetType: "client_field", TargetKey: int64(fieldID),
		Summary: fmt.Sprintf("Listed %d custom field option(s).", len(options)),
	}, nil
}

func (s *Service) assistantListTimeline(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeAssistantArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	limit, page := args.Limit, args.Page
	if limit == 0 {
		limit = 20
	}
	if page == 0 {
		page = 1
	}
	clientID := ParseClientIDOrZero(args.ClientID)
	entries, err := s.ListTimelineEntriesNewestPage(ctx, actor, workspaceID, clientID, limit, page)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	return workspacetools.Result{
		Output:     map[string]any{"entries": entries, "page": page, "limit": limit},
		TargetType: "client", TargetKey: int64(clientID),
		Summary: fmt.Sprintf("Listed %d timeline entr(y/ies).", len(entries)),
	}, nil
}

func assistantToolError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		return identity.ErrForbidden
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrFieldNotFound), errors.Is(err, ErrOptionNotFound), errors.Is(err, ErrInvalidClientID):
		return fmt.Errorf("%w: %v", workspacetools.ErrNotFound, err)
	case errors.Is(err, ErrPreconditionFailed):
		return fmt.Errorf("%w: %v", workspacetools.ErrPreconditionFailed, err)
	case errors.Is(err, ErrInvalidInput):
		return fmt.Errorf("%w: %v", workspacetools.ErrInvalidArguments, err)
	default:
		return err
	}
}
