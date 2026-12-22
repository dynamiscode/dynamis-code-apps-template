package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type clientListUseCaseInput struct {
	Query    string                  `json:"query,omitempty"`
	Search   string                  `json:"search,omitempty"`
	Archived string                  `json:"archived,omitempty"`
	Sort     string                  `json:"sort,omitempty"`
	Filters  []clientListFilterInput `json:"filters,omitempty"`
	Limit    int                     `json:"limit,omitempty"`
	Page     int                     `json:"page,omitempty"`
}

type clientGetUseCaseInput struct {
	ClientID     string `json:"clientId"`
	TimelinePage int    `json:"timeline_page,omitempty"`
}

type clientUpdateUseCaseInput struct {
	ClientID        string  `json:"clientId"`
	ExpectedVersion int64   `json:"expectedVersion"`
	DisplayName     *string `json:"displayName,omitempty"`
	Email           *string `json:"email,omitempty"`
	Phone           *string `json:"phone,omitempty"`
	Notes           *string `json:"notes,omitempty"`
	FieldRoute      bool    `json:"fieldRoute,omitempty"`
	InvalidField    string  `json:"invalidField,omitempty"`
}

type clientTimelineListUseCaseInput struct {
	ClientID string `json:"clientId"`
	Limit    int    `json:"limit,omitempty"`
	Page     int    `json:"page,omitempty"`
}

type clientFieldsListUseCaseInput struct {
	IncludeArchived bool `json:"includeArchived,omitempty"`
}

type clientFieldBatchCreateUseCaseInput struct {
	Label   string   `json:"label"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}

type clientOptionDeleteUseCaseInput struct {
	FieldID  string `json:"fieldId"`
	OptionID string `json:"optionId"`
}

type clientValuesUseCaseResult struct {
	Values []FieldValue `json:"values"`
}

type clientTimelineListUseCaseResult struct {
	Entries []TimelineEntry `json:"entries"`
	Page    int             `json:"page"`
	Limit   int             `json:"limit"`
}

type clientFieldsUseCaseResult struct {
	Fields []assistantFieldSummary `json:"fields"`
}

type clientOptionsUseCaseResult struct {
	Options []Option `json:"options"`
}

type clientDeleteUseCaseResult struct {
	ClientID string `json:"clientId"`
	Deleted  bool   `json:"deleted"`
}

type clientFieldDeleteUseCaseResult struct {
	FieldID string `json:"fieldId"`
	Deleted bool   `json:"deleted"`
}

type clientOptionDeleteUseCaseResult struct {
	FieldID  string `json:"fieldId"`
	OptionID string `json:"optionId"`
	Deleted  bool   `json:"deleted"`
}

func clientUsecaseSurfaces(surfaces ...usecases.Surface) []usecases.Surface {
	if len(surfaces) == 0 {
		return []usecases.Surface{usecases.SurfaceAssistant}
	}
	// Every descriptor routed through this helper carries a legacy MCP tool
	// with the same ID, so MCP is a supported and default surface for all.
	out := append([]usecases.Surface(nil), surfaces...)
	for _, s := range out {
		if s == usecases.SurfaceMCP {
			return out
		}
	}
	return append(out, usecases.SurfaceMCP)
}

type clientListFilterInput struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

type clientTimelinePageResult struct {
	Entries []TimelineEntry `json:"entries"`
	Page    int             `json:"page"`
}

type useCaseDeletedResult struct {
	Deleted bool `json:"deleted"`
}

func clientReadUseCaseMeta(id, title, description string, permission identity.Permission, surfaces ...usecases.Surface) usecases.Meta {
	effective := clientUsecaseSurfaces(surfaces...)
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: effective,
		DefaultSurfaces:   append([]usecases.Surface(nil), effective...),
	}
}

func clientWriteUseCaseMeta(id, title, description, auditAction, recovery string, permission identity.Permission, classification usecases.ActionClassification, exceptionCandidate bool, surfaces ...usecases.Surface) usecases.Meta {
	effective := clientUsecaseSurfaces(surfaces...)
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: classification,
		AuditAction: auditAction, Recovery: recovery, ExceptionCandidate: exceptionCandidate,
		SupportedSurfaces: effective,
		DefaultSurfaces:   append([]usecases.Surface(nil), effective...),
	}
}

// UseCases returns every client and client custom-field action registered on
// the shared use-case registry. Existing assistant and bulk descriptors are
// reused verbatim so callers never see duplicate IDs.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("client use cases require the clients service")
	}
	assistantUseCases, err := s.AssistantUseCases()
	if err != nil {
		return nil, err
	}
	bulkUseCases, err := s.BulkUseCases()
	if err != nil {
		return nil, err
	}
	remaining, err := s.remainingUseCases()
	if err != nil {
		return nil, err
	}
	descriptors := make([]*usecases.Descriptor, 0, len(assistantUseCases)+len(bulkUseCases)+len(remaining))
	descriptors = append(descriptors, assistantUseCases...)
	descriptors = append(descriptors, bulkUseCases...)
	descriptors = append(descriptors, remaining...)
	return descriptors, nil
}

func (s *Service) remainingUseCases() ([]*usecases.Descriptor, error) {
	list, err := usecases.Define(
		clientReadUseCaseMeta("clients_list_v1", "List clients", "List one bounded page of authorized workspace clients, optionally filtered by search text and archived state.", clientRead,
			usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input clientListUseCaseInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfaceAPI {
				listInput, err := parseAPIClientListQuery(clientListQueryFromInput(input))
				if err != nil {
					return usecases.Reply[any]{}, clientAPIError(err)
				}
				page, err := s.List(ctx, ex.Actor, ex.WorkspaceID, listInput)
				if err != nil {
					return usecases.Reply[any]{}, clientAPIError(err)
				}
				return usecases.Reply[any]{
					Data:    page,
					Summary: fmt.Sprintf("Found %d matching client(s) (%d total).", len(page.Clients), page.Total),
				}, nil
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				parsed, fields, choices, err := s.parseClientListQuery(ctx, ex.Actor, ex.WorkspaceID, clientListQueryFromInput(input))
				if err != nil {
					return usecases.Reply[any]{}, privateUIProblem{
						status: http.StatusBadRequest, code: "invalid-clients-query",
						detail: "The client list selection is invalid.",
						cause:  fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err),
					}
				}
				page, err := s.List(ctx, ex.Actor, ex.WorkspaceID, parsed.Input)
				if err != nil {
					if errors.Is(err, ErrInvalidQuery) || errors.Is(err, ErrInvalidInput) {
						return usecases.Reply[any]{}, privateUIProblem{
							status: http.StatusBadRequest, code: "invalid-clients-query",
							detail: "The client list selection is invalid.",
							cause:  fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err),
						}
					}
					if errors.Is(err, identity.ErrForbidden) {
						return usecases.Reply[any]{}, privateUIProblem{status: http.StatusForbidden, code: "clients-denied", detail: "The requested clients are not available.", cause: err}
					}
					return usecases.Reply[any]{}, privateUIProblem{status: http.StatusInternalServerError, code: "clients-failed", detail: "Unable to load the clients.", cause: err}
				}
				summary := fmt.Sprintf("Found %d matching client(s) (%d total).", len(page.Clients), page.Total)
				view, err := s.privateUIClientsListContext(ctx, ex, parsed, page, fields, choices)
				if err != nil {
					return usecases.Reply[any]{}, privateUIProblem{status: http.StatusInternalServerError, code: "clients-failed", detail: "Unable to load the clients.", cause: err}
				}
				return usecases.Reply[any]{Data: view, Summary: summary}, nil
			}
			if ex.Surface == usecases.SurfaceMCP {
				// Legacy MCP list: sort is "field" or "-field" and filters are
				// explicit field conditions, not the assistant query form.
				var sort SortInput
				if input.Sort != "" {
					field := strings.TrimPrefix(input.Sort, "-")
					if field == "" {
						return usecases.Reply[any]{}, fmt.Errorf("%w: sort is invalid", usecases.ErrInvalidInput)
					}
					sort = SortInput{Field: field, Descending: strings.HasPrefix(input.Sort, "-")}
				}
				filters := make([]FilterInput, 0, len(input.Filters))
				for _, f := range input.Filters {
					filters = append(filters, FilterInput{Field: f.Field, Op: f.Op, Value: f.Value})
				}
				limit := input.Limit
				if limit == 0 {
					limit = 50
				}
				page, err := s.List(ctx, ex.Actor, ex.WorkspaceID, ListInput{
					Limit: limit, Page: input.Page, Sort: sort, Filters: filters, Archived: input.Archived,
				})
				if err != nil {
					return usecases.Reply[any]{}, clientUseCaseError(err)
				}
				return usecases.Reply[any]{
					Data:    page,
					Summary: fmt.Sprintf("Found %d matching client(s) (%d total).", len(page.Clients), page.Total),
				}, nil
			}
			listInput, err := s.clientListInput(ctx, ex.Actor, ex.WorkspaceID, assistantClientsArgs{
				Query: input.Query, Search: input.Search, Archived: input.Archived, Limit: input.Limit, Page: input.Page,
			})
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
			}
			page, err := s.List(ctx, ex.Actor, ex.WorkspaceID, listInput)
			if err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data:    page,
				Summary: fmt.Sprintf("Found %d matching client(s) (%d total).", len(page.Clients), page.Total),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: clientsAPIPrefix + "/clients", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientListAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: clientsPrivateUIPrefix + "/clients", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientListPrivateUIRoute,
		}),
		usecases.WithRecordScopedPermissions(),
	)
	if err != nil {
		return nil, err
	}
	get, err := usecases.Define(
		clientReadUseCaseMeta("clients_get_v1", "Read client", "Read one authorized client record by its short ID.", clientRead,
			usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input clientGetUseCaseInput) (usecases.Reply[any], error) {
			clientID, err := parseClientIDForSurface(ex.Surface, input.ClientID)
			if err != nil {
				if ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, privateUIProblem{status: http.StatusNotFound, code: "client-not-found", detail: "The requested client is not available.", cause: err}
				}
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			client, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, clientID)
			if err != nil {
				if ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, clientPrivateUIReadError(err)
				}
				return usecases.Reply[any]{}, clientSurfaceError(ex.Surface, err)
			}
			summary := "Read one authorized client record."
			if name := strings.TrimSpace(client.DisplayName); name != "" {
				if runes := []rune(name); len(runes) > 80 {
					name = string(runes[:80])
				}
				summary = "Read client " + name + "."
			}
			reference := &usecases.Reference{Type: "client", ID: client.ID.String()}
			if ex.Surface == usecases.SurfacePrivateUI {
				view, err := s.privateUIClientDetailContext(ctx, ex, client, input.TimelinePage)
				if err != nil {
					return usecases.Reply[any]{}, clientPrivateUIReadError(err)
				}
				return usecases.Reply[any]{Data: view, Summary: summary, Reference: reference}, nil
			}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{Data: apiClientResult{Client: client}, Summary: summary, Reference: reference}, nil
			}
			return usecases.Reply[any]{Data: client, Summary: summary, Reference: reference}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: clientsAPIPrefix + "/clients/{clientId}", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientGetAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: clientsPrivateUIPrefix + "/clients/{clientId}/detail", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientGetPrivateUIRoute,
		}),
		usecases.WithRecordScopedPermissions(),
	)
	if err != nil {
		return nil, err
	}
	update, err := usecases.Define(
		clientWriteUseCaseMeta(
			"clients_update_v1", "Update client",
			"Propose an update to specific fields of one authorized client. The change does not run until a member approves this exact proposal.",
			"client.update", "Point-in-time restore from an operator-encrypted backup; no in-app undo.",
			clientUpdate, usecases.OrdinaryAction(), false,
			usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
		),
		func(ctx context.Context, ex usecases.Execution, input clientUpdateUseCaseInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfaceAPI {
				switch input.ExpectedVersion {
				case 0:
					return usecases.Reply[any]{}, apiHTTPProblem{
						status: http.StatusPreconditionRequired, code: "precondition-required",
						detail: "If-Match is required.",
						cause:  fmt.Errorf("%w: If-Match is required", usecases.ErrInvalidInput),
					}
				case -1:
					return usecases.Reply[any]{}, apiHTTPProblem{
						status: http.StatusPreconditionFailed, code: "precondition-failed",
						detail: "The entity tag is invalid or stale.",
						cause:  fmt.Errorf("%w: If-Match is invalid", usecases.ErrInvalidInput),
					}
				}
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				if input.InvalidField != "" {
					return usecases.Reply[any]{}, privateUIProblem{
						status: http.StatusBadRequest, code: "invalid-client-detail-query",
						detail: "The client field is invalid.",
						cause:  fmt.Errorf("%w: unknown client field %q", usecases.ErrInvalidInput, input.InvalidField),
					}
				}
				if input.FieldRoute && input.ExpectedVersion < 1 {
					return usecases.Reply[any]{}, privateUIProblem{
						status: http.StatusBadRequest, code: "invalid-client-detail-query",
						detail: "The client version is invalid.",
						cause:  fmt.Errorf("%w: expectedVersion is required", usecases.ErrInvalidInput),
					}
				}
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				if input.DisplayName == nil && input.Email == nil && input.Phone == nil && input.Notes == nil {
					return usecases.Reply[any]{}, privateUIProblem{
						status: http.StatusBadRequest, code: "invalid-request",
						detail: "The request body is invalid.",
						cause:  fmt.Errorf("%w: at least one changed field is required", usecases.ErrInvalidInput),
					}
				}
			} else if err := validateClientUpdateUseCaseInput(input); err != nil {
				return usecases.Reply[any]{}, clientSurfaceError(ex.Surface, err)
			}
			clientID, err := parseClientIDForSurface(ex.Surface, input.ClientID)
			if err != nil {
				if ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, privateUIProblem{status: http.StatusNotFound, code: "client-not-found", detail: "The requested client is not available.", cause: err}
				}
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			updated, err := s.Update(ctx, ex.Actor, ex.WorkspaceID, clientID, input.ExpectedVersion, UpdateInput{
				DisplayName: input.DisplayName, Email: input.Email, Phone: input.Phone, Notes: input.Notes,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				if ex.Surface == usecases.SurfaceAPI {
					return s.apiClientWriteFailure(ctx, ex, clientID, err)
				}
				if ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, clientPrivateUIDetailError(err)
				}
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			name := strings.TrimSpace(updated.DisplayName)
			if runes := []rune(name); len(runes) > 80 {
				name = string(runes[:80])
			}
			if name == "" {
				name = updated.ID.String()
			}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{
					Data:      apiClientResult{Client: updated},
					Summary:   "Updated client " + name + ".",
					Reference: &usecases.Reference{Type: "client", ID: updated.ID.String()},
				}, nil
			}
			return clientMutationReply(ex, updated, "Updated client "+name+"."), nil
		},
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(clientUpdateUseCaseInput)
			if err := validateClientUpdateUseCaseInput(input); err != nil {
				return nil, err
			}
			raw, err := json.Marshal(assistantClientUpdateArgs{
				ClientID: input.ClientID, ExpectedVersion: input.ExpectedVersion,
				DisplayName: input.DisplayName, Email: input.Email, Phone: input.Phone, Notes: input.Notes,
			})
			if err != nil {
				return nil, err
			}
			return s.assistantProposeUpdateClient(ctx, ex.Actor, ex.WorkspaceID, raw)
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPatch,
			Path: clientsAPIPrefix + "/clients/{clientId}", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientUpdateAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/clients/{clientId}/detail", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientDetailUpdatePrivateUIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/clients/{clientId}/detail/field", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientDetailFieldPrivateUIRoute,
		}),
		usecases.WithRecordScopedPermissions(),
	)
	if err != nil {
		return nil, err
	}
	deleteClient, err := usecases.Define(
		clientWriteUseCaseMeta(
			"clients_delete_v1", "Permanently delete a client",
			"Propose permanently deleting one authorized client, its custom values and linked engagements. The change does not run until a member approves this exact proposal unless a security-approved Unrestricted exception applies.",
			"client.delete", "Permanently removes the client row, custom values and linked engagements. Restoration requires point-in-time restore from an operator-encrypted backup; no in-app undo.",
			clientDelete, usecases.HighRiskAction(usecases.ActionCategoryDestructive), true,
			usecases.SurfaceAssistant, usecases.SurfaceAPI,
		),
		func(ctx context.Context, ex usecases.Execution, input assistantClientDeleteArgs) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfaceMCP {
				// Legacy MCP delete carries no version precondition; the
				// human-approval gate lives in the MCP compat layer.
				clientID, err := ParseClientID(input.ClientID)
				if err != nil {
					return usecases.Reply[any]{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
				}
				if err := s.Delete(ctx, ex.Actor, ex.WorkspaceID, clientID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					return usecases.Reply[any]{}, clientUseCaseError(err)
				}
				return usecases.Reply[any]{
					Data:      useCaseDeletedResult{Deleted: true},
					Summary:   "Permanently deleted client " + clientID.String() + ".",
					Reference: &usecases.Reference{Type: "client", ID: clientID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfaceAPI {
				clientID, _ := parseClientIDForSurface(ex.Surface, input.ClientID)
				if err := s.Delete(ctx, ex.Actor, ex.WorkspaceID, clientID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					return s.apiClientWriteFailure(ctx, ex, clientID, err)
				}
				return usecases.Reply[any]{
					Summary:   "Permanently deleted client " + clientID.String() + ".",
					Reference: &usecases.Reference{Type: "client", ID: clientID.String()},
				}, nil
			}
			if strings.TrimSpace(input.ClientID) == "" || input.ExpectedVersion < 1 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: clientId and expectedVersion are required", usecases.ErrInvalidInput)
			}
			clientID, err := ParseClientID(input.ClientID)
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
			}
			client, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, clientID)
			if err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			if client.Version != input.ExpectedVersion {
				return usecases.Reply[any]{}, fmt.Errorf("%w: client version does not match", workspacetools.ErrPreconditionFailed)
			}
			if err := s.DeleteAtVersion(ctx, ex.Actor, ex.WorkspaceID, clientID, input.ExpectedVersion, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data:      clientDeleteUseCaseResult{ClientID: clientID.String(), Deleted: true},
				Summary:   "Permanently deleted client " + clientID.String() + ".",
				Reference: &usecases.Reference{Type: "client", ID: clientID.String()},
			}, nil
		},
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(assistantClientDeleteArgs)
			if input.ExpectedVersion < 1 || strings.TrimSpace(input.ClientID) == "" {
				return nil, fmt.Errorf("%w: clientId and expectedVersion are required", usecases.ErrInvalidInput)
			}
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			return s.assistantProposeDeleteClient(ctx, ex.Actor, ex.WorkspaceID, raw)
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path: clientsAPIPrefix + "/clients/{clientId}", SuccessStatus: http.StatusNoContent,
			DecodeRequest: decodeClientDeleteAPIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	valuesList, err := usecases.Define(
		clientReadUseCaseMeta("clients_values_list_v1", "List client custom values", "List one authorized client's values for active custom fields.", clientFieldsRead,
			usecases.SurfaceAssistant, usecases.SurfaceAPI),
		func(ctx context.Context, ex usecases.Execution, input clientIDUseCaseInput) (usecases.Reply[clientValuesUseCaseResult], error) {
			clientID, err := parseClientIDForSurface(ex.Surface, input.ClientID)
			if err != nil {
				return usecases.Reply[clientValuesUseCaseResult]{}, clientUseCaseError(err)
			}
			values, err := s.ListValues(ctx, ex.Actor, ex.WorkspaceID, clientID)
			if err != nil {
				return usecases.Reply[clientValuesUseCaseResult]{}, clientSurfaceError(ex.Surface, err)
			}
			return usecases.Reply[clientValuesUseCaseResult]{
				Data:      clientValuesUseCaseResult{Values: values},
				Summary:   fmt.Sprintf("Listed %d custom field value(s).", len(values)),
				Reference: &usecases.Reference{Type: "client", ID: clientID.String()},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: clientsAPIPrefix + "/clients/{clientId}/values", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientValuesListAPIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	timelineList, err := usecases.Define(
		clientReadUseCaseMeta("clients_timeline_list_v1", "List client timeline", "List one bounded page of an authorized client's timeline entries.", clientRead,
			usecases.SurfaceAssistant, usecases.SurfaceAPI),
		func(ctx context.Context, ex usecases.Execution, input clientTimelineListUseCaseInput) (usecases.Reply[any], error) {
			clientID, err := parseClientIDForSurface(ex.Surface, input.ClientID)
			if err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			limit, page := input.Limit, input.Page
			if ex.Surface == usecases.SurfaceAPI {
				if limit == 0 {
					limit = 50
				}
				if page == 0 {
					page = 1
				}
				entries, err := s.ListTimelineEntriesPage(ctx, ex.Actor, ex.WorkspaceID, clientID, limit, page)
				if err != nil {
					return usecases.Reply[any]{}, clientAPIError(err)
				}
				return usecases.Reply[any]{
					Data:      entries,
					Summary:   fmt.Sprintf("Listed %d timeline entr(y/ies).", len(entries)),
					Reference: &usecases.Reference{Type: "client", ID: clientID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfaceMCP {
				// Legacy MCP timeline list is date-ordered with limit 50.
				if limit == 0 {
					limit = 50
				}
				if page == 0 {
					page = 1
				}
				entries, err := s.ListTimelineEntriesPage(ctx, ex.Actor, ex.WorkspaceID, clientID, limit, page)
				if err != nil {
					return usecases.Reply[any]{}, clientUseCaseError(err)
				}
				return usecases.Reply[any]{
					Data:      clientTimelinePageResult{Entries: entries, Page: page},
					Summary:   fmt.Sprintf("Listed %d timeline entr(y/ies).", len(entries)),
					Reference: &usecases.Reference{Type: "client", ID: clientID.String()},
				}, nil
			}
			if limit == 0 {
				limit = 20
			}
			if page == 0 {
				page = 1
			}
			entries, err := s.ListTimelineEntriesNewestPage(ctx, ex.Actor, ex.WorkspaceID, clientID, limit, page)
			if err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data:      clientTimelineListUseCaseResult{Entries: entries, Page: page, Limit: limit},
				Summary:   fmt.Sprintf("Listed %d timeline entr(y/ies).", len(entries)),
				Reference: &usecases.Reference{Type: "client", ID: clientID.String()},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: clientsAPIPrefix + "/clients/{clientId}/timeline", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientTimelineListAPIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	fieldsList, err := usecases.Define(
		clientReadUseCaseMeta("client_fields_list_v1", "List custom fields", "List the workspace's custom field definitions, optionally including archived fields.", clientFieldsRead,
			usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input clientFieldsListUseCaseInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfacePrivateUI {
				view, err := s.privateUIClientFieldsContext(ctx, ex.Actor, ex.WorkspaceID)
				if err != nil {
					return usecases.Reply[any]{}, clientUseCaseError(err)
				}
				return usecases.Reply[any]{
					Data:    view,
					Summary: fmt.Sprintf("Listed %d custom field definition(s).", len(view.Fields)),
				}, nil
			}
			fields, err := s.ListFields(ctx, ex.Actor, ex.WorkspaceID, ListFieldsInput{IncludeArchived: input.IncludeArchived})
			if err != nil {
				return usecases.Reply[any]{}, clientSurfaceError(ex.Surface, err)
			}
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfaceMCP {
				return usecases.Reply[any]{
					Data:    clientFieldListView{Fields: fields},
					Summary: fmt.Sprintf("Listed %d custom field definition(s).", len(fields)),
				}, nil
			}
			summaries := make([]assistantFieldSummary, 0, len(fields))
			for _, field := range fields {
				summaries = append(summaries, assistantFieldSummary{
					ID: field.ID, Label: field.Label, Type: field.Type,
					ArchivedAt: field.ArchivedAt, CreatedAt: field.CreatedAt, UpdatedAt: field.UpdatedAt,
				})
			}
			return usecases.Reply[any]{
				Data:    clientFieldsUseCaseResult{Fields: summaries},
				Summary: fmt.Sprintf("Listed %d custom field definition(s).", len(summaries)),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: clientsAPIPrefix + "/client-fields", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientFieldsListAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: clientsPrivateUIPrefix + "/settings/client-fields", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientFieldsListPrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	batchCreate, err := usecases.Define(
		usecases.Meta{
			ID: "client_fields_batch_create_v1", Version: "v1",
			Title:       "Create client custom field with options",
			Description: "Create one text, number, date, yes/no, or single-choice custom field with its choice options in one atomic operation.",
			Permissions: []identity.Permission{"client_fields:create"}, PrincipalKinds: usecases.UserPrincipalKinds(),
			Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
			AuditAction: "client_field.create", Recovery: "Delete the field if it has no stored values, or archive it to retire it safely.",
			SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
			DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
		},
		func(ctx context.Context, ex usecases.Execution, input clientFieldBatchCreateUseCaseInput) (usecases.Reply[any], error) {
			field, options, err := s.DefineFieldWithOptions(ctx, ex.Actor, ex.WorkspaceID, FieldInput{
				Label: input.Label, Type: input.Type,
			}, input.Options, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data:      clientFieldChangeViewFor(field, options, nil),
				Summary:   "Defined client custom field " + input.Label + ".",
				Reference: &usecases.Reference{Type: "client_field", ID: field.ID.String()},
			}, nil
		},
		usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			input := value.(clientFieldBatchCreateUseCaseInput)
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			return workspacetools.Proposal{
				TargetType: "client_field", TargetSummary: "Define client custom field " + input.Label,
				Consequences:        "Adds one reusable custom-field definition and its options to the workspace; existing clients start with an empty value.",
				PreconditionHash:    "define-client-field-v1",
				PreconditionSummary: "No existing field precondition.",
				Arguments:           raw,
			}, nil
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/settings/client-fields/batch", SuccessStatus: http.StatusCreated,
			DecodeRequest: decodeClientFieldBatchCreatePrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	fieldDelete, err := usecases.Define(
		clientWriteUseCaseMeta(
			"client_fields_delete_v1", "Delete an archived client custom field",
			"Propose permanently deleting one archived client custom field. This clears its values from every client. The change does not run until a member approves this exact proposal unless a security-approved Unrestricted exception applies.",
			"client_field.delete", "Clears the field value from every client and deletes the field definition. Restoration requires point-in-time restore from an operator-encrypted backup; no in-app undo.",
			identity.Permission("client_fields:delete"), usecases.HighRiskAction(usecases.ActionCategoryDestructive), true,
			usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
		),
		func(ctx context.Context, ex usecases.Execution, input clientFieldIDUseCaseInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfaceMCP {
				// Legacy MCP field delete calls the service directly; the
				// assistant pre-read here would refuse write-only callers
				// the legacy tool conceals and processes.
				fieldID, _ := parseFieldIDForSurface(ex.Surface, input.FieldID)
				if err := s.DeleteField(ctx, ex.Actor, ex.WorkspaceID, fieldID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					return usecases.Reply[any]{}, clientUseCaseError(err)
				}
				return usecases.Reply[any]{
					Data:      useCaseDeletedResult{Deleted: true},
					Summary:   "Deleted custom field " + fieldID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field", ID: fieldID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfaceAPI {
				fieldID, _ := parseFieldIDForSurface(ex.Surface, input.FieldID)
				if err := s.DeleteField(ctx, ex.Actor, ex.WorkspaceID, fieldID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					if errors.Is(err, identity.ErrForbidden) {
						return usecases.Reply[any]{}, clientAPIError(err)
					}
					return s.apiFieldWriteFailure(ctx, ex, err)
				}
				return usecases.Reply[any]{
					Summary:   "Deleted custom field " + fieldID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field", ID: fieldID.String()},
				}, nil
			}
			fieldID, err := ParseFieldID(input.FieldID)
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: fieldId is invalid", usecases.ErrInvalidInput)
			}
			if _, err := s.useCaseField(ctx, ex, fieldID); err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			if err := s.DeleteField(ctx, ex.Actor, ex.WorkspaceID, fieldID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      clientFieldChangeViewFor(Field{}, nil, nil),
					Summary:   "Deleted custom field " + fieldID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field", ID: fieldID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfaceMCP {
				return usecases.Reply[any]{
					Data:      useCaseDeletedResult{Deleted: true},
					Summary:   "Deleted custom field " + fieldID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field", ID: fieldID.String()},
				}, nil
			}
			return usecases.Reply[any]{
				Data:      clientFieldDeleteUseCaseResult{FieldID: fieldID.String(), Deleted: true},
				Summary:   "Deleted custom field " + fieldID.String() + ".",
				Reference: &usecases.Reference{Type: "client_field", ID: fieldID.String()},
			}, nil
		},
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(clientFieldIDUseCaseInput)
			if _, err := ParseFieldID(input.FieldID); err != nil {
				return nil, fmt.Errorf("%w: fieldId is invalid", usecases.ErrInvalidInput)
			}
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			return s.assistantProposeDeleteField(ctx, ex.Actor, ex.WorkspaceID, raw)
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path: clientsAPIPrefix + "/client-fields/{fieldId}", SuccessStatus: http.StatusNoContent,
			DecodeRequest: decodeClientFieldIDAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/settings/client-fields/{fieldId}/delete", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientFieldIDPrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	optionsList, err := usecases.Define(
		clientReadUseCaseMeta("client_field_options_list_v1", "List custom field options", "List the choices of one authorized single-choice custom field.", clientFieldsRead,
			usecases.SurfaceAssistant, usecases.SurfaceAPI),
		func(ctx context.Context, ex usecases.Execution, input clientFieldIDUseCaseInput) (usecases.Reply[clientOptionsUseCaseResult], error) {
			fieldID, err := parseFieldIDForSurface(ex.Surface, input.FieldID)
			if err != nil {
				return usecases.Reply[clientOptionsUseCaseResult]{}, clientUseCaseError(err)
			}
			options, err := s.ListOptions(ctx, ex.Actor, ex.WorkspaceID, fieldID)
			if err != nil {
				return usecases.Reply[clientOptionsUseCaseResult]{}, clientSurfaceError(ex.Surface, err)
			}
			return usecases.Reply[clientOptionsUseCaseResult]{
				Data:      clientOptionsUseCaseResult{Options: options},
				Summary:   fmt.Sprintf("Listed %d custom field option(s).", len(options)),
				Reference: &usecases.Reference{Type: "client_field", ID: fieldID.String()},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: clientsAPIPrefix + "/client-fields/{fieldId}/options", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientFieldOptionListAPIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	optionDelete, err := usecases.Define(
		clientWriteUseCaseMeta(
			"client_field_options_delete_v1", "Delete a custom-field choice option",
			"Propose deleting one choice option from a client custom field. This clears that choice from every client holding it. The change does not run until a member approves this exact proposal unless a security-approved Unrestricted exception applies.",
			"client_field_option.delete", "Clears the choice from every client holding it and deletes the option. Restoration requires point-in-time restore from an operator-encrypted backup; no in-app undo.",
			identity.Permission("client_fields:delete"), usecases.HighRiskAction(usecases.ActionCategoryDestructive), true,
			usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI,
		),
		func(ctx context.Context, ex usecases.Execution, input clientOptionDeleteUseCaseInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfaceMCP {
				fieldID, _ := parseFieldIDForSurface(ex.Surface, input.FieldID)
				optionID, _ := parseOptionIDForSurface(ex.Surface, input.OptionID)
				if err := s.DeleteOption(ctx, ex.Actor, ex.WorkspaceID, fieldID, optionID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					return usecases.Reply[any]{}, clientUseCaseError(err)
				}
				return usecases.Reply[any]{
					Data:      useCaseDeletedResult{Deleted: true},
					Summary:   "Deleted custom field option " + optionID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field_option", ID: optionID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfaceAPI {
				fieldID, _ := parseFieldIDForSurface(ex.Surface, input.FieldID)
				optionID, _ := parseOptionIDForSurface(ex.Surface, input.OptionID)
				if err := s.DeleteOption(ctx, ex.Actor, ex.WorkspaceID, fieldID, optionID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
					if errors.Is(err, identity.ErrForbidden) {
						return usecases.Reply[any]{}, clientAPIError(err)
					}
					return s.apiFieldWriteFailure(ctx, ex, err)
				}
				return usecases.Reply[any]{
					Summary:   "Deleted custom field option " + optionID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field_option", ID: optionID.String()},
				}, nil
			}
			fieldID, err := ParseFieldID(input.FieldID)
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: fieldId is invalid", usecases.ErrInvalidInput)
			}
			optionID, err := ParseOptionID(input.OptionID)
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: optionId is invalid", usecases.ErrInvalidInput)
			}
			if _, err := s.useCaseField(ctx, ex, fieldID); err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			options, err := s.ListOptions(ctx, ex.Actor, ex.WorkspaceID, fieldID)
			if err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			found := false
			for _, option := range options {
				if option.ID == optionID {
					found = true
					break
				}
			}
			if !found {
				return usecases.Reply[any]{}, clientUseCaseError(ErrOptionNotFound)
			}
			if err := s.DeleteOption(ctx, ex.Actor, ex.WorkspaceID, fieldID, optionID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[any]{}, clientUseCaseError(err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      clientFieldChangeViewFor(Field{}, nil, nil),
					Summary:   "Deleted custom field option " + optionID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field_option", ID: optionID.String()},
				}, nil
			}
			if ex.Surface == usecases.SurfaceMCP {
				return usecases.Reply[any]{
					Data:      useCaseDeletedResult{Deleted: true},
					Summary:   "Deleted custom field option " + optionID.String() + ".",
					Reference: &usecases.Reference{Type: "client_field_option", ID: optionID.String()},
				}, nil
			}
			return usecases.Reply[any]{
				Data:      clientOptionDeleteUseCaseResult{FieldID: fieldID.String(), OptionID: optionID.String(), Deleted: true},
				Summary:   "Deleted custom field option " + optionID.String() + ".",
				Reference: &usecases.Reference{Type: "client_field_option", ID: optionID.String()},
			}, nil
		},
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(clientOptionDeleteUseCaseInput)
			if _, err := ParseFieldID(input.FieldID); err != nil {
				return nil, fmt.Errorf("%w: fieldId is invalid", usecases.ErrInvalidInput)
			}
			if _, err := ParseOptionID(input.OptionID); err != nil {
				return nil, fmt.Errorf("%w: optionId is invalid", usecases.ErrInvalidInput)
			}
			raw, err := json.Marshal(input)
			if err != nil {
				return nil, err
			}
			return s.assistantProposeDeleteOption(ctx, ex.Actor, ex.WorkspaceID, raw)
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path: clientsAPIPrefix + "/client-fields/{fieldId}/options/{optionId}", SuccessStatus: http.StatusNoContent,
			DecodeRequest: decodeClientFieldOptionDeleteAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: clientsPrivateUIPrefix + "/settings/client-fields/{fieldId}/options/{optionId}/delete", SuccessStatus: http.StatusOK,
			DecodeRequest: decodeClientFieldOptionDeletePrivateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{list, get, update, deleteClient, valuesList, timelineList, fieldsList, batchCreate, fieldDelete, optionsList, optionDelete}, nil
}

func validateClientUpdateUseCaseInput(input clientUpdateUseCaseInput) error {
	if input.FieldRoute {
		if input.ExpectedVersion < 1 || (input.DisplayName == nil && input.Email == nil && input.Phone == nil && input.Notes == nil) {
			return fmt.Errorf("%w: expectedVersion and at least one changed field are required", usecases.ErrInvalidInput)
		}
		return nil
	}
	if input.ExpectedVersion < 1 || (input.DisplayName == nil && input.Email == nil && input.Phone == nil && input.Notes == nil) {
		return fmt.Errorf("%w: expectedVersion and at least one changed field are required", usecases.ErrInvalidInput)
	}
	return nil
}

func (s *Service) useCaseField(ctx context.Context, ex usecases.Execution, fieldID FieldID) (Field, error) {
	fields, err := s.ListFields(ctx, ex.Actor, ex.WorkspaceID, ListFieldsInput{IncludeArchived: true})
	if err != nil {
		return Field{}, clientUseCaseError(err)
	}
	for _, field := range fields {
		if field.ID == fieldID {
			return field, nil
		}
	}
	return Field{}, clientUseCaseError(ErrFieldNotFound)
}
