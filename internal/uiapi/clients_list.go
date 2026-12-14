package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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

const clientArchiveFilterField = "archiveStatus"

var clientsBuiltinKinds = map[string]string{
	clients.FieldDisplayName: clients.FieldTypeText,
	clients.FieldEmail:       clients.FieldTypeText,
	clients.FieldPhone:       clients.FieldTypeText,
	clients.FieldNotes:       clients.FieldTypeText,
	clients.FieldCreatedAt:   clients.FieldTypeDate,
	clients.FieldUpdatedAt:   clients.FieldTypeDate,
}

var clientsQueryKeys = map[string]bool{
	"q": true, "sort": true, "order": true, "archived": true,
	"page": true, "limit": true, "match": true, "filter": true,
}

type clientsListQuery struct {
	input   clients.ListInput
	filters []clientFilterJSON
}

func clientsFieldKind(field string, fields []clients.Field) (string, bool) {
	if kind, ok := clientsBuiltinKinds[field]; ok {
		return kind, true
	}
	for _, custom := range fields {
		if custom.ID.String() == field {
			return custom.Type, true
		}
	}
	if field == clientArchiveFilterField {
		return clients.FieldTypeSingleChoice, true
	}
	return "", false
}

func clientsOpsForKind(kind string) []string {
	ops := []string{clients.OpEquals}
	switch kind {
	case clients.FieldTypeNumber, clients.FieldTypeDate:
		ops = append(ops, clients.OpBefore, clients.OpAfter, clients.OpBetween)
	case clients.FieldTypeText:
		ops = append(ops, clients.OpContains)
	}
	return append(ops, clients.OpIsEmpty)
}

func clientsListFail(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusBadRequest, "invalid-clients-query", "The client list selection is invalid.", requestID(r))
}

// parseClientsListQuery mirrors the legacy clientQueryFromValues rules:
// unknown or repeated keys, an order without a sortable field, out-of-range
// paging, and unknown fields, operators, or choices are invalid. The
// clients service revalidates values while listing.
func parseClientsListQuery(w http.ResponseWriter, r *http.Request, fields []clients.Field, choices map[string][]clients.Option) (clientsListQuery, bool) {
	fail := func() (clientsListQuery, bool) { clientsListFail(w, r); return clientsListQuery{}, false }
	query := r.URL.Query()
	for key, entries := range query {
		if !clientsQueryKeys[key] {
			return fail()
		}
		if key != "filter" && len(entries) > 1 {
			return fail()
		}
	}
	out := clientsListQuery{}
	sort := query.Get("sort")
	if sort != "" {
		if _, ok := clientsFieldKind(sort, fields); !ok || sort == clientArchiveFilterField {
			return fail()
		}
	}
	order := query.Get("order")
	if order != "" && order != "asc" && order != "desc" || order == "desc" && sort == "" {
		return fail()
	}
	archived := query.Get("archived")
	if !clients.ValidArchivedSelector(archived) {
		return fail()
	}
	page := 1
	if raw := query.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > clients.MaxListPage {
			return fail()
		}
		page = n
	}
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return fail()
		}
		limit = n
	}
	search := strings.TrimSpace(query.Get("q"))
	if utf8.RuneCountInString(search) > 200 {
		return fail()
	}
	match := query.Get("match")
	if match == "" {
		match = clients.MatchAll
	}
	if match != clients.MatchAll && match != clients.MatchAny {
		return fail()
	}
	input := clients.ListInput{Page: page, Limit: limit, Search: search, Match: match, Archived: archived}
	if sort != "" {
		input.Sort = clients.SortInput{Field: sort, Descending: order == "desc"}
	}
	rawFilters := query["filter"]
	if len(rawFilters) > 20 {
		return fail()
	}
	for _, raw := range rawFilters {
		parts := strings.SplitN(raw, ":", 3)
		if len(parts) != 3 || utf8.RuneCountInString(raw) > 1024 {
			return fail()
		}
		field, op, value := parts[0], parts[1], parts[2]
		kind, known := clientsFieldKind(field, fields)
		if !known {
			return fail()
		}
		allowed := false
		for _, candidate := range clientsOpsForKind(kind) {
			if candidate == op {
				allowed = true
			}
		}
		if !allowed {
			return fail()
		}
		if field == clientArchiveFilterField {
			if archived != "" || op != clients.OpEquals ||
				(value != clients.ArchivedActive && value != clients.ArchivedOnly && value != clients.ArchivedAll) {
				return fail()
			}
			archived = value
			input.Archived = value
		} else if op != clients.OpIsEmpty {
			if !clientsFilterValueValid(field, kind, value, fields, choices) {
				return fail()
			}
			if op == clients.OpBetween {
				between := strings.Split(value, ",")
				if len(between) != 2 || between[0] == "" || between[1] == "" {
					return fail()
				}
			}
			input.Filters = append(input.Filters, clients.FilterInput{Field: field, Op: op, Value: value})
			out.filters = append(out.filters, clientFilterJSON{Field: field, Op: op, Value: value})
		} else {
			input.Filters = append(input.Filters, clients.FilterInput{Field: field, Op: op, Value: value})
			out.filters = append(out.filters, clientFilterJSON{Field: field, Op: op, Value: value})
		}
	}
	if input.Archived == "" {
		input.Archived = clients.ArchivedActive
	}
	out.input = input
	return out, true
}

func clientsFilterValueValid(field, kind, value string, fields []clients.Field, choices map[string][]clients.Option) bool {
	if value == "" {
		return false
	}
	for _, custom := range fields {
		if custom.ID.String() != field {
			continue
		}
		switch custom.Type {
		case clients.FieldTypeYesNo:
			return value == "true" || value == "false"
		case clients.FieldTypeSingleChoice:
			valid := map[string]bool{}
			for _, option := range choices[field] {
				valid[option.ID.String()] = true
			}
			for _, part := range strings.Split(value, ",") {
				if !valid[part] {
					return false
				}
			}
			return true
		}
		return true
	}
	return true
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
	choices := map[string][]clients.Option{}
	fieldJSON := []clientFieldJSON{}
	for _, field := range fields {
		entry := clientFieldJSON{ID: field.ID.String(), Label: field.Label, Type: field.Type, Choices: []clientFieldChoiceJSON{}}
		if field.Type == clients.FieldTypeSingleChoice {
			options, optErr := h.clientsList.ListOptions(ctx, principal, workspaceID, field.ID)
			if optErr != nil && !errors.Is(optErr, identity.ErrForbidden) {
				writeProblem(w, http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", requestID(r))
				return
			}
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
	for _, permission := range []identity.Permission{"clients:create", "clients:update", "clients:archive", "clients:restore", "clients:delete"} {
		_, planErr := h.identity.PlanResourceAccess(ctx, principal, workspaceID, permission)
		if planErr != nil {
			continue
		}
		switch permission {
		case "clients:create":
			result.CanCreate = true
		case "clients:update":
			result.CanUpdate = true
		case "clients:archive":
			result.CanArchive = true
		case "clients:restore":
			result.CanRestore = true
		case "clients:delete":
			result.CanDelete = true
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
