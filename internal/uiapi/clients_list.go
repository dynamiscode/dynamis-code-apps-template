package uiapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// Clients list contract (DCS-412): the browser returns only to
// /workspaces/$workspaceId/clients. Go owns the read via
// GET /_internal/ui/v1/workspaces/{workspaceId}/clients (search, filters,
// sort, paging, empty and archived facts, custom fields and values; dates
// arrive as RFC 3339 strings from Go). The gate mirrors the legacy page:
// clients:read is required (403 for a member without it, 404 concealing the
// workspace from a non-member) and the clients service rechecks the read
// plan while listing, so no client data reaches a non-reader. The BFF
// carries no permission rule.

type clientsListService interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input clients.ListInput) (clients.Page, error)
	ListFields(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input clients.ListFieldsInput) ([]clients.Field, error)
	ListOptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID clients.FieldID) ([]clients.Option, error)
	ListOptionsForFields(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldIDs []clients.FieldID) (map[clients.FieldID][]clients.Option, error)
	ListValuesForClients(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientIDs []clients.ClientID) (map[clients.ClientID]map[string]string, error)
	CountArchived(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (int, error)
}

// WithClientsList enables the clients list operation backed by the clients
// service. Without it the operation stays unavailable (404), matching the
// legacy page registration.
func WithClientsList(service clientsListService) Option {
	return func(h *Handler) { h.clientsList = service }
}

type clientItemJSON struct {
	ID                string            `json:"id"`
	DisplayName       string            `json:"displayName"`
	Email             string            `json:"email"`
	Phone             string            `json:"phone"`
	Notes             string            `json:"notes"`
	PossibleDuplicate bool              `json:"possibleDuplicate"`
	ArchivedAt        string            `json:"archivedAt"`
	CreatedAt         string            `json:"createdAt"`
	UpdatedAt         string            `json:"updatedAt"`
	CustomValues      map[string]string `json:"customValues"`
}

type clientFieldChoiceJSON struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type clientFieldJSON struct {
	ID      string                  `json:"id"`
	Label   string                  `json:"label"`
	Type    string                  `json:"type"`
	Choices []clientFieldChoiceJSON `json:"choices"`
}

type clientFilterJSON struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

type clientsContextJSON struct {
	WorkspaceID   int64                       `json:"workspaceId"`
	Locale        string                      `json:"locale"`
	Clients       []clientItemJSON            `json:"clients"`
	Total         int                         `json:"total"`
	TotalAll      int                         `json:"totalAll"`
	Page          int                         `json:"page"`
	Limit         int                         `json:"limit"`
	Archived      string                      `json:"archived"`
	ArchivedCount int                         `json:"archivedCount"`
	Facets        map[string][]facetCountJSON `json:"facets"`
	CanCreate     bool                        `json:"canCreate"`
	CanUpdate     bool                        `json:"canUpdate"`
	CanArchive    bool                        `json:"canArchive"`
	CanRestore    bool                        `json:"canRestore"`
	CanDelete     bool                        `json:"canDelete"`
	Fields        []clientFieldJSON           `json:"fields"`
	Filters       []clientFilterJSON          `json:"filters"`
	Match         string                      `json:"match"`
}

type clientsListQuery struct {
	input   clients.ListInput
	filters []clientFilterJSON
}

func clientsListFail(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusBadRequest, "invalid-clients-query", "The client list selection is invalid.", requestID(r))
}

// parseClientsListQuery reuses the shared list query parser so the screen and
// assistant list references share one set of filter semantics.
func parseClientsListQuery(w http.ResponseWriter, r *http.Request, fields []clients.Field, choices map[string][]clients.Option) (clientsListQuery, bool) {
	parsed, err := clients.ParseListQuery(r.URL.Query(), fields, choices)
	if err != nil {
		clientsListFail(w, r)
		return clientsListQuery{}, false
	}
	out := clientsListQuery{input: parsed.Input}
	for _, filter := range parsed.Filters {
		out.filters = append(out.filters, clientFilterJSON{Field: filter.Field, Op: filter.Op, Value: filter.Value})
	}
	return out, true
}

func (h *Handler) clientsListContext(w http.ResponseWriter, r *http.Request) {
	if h.clientsList == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(ctx, secret, workspaceID, identity.Permission("clients:read"))
	if err != nil {
		status, code := http.StatusNotFound, "clients-not-found"
		if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
			status, code = http.StatusForbidden, "clients-denied"
		}
		writeProblem(w, status, code, "The requested clients are not available.", requestID(r))
		return
	}
	// Custom fields degrade like the legacy page: a reader without
	// client_fields:read sees the common columns only.
	fields, err := h.clientsList.ListFields(ctx, principal, workspaceID, clients.ListFieldsInput{})
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", requestID(r))
		return
	}
	choiceFieldIDs := make([]clients.FieldID, 0, len(fields))
	for _, field := range fields {
		if field.Type == clients.FieldTypeSingleChoice {
			choiceFieldIDs = append(choiceFieldIDs, field.ID)
		}
	}
	optionsByField := map[clients.FieldID][]clients.Option{}
	if len(choiceFieldIDs) > 0 {
		optionsByField, err = h.clientsList.ListOptionsForFields(ctx, principal, workspaceID, choiceFieldIDs)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", requestID(r))
			return
		}
		if err != nil {
			optionsByField = map[clients.FieldID][]clients.Option{}
		}
	}
	choices := map[string][]clients.Option{}
	fieldJSON := []clientFieldJSON{}
	for _, field := range fields {
		entry := clientFieldJSON{ID: field.ID.String(), Label: field.Label, Type: field.Type, Choices: []clientFieldChoiceJSON{}}
		if field.Type == clients.FieldTypeSingleChoice {
			options := optionsByField[field.ID]
			choices[field.ID.String()] = options
			for _, option := range options {
				entry.Choices = append(entry.Choices, clientFieldChoiceJSON{Value: option.ID.String(), Label: option.Label})
			}
		}
		fieldJSON = append(fieldJSON, entry)
	}
	parsed, ok := parseClientsListQuery(w, r, fields, choices)
	if !ok {
		return
	}
	page, err := h.clientsList.List(ctx, principal, workspaceID, parsed.input)
	if errors.Is(err, clients.ErrInvalidQuery) || errors.Is(err, clients.ErrInvalidInput) {
		clientsListFail(w, r)
		return
	}
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusForbidden, "clients-denied", "The requested clients are not available.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", requestID(r))
		return
	}
	all, err := h.clientsList.List(ctx, principal, workspaceID, clients.ListInput{Page: 1, Limit: 1, Archived: clients.ArchivedAll})
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", requestID(r))
		return
	}
	archivedCount, err := h.clientsList.CountArchived(ctx, principal, workspaceID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", requestID(r))
		return
	}
	ids := make([]clients.ClientID, len(page.Clients))
	for i, client := range page.Clients {
		ids[i] = client.ID
	}
	customValues := map[clients.ClientID]map[string]string{}
	if len(ids) > 0 {
		customValues, err = h.clientsList.ListValuesForClients(ctx, principal, workspaceID, ids)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", requestID(r))
			return
		}
		if err != nil {
			customValues = map[clients.ClientID]map[string]string{}
		}
	}
	result := clientsContextJSON{
		WorkspaceID: int64(workspaceID), Locale: txnLocale(h, r, session, workspaceID),
		Clients: []clientItemJSON{}, Total: page.Total, TotalAll: all.Total,
		Page: parsed.input.Page, Limit: parsed.input.Limit, Archived: parsed.input.Archived,
		ArchivedCount: archivedCount, Fields: fieldJSON,
		Facets: facetsJSON(page.Facets, func(entry clients.FacetCount) facetCountJSON {
			return facetCountJSON{Value: entry.Value, Count: entry.Count}
		}),
		Filters: parsed.filters, Match: parsed.input.Match,
	}
	if result.Filters == nil {
		result.Filters = []clientFilterJSON{}
	}
	permissionFacts := []struct {
		permission identity.Permission
		field      *bool
	}{
		{"clients:create", &result.CanCreate},
		{"clients:update", &result.CanUpdate},
		{"clients:archive", &result.CanArchive},
		{"clients:restore", &result.CanRestore},
		{"clients:delete", &result.CanDelete},
	}
	permissions := make([]identity.Permission, len(permissionFacts))
	for i, fact := range permissionFacts {
		permissions[i] = fact.permission
	}
	plans, planErr := h.identity.PlanResourceAccesses(ctx, principal, workspaceID, permissions)
	if planErr != nil {
		plans = map[identity.Permission]identity.ResourceAccessPlan{}
	}
	for _, fact := range permissionFacts {
		if _, ok := plans[fact.permission]; ok {
			*fact.field = true
		}
	}
	for _, client := range page.Clients {
		values := map[string]string{}
		for fieldID, value := range customValues[client.ID] {
			for _, option := range choices[fieldID] {
				if option.ID.String() == value {
					value = option.Label
				}
			}
			values[fieldID] = value
		}
		item := clientItemJSON{
			ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email,
			Phone: client.Phone, Notes: client.Notes, PossibleDuplicate: client.PossibleDuplicate,
			CreatedAt: client.CreatedAt.Format(time.RFC3339), UpdatedAt: client.UpdatedAt.Format(time.RFC3339),
			CustomValues: values,
		}
		if client.ArchivedAt != nil {
			item.ArchivedAt = client.ArchivedAt.Format(time.RFC3339)
		}
		result.Clients = append(result.Clients, item)
	}
	writeJSON(w, http.StatusOK, result)
}
