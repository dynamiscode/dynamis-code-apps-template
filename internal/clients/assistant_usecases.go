package clients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type clientCreateUseCaseInput struct {
	DisplayName string `json:"displayName"`
	Email       string `json:"email,omitempty"`
	Phone       string `json:"phone,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

type clientIDUseCaseInput struct {
	ClientID string `json:"clientId"`
}

type clientStatusUseCaseResult struct {
	ClientID string `json:"clientId"`
	Version  int64  `json:"version"`
}

type clientValueUseCaseInput struct {
	ClientID        string `json:"clientId"`
	ExpectedVersion int64  `json:"expectedVersion"`
	FieldID         string `json:"fieldId"`
	Value           string `json:"value,omitempty"`
}

type clientTimelineUseCaseInput struct {
	ClientID   string  `json:"clientId"`
	Type       string  `json:"type"`
	Channel    string  `json:"channel,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	RequestKey string  `json:"requestKey,omitempty"`
	Text       string  `json:"text"`
	CorrectsID *string `json:"correctsId,omitempty"`
}

type clientFieldDefineUseCaseInput struct {
	Label string `json:"label"`
	Type  string `json:"type"`
}

type clientFieldIDUseCaseInput struct {
	FieldID string `json:"fieldId"`
}

type clientOptionAddUseCaseInput struct {
	FieldID string `json:"fieldId"`
	Label   string `json:"label"`
}

type clientFieldUseCaseResult struct {
	FieldID string `json:"fieldId"`
	Label   string `json:"label"`
	Type    string `json:"type,omitempty"`
}

type clientOptionUseCaseResult struct {
	FieldID  string `json:"fieldId"`
	OptionID string `json:"optionId"`
	Label    string `json:"label"`
}

// AssistantUseCases registers client mutations that the assistant UI can
// perform through the shared kernel and approval pipeline. They reuse the
// clients service and expose only the assistant surface so the existing MCP
// tool catalog keeps its authoritative names until it migrates to the registry.
func (s *Service) AssistantUseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("client assistant use cases require the clients service")
	}
	meta := func(id, title, description, auditAction, recovery string, permission identity.Permission, surfaces ...usecases.Surface) usecases.Meta {
		effective := clientUsecaseSurfaces(surfaces...)
		return usecases.Meta{
			ID: id, Version: "v1", Title: title, Description: description,
			Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
			Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
			AuditAction: auditAction, Recovery: recovery,
			SupportedSurfaces: effective,
			DefaultSurfaces:   append([]usecases.Surface(nil), effective...),
		}
	}
	create, err := usecases.Define(meta(
		"clients_create_v1", "Create client",
		"Create one authorized workspace client with an optional email, phone, and notes.",
		"client.create", "Delete the created client to reverse the change.",
		clientCreate,
		usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
	), func(ctx context.Context, ex usecases.Execution, input clientCreateUseCaseInput) (usecases.Reply[any], error) {
		created, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, Input{
			DisplayName: input.DisplayName, Email: input.Email, Phone: input.Phone, Notes: input.Notes,
		}, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			return usecases.Reply[any]{}, clientSurfaceError(ex.Surface, err)
		}
		summary := "Created client " + created.ID.String() + "."
		reference := &usecases.Reference{Type: "client", ID: created.ID.String()}
		switch ex.Surface {
		case usecases.SurfaceMCP:
			return usecases.Reply[any]{Data: created, Summary: summary, Reference: reference}, nil
		case usecases.SurfaceAPI:
			return usecases.Reply[any]{Data: apiClientResult{Client: created, includeLocation: true}, Summary: summary, Reference: reference}, nil
		case usecases.SurfacePrivateUI:
			return usecases.Reply[any]{
				Data:      clientCreatedResultView{Client: clientCreatedViewOf(created)},
				Summary:   summary,
				Reference: reference,
			}, nil
		default:
			return usecases.Reply[any]{
				Data:      clientStatusUseCaseResult{ClientID: created.ID.String(), Version: created.Version},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(clientCreateUseCaseInput)
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		return workspacetools.Proposal{
			TargetType: "client", TargetSummary: "Create client " + input.DisplayName,
			Consequences:        "Creates one client record. No other records change.",
			PreconditionHash:    "create-client-v1",
			PreconditionSummary: "No existing client precondition.",
			Arguments:           raw,
		}, nil
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: clientsAPIPrefix + "/clients", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientCreateAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/clients/new", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientCreatePrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	valueSet, err := usecases.Define(meta(
		"clients_value_set_v1", "Set client custom value",
		"Set one custom-field value on an authorized client when its current version matches.",
		"client.value.set", "Set the field to its previous value or clear it with the clear action.",
		clientUpdate,
		usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
	), func(ctx context.Context, ex usecases.Execution, input clientValueUseCaseInput) (usecases.Reply[any], error) {
		if problem := apiPreconditionError(ex.Surface, input.ExpectedVersion); problem != nil {
			return usecases.Reply[any]{}, problem
		}
		clientID, fieldID, err := parseClientValueInputForSurface(ex.Surface, input)
		if err != nil {
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, privateUIProblem{status: http.StatusNotFound, code: "client-not-found", detail: "The requested client is not available.", cause: err}
			}
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		updated, err := s.SetValue(ctx, ex.Actor, ex.WorkspaceID, clientID, input.ExpectedVersion, fieldID, input.Value, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return s.apiClientWriteFailure(ctx, ex, clientID, err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, clientPrivateUIDetailError(err)
			}
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		return clientMutationReply(ex, updated, "Set the client custom-field value."), nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(clientValueUseCaseInput)
		return s.clientProposal(ctx, ex, input.ClientID, input, "Set client custom-field value", "Sets one custom-field value when the client version still matches.")
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path: clientsAPIPrefix + "/clients/{clientId}/values/{fieldId}", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientValueSetAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/clients/{clientId}/detail/values/{fieldId}", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientValueSetPrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	valueClear, err := usecases.Define(meta(
		"clients_value_clear_v1", "Clear client custom value",
		"Clear one custom-field value on an authorized client when its current version matches.",
		"client.value.clear", "Reapply the previous field value with the set action.",
		clientUpdate,
		usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
	), func(ctx context.Context, ex usecases.Execution, input clientValueUseCaseInput) (usecases.Reply[any], error) {
		if problem := apiPreconditionError(ex.Surface, input.ExpectedVersion); problem != nil {
			return usecases.Reply[any]{}, problem
		}
		clientID, fieldID, err := parseClientValueInputForSurface(ex.Surface, input)
		if err != nil {
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, privateUIProblem{status: http.StatusNotFound, code: "client-not-found", detail: "The requested client is not available.", cause: err}
			}
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		updated, err := s.ClearValue(ctx, ex.Actor, ex.WorkspaceID, clientID, input.ExpectedVersion, fieldID, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return s.apiClientWriteFailure(ctx, ex, clientID, err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, clientPrivateUIDetailError(err)
			}
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		return clientMutationReply(ex, updated, "Cleared the client custom-field value."), nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(clientValueUseCaseInput)
		return s.clientProposal(ctx, ex, input.ClientID, input, "Clear client custom-field value", "Clears one custom-field value when the client version still matches.")
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path: clientsAPIPrefix + "/clients/{clientId}/values/{fieldId}", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientValueClearAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/clients/{clientId}/detail/values/{fieldId}/clear", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientValueClearPrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	timelineAdd, err := usecases.Define(meta(
		"clients_timeline_add_v1", "Add client timeline entry",
		"Append one timeline note to an authorized client.",
		"client.timeline.add", "The timeline is append-only; add a correcting timeline entry if needed.",
		clientUpdate,
		usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
	), func(ctx context.Context, ex usecases.Execution, input clientTimelineUseCaseInput) (usecases.Reply[any], error) {
		clientID, err := parseClientIDForSurface(ex.Surface, input.ClientID)
		if err != nil {
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		var correctsID *TimelineEntryID
		if input.CorrectsID != nil && *input.CorrectsID != "" {
			parsed, parseErr := ParseTimelineEntryID(*input.CorrectsID)
			if parseErr != nil {
				return usecases.Reply[any]{}, clientSurfaceError(ex.Surface, fmt.Errorf("%w: correctsId is invalid", usecases.ErrInvalidInput))
			}
			correctsID = &parsed
		}
		entry, err := s.AddTimelineEntry(ctx, ex.Actor, ex.WorkspaceID, clientID, TimelineInput{
			Type: input.Type, Channel: input.Channel, Direction: input.Direction, RequestKey: input.RequestKey, Text: input.Text, CorrectsID: correctsID,
		}, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return s.apiClientWriteFailure(ctx, ex, clientID, err)
			}
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		summary := "Added client timeline entry " + entry.ID.String() + "."
		reference := &usecases.Reference{Type: "client", ID: input.ClientID}
		switch ex.Surface {
		case usecases.SurfaceMCP:
			return usecases.Reply[any]{Data: entry, Summary: summary, Reference: reference}, nil
		case usecases.SurfaceAPI:
			return usecases.Reply[any]{Data: apiClientTimelineResult{TimelineEntry: entry}, Summary: summary, Reference: reference}, nil
		case usecases.SurfacePrivateUI:
			return usecases.Reply[any]{
				Data: clientTimelineResultView{
					TimelineEntry: s.privateUITimelineEntryView(ctx, ex.Actor, entry),
				},
				Summary:   summary,
				Reference: reference,
			}, nil
		default:
			return usecases.Reply[any]{
				Data:      clientStatusUseCaseResult{ClientID: input.ClientID},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(clientTimelineUseCaseInput)
		return s.clientProposal(ctx, ex, input.ClientID, input, "Add client timeline entry", "Appends one timeline entry to the client.")
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: clientsAPIPrefix + "/clients/{clientId}/timeline", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientTimelineAddAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/clients/{clientId}/detail/timeline", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientTimelineAddPrivateUIRoute,
		}),
		usecases.WithRecordScopedPermissions(),
	)
	if err != nil {
		return nil, err
	}
	fieldDefine, err := usecases.Define(meta(
		"client_fields_define_v1", "Define client custom field",
		"Add one text, number, date, yes/no, or single-choice custom field to the workspace.",
		"client_field.create", "Delete the field if it has no stored values, or archive it to retire it safely.",
		"client_fields:create",
		usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
	), func(ctx context.Context, ex usecases.Execution, input clientFieldDefineUseCaseInput) (usecases.Reply[any], error) {
		field, err := s.DefineField(ctx, ex.Actor, ex.WorkspaceID, FieldInput{Label: input.Label, Type: input.Type}, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			return usecases.Reply[any]{}, clientSurfaceError(ex.Surface, err)
		}
		summary := "Defined client custom field " + field.Label + "."
		reference := &usecases.Reference{Type: "client_field", ID: field.ID.String()}
		switch ex.Surface {
		case usecases.SurfaceMCP:
			return usecases.Reply[any]{Data: field, Summary: summary, Reference: reference}, nil
		case usecases.SurfaceAPI:
			return usecases.Reply[any]{Data: apiClientFieldResult{Field: field, includeLocation: true}, Summary: summary, Reference: reference}, nil
		case usecases.SurfacePrivateUI:
			return usecases.Reply[any]{
				Data:      clientFieldChangeViewFor(field, nil, nil),
				Summary:   summary,
				Reference: reference,
			}, nil
		default:
			return usecases.Reply[any]{
				Data:      clientFieldUseCaseResult{FieldID: field.ID.String(), Label: field.Label, Type: field.Type},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, _ any) (any, error) {
		return workspacetools.Proposal{
			TargetType: "client_field", TargetSummary: "Define client custom field",
			Consequences:        "Adds one reusable custom-field definition to the workspace; existing clients start with an empty value.",
			PreconditionHash:    "define-client-field-v1",
			PreconditionSummary: "No existing field precondition.",
			Arguments:           []byte(`{}`),
		}, nil
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: clientsAPIPrefix + "/client-fields", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientFieldCreateAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/settings/client-fields", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientFieldCreatePrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	optionAdd, err := usecases.Define(meta(
		"client_field_options_add_v1", "Add custom-field choice option",
		"Add one choice option to an authorized single-choice client custom field.",
		"client_field_option.create", "Delete the option when no client uses it, or leave it for existing clients.",
		"client_fields:create",
		usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
	), func(ctx context.Context, ex usecases.Execution, input clientOptionAddUseCaseInput) (usecases.Reply[any], error) {
		fieldID, err := parseFieldIDForSurface(ex.Surface, input.FieldID)
		if err != nil {
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		option, err := s.AddOption(ctx, ex.Actor, ex.WorkspaceID, fieldID, input.Label, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return s.apiFieldWriteFailure(ctx, ex, err)
			}
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		summary := "Added choice option " + option.Label + "."
		reference := &usecases.Reference{Type: "client_field", ID: input.FieldID}
		switch ex.Surface {
		case usecases.SurfaceMCP:
			return usecases.Reply[any]{Data: option, Summary: summary, Reference: reference}, nil
		case usecases.SurfaceAPI:
			return usecases.Reply[any]{
				Data:      apiClientOptionResult{Option: option, workspaceID: ex.WorkspaceID, includeLocation: true},
				Summary:   summary,
				Reference: reference,
			}, nil
		case usecases.SurfacePrivateUI:
			return usecases.Reply[any]{
				Data:      clientFieldChangeViewFor(Field{}, nil, &option),
				Summary:   summary,
				Reference: reference,
			}, nil
		default:
			return usecases.Reply[any]{
				Data:      clientOptionUseCaseResult{FieldID: input.FieldID, OptionID: option.ID.String(), Label: option.Label},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, _ any) (any, error) {
		return workspacetools.Proposal{
			TargetType: "client_field", TargetSummary: "Add custom-field choice option",
			Consequences:        "Adds one selectable option to a single-choice field; existing clients keep their current values.",
			PreconditionHash:    "add-client-field-option-v1",
			PreconditionSummary: "No existing option precondition.",
			Arguments:           []byte(`{}`),
		}, nil
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: clientsAPIPrefix + "/client-fields/{fieldId}/options", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientFieldOptionAddAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/settings/client-fields/{fieldId}/options", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientFieldOptionAddPrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	fieldArchive, err := s.clientFieldStatusUseCase(meta, "client_fields_archive_v1", "Archive client custom field", "Archive one custom field so it stays hidden from forms while preserving stored client values.", "client_field.archive", "Restore the field with the restore action.", true)
	if err != nil {
		return nil, err
	}
	fieldRestore, err := s.clientFieldStatusUseCase(meta, "client_fields_restore_v1", "Restore client custom field", "Restore one archived client custom field to active forms.", "client_field.restore", "Archive the field again to reverse the change.", false)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{create, valueSet, valueClear, timelineAdd, fieldDefine, fieldArchive, fieldRestore, optionAdd}, nil
}

func (s *Service) clientFieldStatusUseCase(meta func(string, string, string, string, string, identity.Permission, ...usecases.Surface) usecases.Meta, id, title, description, auditAction, recovery string, archive bool) (*usecases.Descriptor, error) {
	permission := identity.Permission("client_fields:restore")
	if archive {
		permission = "client_fields:archive"
	}
	hostAction := "restore"
	if archive {
		hostAction = "archive"
	}
	return usecases.Define(meta(id, title, description, auditAction, recovery, permission,
		usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI), func(ctx context.Context, ex usecases.Execution, input clientFieldIDUseCaseInput) (usecases.Reply[any], error) {
		fieldID, err := parseFieldIDForSurface(ex.Surface, input.FieldID)
		if err != nil {
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		var field Field
		if archive {
			field, err = s.ArchiveField(ctx, ex.Actor, ex.WorkspaceID, fieldID, identity.AuditContext{RequestID: ex.RequestID})
		} else {
			field, err = s.RestoreField(ctx, ex.Actor, ex.WorkspaceID, fieldID, identity.AuditContext{RequestID: ex.RequestID})
		}
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return s.apiFieldWriteFailure(ctx, ex, err)
			}
			return usecases.Reply[any]{}, clientUseCaseError(err)
		}
		summary := title + " completed."
		reference := &usecases.Reference{Type: "client_field", ID: field.ID.String()}
		switch ex.Surface {
		case usecases.SurfaceMCP:
			return usecases.Reply[any]{Data: field, Summary: summary, Reference: reference}, nil
		case usecases.SurfaceAPI:
			return usecases.Reply[any]{Data: apiClientFieldResult{Field: field}, Summary: summary, Reference: reference}, nil
		case usecases.SurfacePrivateUI:
			return usecases.Reply[any]{
				Data:      clientFieldChangeViewFor(field, nil, nil),
				Summary:   summary,
				Reference: reference,
			}, nil
		default:
			return usecases.Reply[any]{
				Data:      clientFieldUseCaseResult{FieldID: field.ID.String(), Label: field.Label, Type: field.Type},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
	}, usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfaceAPI, Method: http.MethodPost,
		Path: clientsAPIPrefix + "/client-fields/{fieldId}/" + hostAction, SuccessStatus: http.StatusOK,
		DecodeRequest: decodeClientFieldIDAPIRoute,
	}), usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
		Path: clientsPrivateUIPrefix + "/settings/client-fields/{fieldId}/" + hostAction, SuccessStatus: http.StatusOK,
		DecodeRequest: decodeClientFieldIDPrivateUIRoute,
	}), usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(clientFieldIDUseCaseInput)
		fieldID, err := ParseFieldID(input.FieldID)
		if err != nil {
			return nil, fmt.Errorf("%w: fieldId is invalid", usecases.ErrInvalidInput)
		}
		fields, err := s.ListFields(ctx, ex.Actor, ex.WorkspaceID, ListFieldsInput{IncludeArchived: true})
		if err != nil {
			return nil, clientUseCaseError(err)
		}
		for _, field := range fields {
			if field.ID == fieldID {
				raw, err := json.Marshal(field)
				if err != nil {
					return nil, err
				}
				sum := sha256.Sum256(raw)
				return workspacetools.Proposal{
					TargetType: "client_field", TargetKey: int64(field.ID), TargetSummary: title + ": " + field.Label,
					Consequences: description, PreconditionHash: hex.EncodeToString(sum[:]),
					PreconditionSummary: "Field state is unchanged.", Arguments: raw,
				}, nil
			}
		}
		return nil, usecases.ErrInvalidInput
	}))
}

func parseClientValueInput(input clientValueUseCaseInput) (ClientID, FieldID, error) {
	clientID, err := ParseClientID(input.ClientID)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
	}
	fieldID, err := ParseFieldID(input.FieldID)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: fieldId is invalid", usecases.ErrInvalidInput)
	}
	if input.ExpectedVersion < 1 {
		return 0, 0, fmt.Errorf("%w: expectedVersion is required", usecases.ErrInvalidInput)
	}
	return clientID, fieldID, nil
}

func (s *Service) clientProposal(ctx context.Context, ex usecases.Execution, rawClientID string, input any, title, consequences string) (workspacetools.Proposal, error) {
	clientID, err := ParseClientID(rawClientID)
	if err != nil {
		return workspacetools.Proposal{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
	}
	client, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, clientID)
	if err != nil {
		return workspacetools.Proposal{}, clientUseCaseError(err)
	}
	hash, summary := clientPrecondition(client)
	raw, err := json.Marshal(input)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	name := client.DisplayName
	if name == "" {
		name = client.ID.String()
	}
	return workspacetools.Proposal{
		TargetType: "client", TargetKey: int64(client.ID), TargetSummary: title + ": " + name,
		Consequences: consequences, PreconditionHash: hash, PreconditionSummary: summary, Arguments: raw,
	}, nil
}

func clientMutationReply(ex usecases.Execution, client Client, summary string) usecases.Reply[any] {
	reference := &usecases.Reference{Type: "client", ID: client.ID.String()}
	switch ex.Surface {
	case usecases.SurfaceMCP:
		return usecases.Reply[any]{Data: client, Summary: summary, Reference: reference}
	case usecases.SurfaceAPI:
		return usecases.Reply[any]{Data: apiClientResult{Client: client}, Summary: summary, Reference: reference}
	case usecases.SurfacePrivateUI:
		return usecases.Reply[any]{
			Data:      clientDetailResultView{Client: clientDetailClientViewOf(client)},
			Summary:   summary,
			Reference: reference,
		}
	default:
		return usecases.Reply[any]{
			Data:      clientStatusUseCaseResult{ClientID: client.ID.String(), Version: client.Version},
			Summary:   summary,
			Reference: reference,
		}
	}
}

func clientUseCaseError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, ErrNotFound), errors.Is(err, ErrFieldNotFound), errors.Is(err, ErrOptionNotFound):
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrDisplayNameRequired), errors.Is(err, ErrInvalidEmail),
		errors.Is(err, ErrFieldLabelRequired), errors.Is(err, ErrOptionLabelRequired), errors.Is(err, ErrFieldArchived),
		errors.Is(err, ErrFieldTypeLocked), errors.Is(err, ErrNotChoiceField), errors.Is(err, ErrValueRequired),
		errors.Is(err, ErrTimelineTextRequired), errors.Is(err, ErrTimelineTextTooLong), errors.Is(err, ErrTimelineType),
		errors.Is(err, ErrTimelineChannel), errors.Is(err, ErrTimelineCorrection), errors.Is(err, ErrLimit), errors.Is(err, ErrOptionLimit):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, ErrPreconditionFailed), errors.Is(err, ErrFieldNotArchived), errors.Is(err, errInvalidFieldTransition):
		return fmt.Errorf("%w: %w", workspacetools.ErrPreconditionFailed, err)
	default:
		return err
	}
}
