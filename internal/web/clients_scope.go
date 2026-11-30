package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func (h *Handler) clientMutationPrincipal(writer http.ResponseWriter, request *http.Request) (identity.Principal, bool) {
	if err := request.ParseForm(); err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return identity.Principal{}, false
	}
	principal, session, _, ok := h.workspaceSession(writer, request, identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), "")
	if !ok {
		return identity.Principal{}, false
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		h.renderError(writer, http.StatusForbidden)
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) canAttemptClientAction(request *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission) bool {
	_, err := h.identity.PlanResourceAccess(request.Context(), principal, workspaceID, permission)
	return err == nil
}

func (h *Handler) concealClientWriteError(writer http.ResponseWriter, request *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID, clientID clients.ClientID, permission identity.Permission, err error) bool {
	if !errors.Is(err, clients.ErrNotFound) && !errors.Is(err, clients.ErrPreconditionFailed) && !errors.Is(err, identity.ErrForbidden) {
		return false
	}
	if !h.canAttemptClientAction(request, principal, workspaceID, permission) {
		return false
	}
	_, readErr := h.clients.Get(request.Context(), principal, workspaceID, clientID)
	if !errors.Is(readErr, clients.ErrNotFound) && !errors.Is(readErr, identity.ErrForbidden) {
		return false
	}
	h.redirect(writer, request, h.clientsPath(workspaceID)+"/result")
	return true
}

func (h *Handler) redirectClientWrite(writer http.ResponseWriter, request *http.Request, workspaceID identity.WorkspaceID, clientID string, readable bool) {
	destination := h.clientsPath(workspaceID) + "/result"
	if readable {
		destination = clientContextURL(h.clientsPath(workspaceID)+"/"+clientID, request.URL.Query().Get("return"))
	}
	h.redirect(writer, request, destination)
}

func (h *Handler) clientWriteResult(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	_, _, csrf, ok := h.workspaceSession(writer, request, workspaceID, "")
	if !ok {
		return
	}
	h.renderClientPage(writer, request, http.StatusOK, clientWriteResultPage, viewmodel.PageData{CSRF: csrf})
}

func (h *Handler) redirectClientFieldWrite(writer http.ResponseWriter, request *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID) {
	destination := h.clientsPath(workspaceID) + "/result"
	if h.canAttemptClientAction(request, principal, workspaceID, "client_fields:read") {
		destination = h.clientFieldsPath(workspaceID)
	}
	h.redirect(writer, request, destination)
}

func clientDetailHref(data viewmodel.PageData, id string) string {
	href := data.CurrentPath + "/" + id
	if data.ClientReturnQuery != "" {
		href += "?return=" + url.QueryEscape(data.ClientReturnQuery)
	}
	return href
}

func clientContextURL(path, raw string) string {
	if raw == "" || clientReturnHref("/clients", raw) == "/clients" {
		return path
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "return=" + url.QueryEscape(raw)
}

func engagementReturnPath(workspace identity.WorkspaceID, raw string) string {
	if len(raw) > 4096 {
		return ""
	}
	u, err := url.Parse(raw)
	listPath := "/workspaces/" + workspace.String() + "/engagements"
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || (u.Path != listPath && u.Path != listPath+"/due") {
		return ""
	}
	return u.RequestURI()
}

func engagementContextURL(path, raw string) string {
	if raw == "" {
		return path
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "engagement_return=" + url.QueryEscape(raw)
}

func clientTimelineURL(data viewmodel.PageData, page int) string {
	path := data.CurrentPath + "/" + data.Client.ID.String() + "?timeline_page=" + strconv.Itoa(page)
	return clientContextURL(path, data.ClientReturnQuery)
}

func clientReturnHref(path, raw string) string {
	query, err := url.ParseQuery(raw)
	if err != nil || len(raw) > 4096 {
		return path
	}
	for key := range query {
		switch key {
		case "q", "sort", "order", "archived", "limit", "page", "filter", "match", "filter_field", "filter_op", "filter_value", "filter_value_to", "filter_error", listPartKey, listFullKey:
		default:
			return path
		}
	}
	query = cloneClientQuery(query)
	if encoded := query.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}
