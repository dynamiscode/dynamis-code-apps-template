package web

import (
	"errors"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"net/http"
)

func (h *Handler) clientFieldsPath(workspaceID identity.WorkspaceID) string {
	return "/workspaces/" + workspaceID.String() + "/client-fields"
}

type clientOptionError struct {
	fieldID clients.FieldID
	label   string
	key     string
}

func (h *Handler) clientFieldList(writer http.ResponseWriter, request *http.Request) {
	h.renderClientFieldList(writer, request, http.StatusOK, "", clients.FieldInput{}, clientOptionError{})
}

// renderClientFieldList shows every field, archived ones included, so owners and
// admins can restore them. Forms appear only to principals with WorkspaceUpdate.
func (h *Handler) renderClientFieldList(
	writer http.ResponseWriter,
	request *http.Request,
	status int,
	errorKey string,
	draft clients.FieldInput,
	optionError clientOptionError,
) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "")
	if !ok {
		return
	}
	canRead := h.canAttemptClientAction(request, principal, workspaceID, "client_fields:read")
	canCreate := h.canAttemptClientAction(request, principal, workspaceID, "client_fields:create")
	if !canRead && !canCreate {
		if request.Method == http.MethodPost && status >= http.StatusBadRequest {
			h.renderError(writer, status)
		} else {
			h.renderError(writer, http.StatusForbidden)
		}
		return
	}
	var fields []clients.Field
	var err error
	if canRead {
		fields, err = h.clients.ListFields(request.Context(), principal, workspaceID, clients.ListFieldsInput{IncludeArchived: true})
		if err != nil {
			h.clientError(writer, request, err)
			return
		}
	}
	rows, err := h.clientFieldRows(request, principal, workspaceID, fields)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	optionErrorMatched := false
	for i := range rows {
		if optionError.key != "" && rows[i].ID == optionError.fieldID {
			rows[i].OptionDraft = optionError.label
			rows[i].OptionErrorKey = optionError.key
			optionErrorMatched = true
			break
		}
	}
	if optionError.key != "" && !optionErrorMatched {
		errorKey = optionError.key
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	h.renderClientFieldsTempl(writer, request, status, viewmodel.PageData{
		Title: "Custom fields", ErrorKey: errorKey, CSRF: csrf,
		Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		NavPage: "clients", NavSection: "clients",
		CurrentPath:            h.clientFieldsPath(workspaceID),
		ClientFields:           rows,
		CanReadClientFields:    canRead,
		CanCreateClientFields:  canCreate,
		CanArchiveClientFields: h.canAttemptClientAction(request, principal, workspaceID, "client_fields:archive"),
		CanRestoreClientFields: h.canAttemptClientAction(request, principal, workspaceID, "client_fields:restore"),
		CanDeleteClientFields:  h.canAttemptClientAction(request, principal, workspaceID, "client_fields:delete") && h.canAttemptClientAction(request, principal, workspaceID, "clients:update"),
		FieldDraft:             draft,
		FieldsPath:             h.clientFieldsPath(workspaceID),
	})
}

func (h *Handler) renderClientFieldsTempl(writer http.ResponseWriter, request *http.Request, status int, data viewmodel.PageData) {
	data.FilesEnabled = h.filesEnabled
	data.ClientsEnabled = h.clients != nil
	data.SingleWorkspace = h.workspaceMode == config.WorkspaceModeSingle
	h.localizePage(writer, &data)
	data.Title = data.T("clients.fields_title")
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = clientFieldsPage(data).Render(request.Context(), writer)
}

func (h *Handler) createClientField(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	draft := clients.FieldInput{Label: request.FormValue("label"), Type: request.FormValue("type")}
	_, err := h.clients.DefineField(request.Context(), principal, workspaceID, draft, auditContext(request))
	if err != nil {
		if errors.Is(err, clients.ErrLimit) {
			h.renderClientFieldList(writer, request, http.StatusConflict, "clients.error_field_limit", draft, clientOptionError{})
			return
		}
		if errors.Is(err, clients.ErrInvalidInput) {
			h.renderClientFieldList(writer, request, http.StatusUnprocessableEntity, "clients.error_field_label", draft, clientOptionError{})
			return
		}
		h.clientError(writer, request, err)
		return
	}
	h.redirectClientFieldWrite(writer, request, principal, workspaceID)
}

func (h *Handler) archiveClientField(writer http.ResponseWriter, request *http.Request) {
	h.changeClientField(writer, request, true)
}

func (h *Handler) restoreClientField(writer http.ResponseWriter, request *http.Request) {
	h.changeClientField(writer, request, false)
}

func (h *Handler) changeClientField(writer http.ResponseWriter, request *http.Request, archive bool) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fieldID := clients.ParseFieldIDOrZero(request.PathValue("fieldId"))
	var err error
	if archive {
		_, err = h.clients.ArchiveField(request.Context(), principal, workspaceID, fieldID, auditContext(request))
	} else {
		_, err = h.clients.RestoreField(request.Context(), principal, workspaceID, fieldID, auditContext(request))
	}
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	h.redirectClientFieldWrite(writer, request, principal, workspaceID)
}

// deleteClientField permanently deletes an archived field. An active field is
// refused on the page, so the owner archives it first.
func (h *Handler) deleteClientField(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fieldID := clients.ParseFieldIDOrZero(request.PathValue("fieldId"))
	if request.FormValue("confirm_delete") != "yes" {
		for _, permission := range []identity.Permission{"client_fields:delete", "clients:update"} {
			if _, err := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, permission); err != nil {
				h.renderError(writer, http.StatusForbidden)
				return
			}
		}
		h.renderClientFieldList(writer, request, http.StatusUnprocessableEntity, "clients.delete_field_confirm", clients.FieldInput{}, clientOptionError{})
		return
	}
	err := h.clients.DeleteField(request.Context(), principal, workspaceID, fieldID, auditContext(request))
	if errors.Is(err, clients.ErrFieldNotArchived) {
		h.renderClientFieldList(writer, request, http.StatusConflict, "clients.error_field_not_archived", clients.FieldInput{}, clientOptionError{})
		return
	}
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	h.redirectClientFieldWrite(writer, request, principal, workspaceID)
}
