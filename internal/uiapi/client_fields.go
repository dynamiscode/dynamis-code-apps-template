package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// clientFieldService is the slice of the legacy clients service the private
// UI adapter drives. Every method re-authorizes its client_fields permission
// (and clients:update for permanent deletes) inside its own transaction, so
// the in-use protections stay Go-side: DeleteField refuses an active field,
// AddOption refuses an archived field, and limits refuse over-cap creates.
type clientFieldService interface {
	ListFields(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input clients.ListFieldsInput) ([]clients.Field, error)
	ListOptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID clients.FieldID) ([]clients.Option, error)
	DefineField(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input clients.FieldInput, audit identity.AuditContext) (clients.Field, error)
	DefineFieldWithOptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input clients.FieldInput, optionLabels []string, audit identity.AuditContext) (clients.Field, []clients.Option, error)
	ArchiveField(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID clients.FieldID, audit identity.AuditContext) (clients.Field, error)
	RestoreField(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID clients.FieldID, audit identity.AuditContext) (clients.Field, error)
	DeleteField(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID clients.FieldID, audit identity.AuditContext) error
	AddOption(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID clients.FieldID, label string, audit identity.AuditContext) (clients.Option, error)
	DeleteOption(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID clients.FieldID, optionID clients.OptionID, audit identity.AuditContext) error
}

// WithClientFields enables the client-field settings operations backed by
// the clients service. Without it the operations stay unavailable (404),
// matching the legacy page registration.
func WithClientFields(service clientFieldService) Option {
	return func(h *Handler) { h.clientFields = service }
}

const (
	permissionClientFieldsRead    identity.Permission = "client_fields:read"
	permissionClientFieldsCreate  identity.Permission = "client_fields:create"
	permissionClientFieldsArchive identity.Permission = "client_fields:archive"
	permissionClientFieldsRestore identity.Permission = "client_fields:restore"
	permissionClientFieldsDelete  identity.Permission = "client_fields:delete"
	permissionClientsUpdate       identity.Permission = "clients:update"
)

type clientSettingsOptionJSON struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type clientSettingsFieldJSON struct {
	ID       string                     `json:"id"`
	Label    string                     `json:"label"`
	Type     string                     `json:"type"`
	Archived bool                       `json:"archived"`
	Options  []clientSettingsOptionJSON `json:"options"`
}

type clientSettingsContextJSON struct {
	WorkspaceID int64                     `json:"workspaceId"`
	CanRead     bool                      `json:"canRead"`
	CanCreate   bool                      `json:"canCreate"`
	CanArchive  bool                      `json:"canArchive"`
	CanRestore  bool                      `json:"canRestore"`
	CanDelete   bool                      `json:"canDelete"`
	Fields      []clientSettingsFieldJSON `json:"fields"`
}

func clientFieldOptionItem(option clients.Option) clientSettingsOptionJSON {
	return clientSettingsOptionJSON{ID: option.ID.String(), Label: option.Label}
}

func clientFieldItem(field clients.Field, options []clients.Option) clientSettingsFieldJSON {
	items := []clientSettingsOptionJSON{}
	for _, option := range options {
		items = append(items, clientFieldOptionItem(option))
	}
	return clientSettingsFieldJSON{ID: field.ID.String(), Label: field.Label, Type: field.Type, Archived: field.ArchivedAt != nil, Options: items}
}

// writeClientFieldFields writes the 422 problem carrying the Go message for
// the label field, mirroring the legacy field/option-invalid alerts.
func writeClientFieldFields(w http.ResponseWriter, r *http.Request, code, message string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.",
		"instance": "urn:request:" + requestID(r), "code": code, "requestId": requestID(r),
		"fields": map[string]string{"label": message},
	})
}

func (h *Handler) clientFieldProblem(w http.ResponseWriter, r *http.Request, err error, option bool) {
	switch {
	case errors.Is(err, clients.ErrLimit):
		writeProblem(w, http.StatusConflict, "field-limit", "The custom field limit is reached. Archived fields count toward it.", requestID(r))
	case errors.Is(err, clients.ErrOptionLimit):
		writeProblem(w, http.StatusConflict, "option-limit", "A single-choice field can have at most 100 options. Delete one to add another.", requestID(r))
	case errors.Is(err, clients.ErrFieldNotArchived):
		writeProblem(w, http.StatusConflict, "field-not-archived", "Archive the custom field before deleting it.", requestID(r))
	case errors.Is(err, clients.ErrFieldArchived):
		writeProblem(w, http.StatusConflict, "field-archived", "This custom field is archived.", requestID(r))
	case errors.Is(err, clients.ErrNotChoiceField):
		writeClientFieldFields(w, r, "option-invalid", "Enter an option label of up to 100 characters.")
	case errors.Is(err, clients.ErrInvalidInput):
		if option {
			writeClientFieldFields(w, r, "option-invalid", "Enter an option label of up to 100 characters.")
		} else {
			writeClientFieldFields(w, r, "field-invalid", "Enter a field label of up to 100 characters.")
		}
	case errors.Is(err, clients.ErrFieldNotFound), errors.Is(err, clients.ErrOptionNotFound), errors.Is(err, clients.ErrInvalidFieldID), errors.Is(err, clients.ErrInvalidOptionID):
		writeProblem(w, http.StatusNotFound, "field-not-found", "The custom field was not found.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "fields-denied", "The requested custom field action is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "field-not-found", "The custom field was not found.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "field-failed", "Unable to complete the custom field request.", requestID(r))
	}
}

func (h *Handler) clientFieldActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "fields-denied", "The requested custom field action is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) clientFieldsAudit(r *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
}

// clientFieldsContext serves the legacy client-fields read: every field,
// archived included, loads only for readers (with each single-choice
// field's options attached), and a create-only editor sees the form with
// no list, matching the legacy page.
func (h *Handler) clientFieldsContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var principal identity.Principal
	canRead, canCreate, canArchive, canRestore, canDelete, canUpdateClients := false, false, false, false, false, false
	for _, fact := range []struct {
		permission identity.Permission
		grant      *bool
	}{
		{permissionClientFieldsRead, &canRead},
		{permissionClientFieldsCreate, &canCreate},
		{permissionClientFieldsArchive, &canArchive},
		{permissionClientFieldsRestore, &canRestore},
		{permissionClientFieldsDelete, &canDelete},
		{permissionClientsUpdate, &canUpdateClients},
	} {
		if authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, fact.permission); err == nil {
			*fact.grant = true
			principal = authorized
		}
	}
	if !canRead && !canCreate {
		writeProblem(w, http.StatusForbidden, "fields-denied", "The requested custom field action is not available.", requestID(r))
		return
	}
	fields := []clientSettingsFieldJSON{}
	if canRead {
		listed, err := h.clientFields.ListFields(ctx, principal, workspaceID, clients.ListFieldsInput{IncludeArchived: true})
		if err != nil {
			h.clientFieldProblem(w, r, err, false)
			return
		}
		for _, field := range listed {
			var options []clients.Option
			if field.Type == clients.FieldTypeSingleChoice {
				options, err = h.clientFields.ListOptions(ctx, principal, workspaceID, field.ID)
				if err != nil {
					h.clientFieldProblem(w, r, err, false)
					return
				}
			}
			fields = append(fields, clientFieldItem(field, options))
		}
	}
	writeJSON(w, http.StatusOK, clientSettingsContextJSON{
		WorkspaceID: int64(workspaceID),
		CanRead:     canRead, CanCreate: canCreate, CanArchive: canArchive, CanRestore: canRestore,
		CanDelete: canDelete && canUpdateClients, Fields: fields,
	})
}

type clientSettingsChangeResultJSON struct {
	Field  *clientSettingsFieldJSON  `json:"field"`
	Option *clientSettingsOptionJSON `json:"option"`
	Saved  bool                      `json:"saved"`
}

// clientFieldMutation probes session + CSRF + the operation permission
// once, returning the authorized principal for the service call.
func (h *Handler) clientFieldMutation(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, false
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	principal, ok := h.clientFieldActor(w, r, session, workspaceID, permission)
	if !ok {
		return identity.Principal{}, 0, false
	}
	return principal, workspaceID, true
}

// writeClientFieldResult carries the field/option only when the caller can
// read it; a writer without read gets the same blind success the legacy
// services returned (an empty field) and the write-result page showed.
func (h *Handler) writeClientFieldResult(w http.ResponseWriter, r *http.Request, actor identity.Principal, workspaceID identity.WorkspaceID, status int, field clients.Field, option *clients.Option) {
	h.writeClientFieldResultWithOptions(w, r, actor, workspaceID, status, field, nil, option)
}

// writeClientFieldResultWithOptions is writeClientFieldResult with the
// batch-created options attached to the field item; concealment is the
// same: without client_fields:read nothing of the write is carried back.
func (h *Handler) writeClientFieldResultWithOptions(w http.ResponseWriter, r *http.Request, actor identity.Principal, workspaceID identity.WorkspaceID, status int, field clients.Field, options []clients.Option, option *clients.Option) {
	result := clientSettingsChangeResultJSON{Saved: true}
	if _, err := h.identity.Authorize(r.Context(), actor.UserID, workspaceID, permissionClientFieldsRead); err == nil {
		if field.ID != 0 {
			item := clientFieldItem(field, options)
			result.Field = &item
		}
		if option != nil && option.ID != 0 {
			item := clientFieldOptionItem(*option)
			result.Option = &item
		}
	}
	writeJSON(w, status, result)
}

func (h *Handler) createClientField(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.clientFieldMutation(w, r, permissionClientFieldsCreate)
	if !ok {
		return
	}
	var input struct {
		Label string `json:"label"`
		Type  string `json:"type"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	field, err := h.clientFields.DefineField(r.Context(), principal, workspaceID, clients.FieldInput{Label: input.Label, Type: input.Type}, h.clientFieldsAudit(r))
	if err != nil {
		h.clientFieldProblem(w, r, err, false)
		return
	}
	h.writeClientFieldResult(w, r, principal, workspaceID, http.StatusCreated, field, nil)
}

// createClientFieldBatch creates one field and its options atomically. The
// request carries the option labels as strings; the response reuses the
// change-result envelope, with the created options nested under field.
func (h *Handler) createClientFieldBatch(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.clientFieldMutation(w, r, permissionClientFieldsCreate)
	if !ok {
		return
	}
	var input struct {
		Label   string   `json:"label"`
		Type    string   `json:"type"`
		Options []string `json:"options"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	field, options, err := h.clientFields.DefineFieldWithOptions(r.Context(), principal, workspaceID, clients.FieldInput{Label: input.Label, Type: input.Type}, input.Options, h.clientFieldsAudit(r))
	if err != nil {
		h.clientFieldProblem(w, r, err, errors.Is(err, clients.ErrOptionLabelRequired))
		return
	}
	h.writeClientFieldResultWithOptions(w, r, principal, workspaceID, http.StatusCreated, field, options, nil)
}

func (h *Handler) changeClientField(w http.ResponseWriter, r *http.Request, archive bool) {
	fieldID, err := clients.ParseFieldID(r.PathValue("fieldId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-field", "The custom field selection is invalid.", requestID(r))
		return
	}
	permission := permissionClientFieldsRestore
	if archive {
		permission = permissionClientFieldsArchive
	}
	principal, workspaceID, ok := h.clientFieldMutation(w, r, permission)
	if !ok {
		return
	}
	var body struct{}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	var field clients.Field
	if archive {
		field, err = h.clientFields.ArchiveField(r.Context(), principal, workspaceID, fieldID, h.clientFieldsAudit(r))
	} else {
		field, err = h.clientFields.RestoreField(r.Context(), principal, workspaceID, fieldID, h.clientFieldsAudit(r))
	}
	if err != nil {
		h.clientFieldProblem(w, r, err, false)
		return
	}
	h.writeClientFieldResult(w, r, principal, workspaceID, http.StatusOK, field, nil)
}

func (h *Handler) archiveClientField(w http.ResponseWriter, r *http.Request) {
	h.changeClientField(w, r, true)
}

func (h *Handler) restoreClientField(w http.ResponseWriter, r *http.Request) {
	h.changeClientField(w, r, false)
}

func (h *Handler) deleteClientField(w http.ResponseWriter, r *http.Request) {
	fieldID, err := clients.ParseFieldID(r.PathValue("fieldId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-field", "The custom field selection is invalid.", requestID(r))
		return
	}
	principal, workspaceID, ok := h.clientFieldMutation(w, r, permissionClientFieldsDelete)
	if !ok {
		return
	}
	var body struct{}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	if err := h.clientFields.DeleteField(r.Context(), principal, workspaceID, fieldID, h.clientFieldsAudit(r)); err != nil {
		h.clientFieldProblem(w, r, err, false)
		return
	}
	h.writeClientFieldResult(w, r, principal, workspaceID, http.StatusOK, clients.Field{}, nil)
}

func (h *Handler) createClientFieldOption(w http.ResponseWriter, r *http.Request) {
	fieldID, err := clients.ParseFieldID(r.PathValue("fieldId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-field", "The custom field selection is invalid.", requestID(r))
		return
	}
	principal, workspaceID, ok := h.clientFieldMutation(w, r, permissionClientFieldsCreate)
	if !ok {
		return
	}
	var input struct {
		Label string `json:"label"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	option, err := h.clientFields.AddOption(r.Context(), principal, workspaceID, fieldID, input.Label, h.clientFieldsAudit(r))
	if err != nil {
		h.clientFieldProblem(w, r, err, true)
		return
	}
	h.writeClientFieldResult(w, r, principal, workspaceID, http.StatusCreated, clients.Field{}, &option)
}

func (h *Handler) deleteClientFieldOption(w http.ResponseWriter, r *http.Request) {
	fieldID, err := clients.ParseFieldID(r.PathValue("fieldId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-field", "The custom field selection is invalid.", requestID(r))
		return
	}
	optionID, err := clients.ParseOptionID(r.PathValue("optionId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-field", "The custom field selection is invalid.", requestID(r))
		return
	}
	principal, workspaceID, ok := h.clientFieldMutation(w, r, permissionClientFieldsDelete)
	if !ok {
		return
	}
	var body struct{}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	if err := h.clientFields.DeleteOption(r.Context(), principal, workspaceID, fieldID, optionID, h.clientFieldsAudit(r)); err != nil {
		h.clientFieldProblem(w, r, err, true)
		return
	}
	h.writeClientFieldResult(w, r, principal, workspaceID, http.StatusOK, clients.Field{}, nil)
}
