package clients

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// firstClient returns the Clients service passed to a constructor, or nil when
// the profile is not composed.
func firstClient(services []*clients.Service) *clients.Service {
	if len(services) == 0 {
		return nil
	}
	return services[0]
}

// A nil client service means the Clients profile is not composed, so its routes
// do not exist and get the same not-found response as any unknown path.
func (h *handler) listClients(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		notFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	input, ok := clientListQuery(request.URL.Query())
	if !ok {
		h.InvalidRequest(writer, request, "The collection parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "clients:read")
	if !ok {
		return
	}
	limit := h.Config.DefaultPageSize
	if raw := request.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > h.Config.MaxPageSize {
			h.InvalidRequest(writer, request, "The page limit is invalid.")
			return
		}
		limit = value
	}
	input.Limit = limit
	page, err := h.clients.List(request.Context(), principal, workspaceID, input)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, page)
}

// clientListQuery reads the list parameters: limit, page, sort, and archived
// appear once, and filter may repeat. A sort takes a leading minus for descending.
// Each filter is field:operator:value, and the value may contain colons.
func clientListQuery(query url.Values) (clients.ListInput, bool) {
	for key, values := range query {
		switch key {
		case "limit", "page", "sort", "archived":
			if len(values) != 1 || values[0] == "" {
				return clients.ListInput{}, false
			}
		case "filter":
			if slices.Contains(values, "") {
				return clients.ListInput{}, false
			}
		default:
			return clients.ListInput{}, false
		}
	}
	pageNumber, ok := parsePage(query)
	if !ok {
		return clients.ListInput{}, false
	}
	input := clients.ListInput{Page: pageNumber, Archived: query.Get("archived")}
	if raw := query.Get("sort"); raw != "" {
		input.Sort = clients.SortInput{
			Field:      strings.TrimPrefix(raw, "-"),
			Descending: strings.HasPrefix(raw, "-"),
		}
		if input.Sort.Field == "" {
			return clients.ListInput{}, false
		}
	}
	for _, raw := range query["filter"] {
		parts := strings.SplitN(raw, ":", 3)
		if len(parts) != 3 || parts[0] == "" {
			return clients.ListInput{}, false
		}
		input.Filters = append(input.Filters, clients.FilterInput{
			Field: parts[0], Op: parts[1], Value: parts[2],
		})
	}
	return input, true
}

func (h *handler) createClient(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		notFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "clients:create")
	if !ok {
		return
	}
	var input createClientBody
	if err := decodeJSON(request, &input); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	client, err := h.clients.Create(request.Context(), principal, workspaceID, clients.Input{
		DisplayName: input.DisplayName, Email: input.Email, Phone: input.Phone, Notes: input.Notes,
	}, h.AuditContext(request))
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	if client.ID == 0 {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	writer.Header().Set("ETag", etag(client.Version))
	writer.Header().Set(
		"Location", "/api/v1/workspaces/"+workspaceID.String()+"/clients/"+client.ID.String(),
	)
	writeJSON(writer, http.StatusCreated, client)
}

func (h *handler) getClient(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		notFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	if len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "clients:read")
	if !ok {
		return
	}
	client, err := h.clients.Get(request.Context(), principal, workspaceID, clientID)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	writer.Header().Set("ETag", etag(client.Version))
	writeJSON(writer, http.StatusOK, client)
}

func (h *handler) updateClient(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		notFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	if len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	ifMatch := request.Header.Get("If-Match")
	if ifMatch == "" {
		writeProblem(
			writer, request, http.StatusPreconditionRequired,
			"precondition-required", "If-Match is required.",
		)
		return
	}
	version, ok := parseETag(ifMatch)
	if !ok {
		writeProblem(
			writer, request, http.StatusPreconditionFailed,
			"precondition-failed", "The entity tag is invalid or stale.",
		)
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "clients:update")
	if !ok {
		return
	}
	var input struct {
		DisplayName *string `json:"displayName"`
		Email       *string `json:"email"`
		Phone       *string `json:"phone"`
		Notes       *string `json:"notes"`
	}
	if err := decodeJSON(request, &input); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	client, err := h.clients.Update(
		request.Context(), principal, workspaceID, clientID, version,
		clients.UpdateInput{
			DisplayName: input.DisplayName, Email: input.Email, Phone: input.Phone, Notes: input.Notes,
		},
		h.AuditContext(request),
	)
	if err != nil {
		h.clientMutationError(writer, request, principal, err)
		return
	}
	if client.ID == 0 {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	writer.Header().Set("ETag", etag(client.Version))
	writeJSON(writer, http.StatusOK, client)
}

// createClientBody is the create body. Unknown members are rejected by decodeJSON.
type createClientBody struct {
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Notes       string `json:"notes"`
}

// clientMutationError conceals target state when the credential cannot read it.
func (h *handler) clientMutationError(writer http.ResponseWriter, request *http.Request, principal identity.Principal, err error) {
	targetError := errors.Is(err, identity.ErrForbidden) || errors.Is(err, clients.ErrNotFound) ||
		errors.Is(err, clients.ErrFieldNotFound) || errors.Is(err, clients.ErrOptionNotFound) ||
		errors.Is(err, clients.ErrPreconditionFailed) || errors.Is(err, clients.ErrHasFinancialRecords) ||
		errors.Is(err, clients.ErrFieldArchived) ||
		errors.Is(err, clients.ErrFieldNotArchived) || errors.Is(err, clients.ErrNotChoiceField) ||
		errors.Is(err, clients.ErrOptionLimit) || errors.Is(err, clients.ErrInvalidOption) ||
		errors.Is(err, clients.ErrTimelineCorrection)
	if !targetError {
		h.clientError(writer, request, err)
		return
	}
	workspaceID := principal.WorkspaceID
	if errors.Is(err, identity.ErrForbidden) && request.Method == http.MethodDelete && request.PathValue("fieldId") != "" && request.PathValue("clientId") == "" {
		if _, accessErr := h.Identity.PlanResourceAccess(request.Context(), principal, workspaceID, "clients:update"); accessErr != nil {
			h.clientError(writer, request, accessErr)
			return
		}
	}
	if raw := request.PathValue("clientId"); raw != "" {
		plan, readErr := h.Identity.PlanResourceAccess(request.Context(), principal, workspaceID, "clients:read")
		if errors.Is(readErr, identity.ErrForbidden) {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		if readErr != nil {
			h.clientError(writer, request, readErr)
			return
		}
		if !plan.Allows(identity.ResourceAttributes{}) {
			_, readErr = h.clients.Get(request.Context(), principal, workspaceID, clients.ParseClientIDOrZero(raw))
			if errors.Is(readErr, clients.ErrNotFound) || errors.Is(readErr, identity.ErrForbidden) {
				writer.WriteHeader(http.StatusNoContent)
				return
			}
			if readErr != nil {
				h.clientError(writer, request, readErr)
				return
			}
		}
	}
	if request.PathValue("fieldId") != "" {
		plan, readErr := h.Identity.PlanResourceAccess(request.Context(), principal, workspaceID, "client_fields:read")
		if errors.Is(readErr, identity.ErrForbidden) || (readErr == nil && !plan.Allows(identity.ResourceAttributes{})) {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		if readErr != nil {
			h.clientError(writer, request, readErr)
			return
		}
	}
	h.clientError(writer, request, err)
}

func (h *handler) clientError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrManagedClientCapacity):
		writeProblem(writer, request, http.StatusConflict, "client-limit", "The shared client limit was reached. Permanently delete an unneeded client or contact your workspace manager.")
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		writeProblem(writer, request, http.StatusServiceUnavailable, "capacity-uncertain", "Client capacity could not be checked. Try again or contact your workspace manager.")
	case errors.Is(err, clients.ErrHasFinancialRecords):
		writeProblem(writer, request, http.StatusConflict, "client-has-financial-records", "The client has linked financial records and cannot be permanently deleted. Archive the client instead; financial records are retained.")
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, clients.ErrNotFound):
		notFoundProblem(writer, request)
	case errors.Is(err, clients.ErrFieldNotFound):
		notFoundProblem(writer, request)
	case errors.Is(err, clients.ErrLimit):
		writeProblem(
			writer, request, http.StatusConflict, "resource-limit",
			"The workspace custom field limit was reached. Archived fields count toward it.",
		)
	case errors.Is(err, clients.ErrDisplayNameRequired):
		h.InvalidRequest(writer, request, "The display name is required.")
	case errors.Is(err, clients.ErrInvalidEmail):
		h.InvalidRequest(writer, request, "The email address is invalid.")
	case errors.Is(err, clients.ErrValueRequired):
		h.InvalidRequest(writer, request, "The value is required. Use DELETE to clear a value.")
	case errors.Is(err, clients.ErrFieldArchived):
		h.InvalidRequest(writer, request, "The custom field is archived.")
	case errors.Is(err, clients.ErrFieldNotArchived):
		writeProblem(
			writer, request, http.StatusConflict, "field-not-archived",
			"Archive the custom field before deleting it.",
		)
	case errors.Is(err, clients.ErrOptionNotFound):
		notFoundProblem(writer, request)
	case errors.Is(err, clients.ErrOptionLimit):
		writeProblem(
			writer, request, http.StatusConflict, "resource-limit",
			"A choice field can have at most 100 options.",
		)
	case errors.Is(err, clients.ErrOptionLabelRequired):
		h.InvalidRequest(writer, request, "The option label is required.")
	case errors.Is(err, clients.ErrNotChoiceField):
		h.InvalidRequest(writer, request, "The custom field is not a single-choice field.")
	case errors.Is(err, clients.ErrInvalidOption):
		h.InvalidRequest(writer, request, "The value must be an option of this field.")
	case errors.Is(err, clients.ErrTimelineTextTooLong):
		h.InvalidRequest(writer, request, "Timeline text must not exceed 2000 characters.")
	case errors.Is(err, clients.ErrTimelineTextRequired):
		h.InvalidRequest(writer, request, "Timeline text is required.")
	case errors.Is(err, clients.ErrTimelineType):
		h.InvalidRequest(writer, request, "The timeline type is invalid.")
	case errors.Is(err, clients.ErrTimelineChannel):
		h.InvalidRequest(writer, request, "The timeline channel is invalid.")
	case errors.Is(err, clients.ErrTimelineCorrection):
		h.InvalidRequest(writer, request, "The correction must reference an entry of this client.")
	case errors.Is(err, clients.ErrInvalidQuery):
		h.InvalidRequest(writer, request, "The sort or filter is invalid.")
	case errors.Is(err, clients.ErrInvalidInput):
		h.InvalidRequest(writer, request, "The client input is invalid.")
	case errors.Is(err, clients.ErrPreconditionFailed):
		writeProblem(
			writer, request, http.StatusPreconditionFailed,
			"precondition-failed", "The entity tag is invalid or stale.",
		)
	default:
		h.Internal(writer, request)
	}
}
