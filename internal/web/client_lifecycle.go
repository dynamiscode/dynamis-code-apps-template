package web

import (
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
)

func (h *Handler) archiveClient(writer http.ResponseWriter, request *http.Request) {
	h.changeClientArchive(writer, request, true)
}

func (h *Handler) unarchiveClient(writer http.ResponseWriter, request *http.Request) {
	h.changeClientArchive(writer, request, false)
}

// changeClientArchive archives or unarchives a client from its detail page and
// redirects back to it. Members and above may do either.
func (h *Handler) changeClientArchive(writer http.ResponseWriter, request *http.Request, archive bool) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	if archive && request.FormValue("confirm_archive") != "yes" {
		if _, _, _, ok := h.workspaceSession(writer, request, workspaceID, "clients:archive"); !ok {
			return
		}
		h.renderClientDetail(writer, request, http.StatusOK, "clients.archive_confirm", nil)
		return
	}
	var client clients.Client
	var err error
	if archive {
		client, err = h.clients.Archive(request.Context(), principal, workspaceID, clientID, auditContext(request))
	} else {
		client, err = h.clients.Unarchive(request.Context(), principal, workspaceID, clientID, auditContext(request))
	}
	if err != nil {
		permission := identity.Permission("clients:restore")
		if archive {
			permission = "clients:archive"
		}
		if h.concealClientWriteError(writer, request, principal, workspaceID, clientID, permission, err) {
			return
		}
		h.clientError(writer, request, err)
		return
	}
	h.redirectClientWrite(writer, request, workspaceID, clientID.String(), client.ID != 0)
}

// deleteClient permanently removes a client. Owners and admins only. The page
// shows the control behind a confirmation, and the redirect goes to the list.
func (h *Handler) deleteClient(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	if request.FormValue("confirm_delete") != "yes" {
		h.renderClientDeleteConfirmation(writer, request, []clients.ClientID{clientID}, clientContextURL(h.clientsPath(workspaceID)+"/"+clientID.String(), request.URL.Query().Get("return")), false)
		return
	}
	if err := h.clients.Delete(request.Context(), principal, workspaceID, clientID, auditContext(request)); err != nil {
		if h.concealClientWriteError(writer, request, principal, workspaceID, clientID, "clients:delete", err) {
			return
		}
		h.clientError(writer, request, err)
		return
	}
	if !h.canAttemptClientAction(request, principal, workspaceID, "clients:read") {
		h.redirect(writer, request, h.clientsPath(workspaceID)+"/result")
		return
	}
	h.redirect(writer, request, clientReturnHref(h.clientsPath(workspaceID), request.URL.Query().Get("return")))
}
