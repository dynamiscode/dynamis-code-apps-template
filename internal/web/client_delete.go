package web

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) renderClientDeleteConfirmation(writer http.ResponseWriter, request *http.Request, ids []clients.ClientID, back string, bulk bool) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "")
	if !ok {
		return
	}
	if _, err := h.identity.PlanResourceAccess(request.Context(), principal, workspaceID, "clients:delete"); err != nil {
		if _, err := h.identity.PlanOwnerRecoveryAccess(request.Context(), principal, workspaceID, "clients:delete"); err != nil {
			h.renderError(writer, http.StatusForbidden)
			return
		}
	}
	if len(ids) == 0 {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	for _, id := range ids {
		if id == 0 {
			h.renderError(writer, http.StatusBadRequest)
			return
		}
	}
	readPlan, err := h.identity.PlanResourceAccess(request.Context(), principal, workspaceID, "clients:read")
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	unrestricted := false
	if err == nil {
		for _, grant := range readPlan.Grants {
			if len(grant) == 0 {
				unrestricted = true
				break
			}
		}
	}
	if !unrestricted {
		h.renderClientPage(writer, request, http.StatusOK, func(data viewmodel.PageData) templ.Component {
			return clientDeleteNeutralPage(data, h.clientsPath(workspaceID)+"/bulk", ids)
		}, viewmodel.PageData{CSRF: csrf})
		return
	}
	selected := make([]clients.Client, 0, len(ids))
	for _, id := range ids {
		client, err := h.clients.Get(request.Context(), principal, workspaceID, id)
		if err != nil {
			h.clientError(writer, request, err)
			return
		}
		selected = append(selected, client)
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{
		CSRF: csrf, Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		CurrentPath: h.clientsPath(workspaceID), NavPage: "clients", NavSection: "clients",
	}
	action := request.URL.Path
	if !bulk {
		action = clientContextURL(action, request.URL.Query().Get("return"))
	}
	h.renderClientPage(writer, request, http.StatusOK, func(data viewmodel.PageData) templ.Component {
		return clientDeletePage(data, action, back, selected, bulk)
	}, data)
}
