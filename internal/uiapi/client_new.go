package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// New client contract (DCS-413): the browser returns only to
// /workspaces/$workspaceId/clients/new. Go owns the page facts via
// GET /_internal/ui/v1/workspaces/{workspaceId}/clients/new (clients:create
// gate, plus clients:read and workspace:update facts for the back link and
// fields link, matching the legacy page) and the session + CSRF
// POST on the same path through the clients service Create. The service
// rechecks clients:create, validates the common fields, and computes the
// possible-duplicate flag Go-side; a create-only writer receives an empty
// client id, matching the legacy write-only result destination. The read
// also returns the workspace custom-field facts from Go (client_fields:read
// gated, concealed otherwise); the legacy create form carries no
// custom-field inputs (values are set on the detail page), so none are
// accepted here.

type clientCreateService interface {
	Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input appclients.Input, audit identity.AuditContext) (appclients.Client, error)
	ListFields(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input appclients.ListFieldsInput) ([]appclients.Field, error)
}

// WithNewClient enables the new-client operations backed by the clients
// service. Without it the operations stay unavailable (404), matching the
// legacy page registration.
func WithNewClient(service clientCreateService) Option {
	return func(h *Handler) { h.newClient = service }
}

type newClientFieldJSON struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Type  string `json:"type"`
}

type newClientContextJSON struct {
	WorkspaceID     int64                `json:"workspaceId"`
	CanReadClients  bool                 `json:"canReadClients"`
	CanManageFields bool                 `json:"canManageFields"`
	Fields          []newClientFieldJSON `json:"fields"`
}

type createdClientJSON struct {
	ID                string `json:"id"`
	DisplayName       string `json:"displayName"`
	Email             string `json:"email"`
	Phone             string `json:"phone"`
	Notes             string `json:"notes"`
	PossibleDuplicate bool   `json:"possibleDuplicate"`
}

type createClientResultJSON struct {
	Client createdClientJSON `json:"client"`
}

type createClientInput struct {
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Notes       string `json:"notes"`
}

func (h *Handler) newClientActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, "clients:create")
	if err != nil {
		writeProblem(w, http.StatusForbidden, "new-client-denied", "The requested client action is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) newClientContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.newClientActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	_, readErr := h.identity.Authorize(r.Context(), session.UserID, workspaceID, "clients:read")
	// Custom-field facts come from Go, gated by the service on
	// client_fields:read; a creator without it sees no fields, matching
	// the legacy page which never exposed them on the create form.
	fields := []newClientFieldJSON{}
	if listed, err := h.newClient.ListFields(r.Context(), principal, workspaceID, appclients.ListFieldsInput{}); err == nil {
		for _, field := range listed {
			fields = append(fields, newClientFieldJSON{ID: field.ID.String(), Label: field.Label, Type: field.Type})
		}
	}
	writeJSON(w, http.StatusOK, newClientContextJSON{
		WorkspaceID:     int64(workspaceID),
		CanReadClients:  readErr == nil,
		CanManageFields: principal.Permissions[identity.WorkspaceUpdate],
		Fields:          fields,
	})
}

func writeNewClientFields(w http.ResponseWriter, r *http.Request, code, detail string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	body := map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": detail,
		"instance": "urn:request:" + requestID(r), "code": code, "requestId": requestID(r),
	}
	if fields != nil {
		body["fields"] = fields
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (h *Handler) newClientProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, appclients.ErrDisplayNameRequired):
		writeNewClientFields(w, r, "client-invalid", "Check the highlighted fields, then try again.", map[string]string{"displayName": "The display name is required."})
	case errors.Is(err, appclients.ErrInvalidEmail):
		writeNewClientFields(w, r, "client-invalid", "Check the highlighted fields, then try again.", map[string]string{"email": "The email address is invalid."})
	case errors.Is(err, appclients.ErrInvalidInput):
		writeNewClientFields(w, r, "client-invalid", "The client values are invalid.", nil)
	case errors.Is(err, identity.ErrManagedClientCapacity):
		writeNewClientFields(w, r, "client-capacity", "The managed workspace client limit is reached.", nil)
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		writeNewClientFields(w, r, "client-capacity-uncertain", "The managed workspace client limit cannot be checked right now.", nil)
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "new-client-denied", "The requested client action is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "client-failed", "Unable to create the client.", requestID(r))
	}
}

func (h *Handler) createNewClient(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.newClientActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input createClientInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	client, err := h.newClient.Create(r.Context(), principal, workspaceID, appclients.Input{
		DisplayName: input.DisplayName, Email: input.Email, Phone: input.Phone, Notes: input.Notes,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.newClientProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, createClientResultJSON{Client: createdClientJSON{
		ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email,
		Phone: client.Phone, Notes: client.Notes, PossibleDuplicate: client.PossibleDuplicate,
	}})
}
