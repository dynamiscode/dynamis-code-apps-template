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

func (s *Service) clientListInput(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, args assistantClientsArgs) (ListInput, error) {
	var input ListInput
	if strings.TrimSpace(args.Query) != "" {
		values, err := url.ParseQuery(strings.TrimSpace(args.Query))
		if err != nil {
			return ListInput{}, err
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
		parsed, err := ParseListQuery(values, fields, choices)
		if err != nil {
			return ListInput{}, err
		}
		input = parsed.Input
		if input.Limit > 20 {
			input.Limit = 20
		}
		return input, nil
	}
	limit, page := args.Limit, args.Page
	if limit == 0 {
		limit = 20
	}
	if page == 0 {
		page = 1
	}
	return ListInput{Limit: limit, Page: page, Search: strings.TrimSpace(args.Search), Archived: args.Archived}, nil
}

type assistantClientDeleteArgs struct {
	ClientID        string `json:"clientId"`
	ExpectedVersion int64  `json:"expectedVersion,omitempty"`
}

func decodeClientDeleteArgs(raw json.RawMessage) (assistantClientDeleteArgs, error) {
	var args assistantClientDeleteArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return assistantClientDeleteArgs{}, workspacetools.ErrInvalidArguments
	}
	if args.ExpectedVersion < 1 || strings.TrimSpace(args.ClientID) == "" {
		return assistantClientDeleteArgs{}, workspacetools.ErrInvalidArguments
	}
	return args, nil
}

func (s *Service) assistantProposeDeleteClient(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Proposal, error) {
	args, err := decodeClientDeleteArgs(raw)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	client, err := s.Get(ctx, actor, workspaceID, ParseClientIDOrZero(args.ClientID))
	if err != nil {
		return workspacetools.Proposal{}, assistantToolError(err)
	}
	if client.Version != args.ExpectedVersion {
		return workspacetools.Proposal{}, workspacetools.ErrPreconditionFailed
	}
	hash, summary := clientPrecondition(client)
	name := strings.TrimSpace(client.DisplayName)
	if runes := []rune(name); len(runes) > 80 {
		name = string(runes[:80])
	}
	if name == "" {
		name = client.ID.String()
	}
	encoded, err := json.Marshal(map[string]any{"clientId": client.ID.String(), "expectedVersion": client.Version})
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "client", TargetKey: int64(client.ID),
		TargetSummary:       fmt.Sprintf("Client %s (%s)", name, client.ID),
		Consequences:        fmt.Sprintf("Permanently deletes client %s (%s), its custom values, and linked engagements. This cannot be undone in the app. The client must still be at version %d.", name, client.ID, client.Version),
		PreconditionHash:    hash,
		PreconditionSummary: summary,
		Arguments:           encoded,
	}, nil
}

type assistantFieldDeleteArgs struct {
	FieldID string `json:"fieldId"`
}

func decodeFieldDeleteArgs(raw json.RawMessage) (assistantFieldDeleteArgs, error) {
	var args assistantFieldDeleteArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return assistantFieldDeleteArgs{}, workspacetools.ErrInvalidArguments
	}
	if strings.TrimSpace(args.FieldID) == "" {
		return assistantFieldDeleteArgs{}, workspacetools.ErrInvalidArguments
	}
	return args, nil
}

func (s *Service) assistantField(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID FieldID) (Field, error) {
	if fieldID == 0 {
		return Field{}, workspacetools.ErrInvalidArguments
	}
	fields, err := s.ListFields(ctx, actor, workspaceID, ListFieldsInput{IncludeArchived: true})
	if err != nil {
		return Field{}, assistantToolError(err)
	}
	for _, field := range fields {
		if field.ID == fieldID {
			return field, nil
		}
	}
	return Field{}, workspacetools.ErrNotFound
}

func fieldPrecondition(field Field, usage int) (string, string) {
	archivedAt := "active"
	if field.ArchivedAt != nil {
		archivedAt = field.ArchivedAt.UTC().Format(time.RFC3339Nano)
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s|%s|%s|%d", field.ID, field.Label, field.Type, archivedAt, field.UpdatedAt.UTC().Format(time.RFC3339Nano), usage)))
	return hex.EncodeToString(hash[:]), fmt.Sprintf("Field %s is archived at %s, last updated %s, with %d client value(s).", field.Label, archivedAt, field.UpdatedAt.UTC().Format(time.RFC3339), usage)
}

func (s *Service) assistantProposeDeleteField(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Proposal, error) {
	args, err := decodeFieldDeleteArgs(raw)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	fieldID := ParseFieldIDOrZero(args.FieldID)
	field, err := s.assistantField(ctx, actor, workspaceID, fieldID)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	if field.ArchivedAt == nil {
		return workspacetools.Proposal{}, workspacetools.ErrPreconditionFailed
	}
	usage, err := s.FieldUsageCount(ctx, actor, workspaceID, fieldID)
	if err != nil {
		return workspacetools.Proposal{}, assistantToolError(err)
	}
	hash, summary := fieldPrecondition(field, usage)
	encoded, err := json.Marshal(map[string]any{"fieldId": field.ID.String()})
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "client_field", TargetKey: int64(field.ID),
		TargetSummary:       fmt.Sprintf("Custom field %s (%s)", field.Label, field.ID),
		Consequences:        fmt.Sprintf("Permanently deletes archived custom field %s (%s), clears its value from %d client(s), deletes its options, and removes its list column preference. This cannot be undone in the app.", field.Label, field.ID, usage),
		PreconditionHash:    hash,
		PreconditionSummary: summary,
		Arguments:           encoded,
	}, nil
}

type assistantOptionDeleteArgs struct {
	FieldID  string `json:"fieldId"`
	OptionID string `json:"optionId"`
}

func decodeOptionDeleteArgs(raw json.RawMessage) (assistantOptionDeleteArgs, error) {
	var args assistantOptionDeleteArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return assistantOptionDeleteArgs{}, workspacetools.ErrInvalidArguments
	}
	if strings.TrimSpace(args.FieldID) == "" || strings.TrimSpace(args.OptionID) == "" {
		return assistantOptionDeleteArgs{}, workspacetools.ErrInvalidArguments
	}
	return args, nil
}

func (s *Service) assistantOption(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID FieldID, optionID OptionID) (Field, Option, error) {
	field, err := s.assistantField(ctx, actor, workspaceID, fieldID)
	if err != nil {
		return Field{}, Option{}, err
	}
	if optionID == 0 {
		return Field{}, Option{}, workspacetools.ErrInvalidArguments
	}
	options, err := s.ListOptions(ctx, actor, workspaceID, fieldID)
	if err != nil {
		return Field{}, Option{}, assistantToolError(err)
	}
	for _, option := range options {
		if option.ID == optionID {
			return field, option, nil
		}
	}
	return Field{}, Option{}, workspacetools.ErrNotFound
}

func (s *Service) assistantProposeDeleteOption(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Proposal, error) {
	args, err := decodeOptionDeleteArgs(raw)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	fieldID := ParseFieldIDOrZero(args.FieldID)
	optionID := ParseOptionIDOrZero(args.OptionID)
	field, option, err := s.assistantOption(ctx, actor, workspaceID, fieldID, optionID)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	usage, err := s.OptionUsageCount(ctx, actor, workspaceID, fieldID, optionID)
	if err != nil {
		return workspacetools.Proposal{}, assistantToolError(err)
	}
	hash, summary := fieldPrecondition(field, usage)
	optionHash := sha256.Sum256([]byte(hash + "|" + option.ID.String() + "|" + option.Label))
	encoded, err := json.Marshal(map[string]any{"fieldId": field.ID.String(), "optionId": option.ID.String()})
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "client_field_option", TargetKey: int64(option.ID),
		TargetSummary:       fmt.Sprintf("Option %s of custom field %s (%s)", option.Label, field.Label, field.ID),
		Consequences:        fmt.Sprintf("Deletes choice option %s from custom field %s (%s) and clears that choice from %d client(s). This cannot be undone in the app.", option.Label, field.Label, field.ID, usage),
		PreconditionHash:    hex.EncodeToString(optionHash[:]),
		PreconditionSummary: fmt.Sprintf("Option %s is present; %s", option.Label, summary),
		Arguments:           encoded,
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
