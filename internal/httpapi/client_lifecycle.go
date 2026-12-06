package httpapi

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *handler) archiveClient(writer http.ResponseWriter, request *http.Request) {
	h.changeClient(writer, request, true)
}

func (h *handler) unarchiveClient(writer http.ResponseWriter, request *http.Request) {
	h.changeClient(writer, request, false)
}

// changeClient archives or unarchives a client.
func (h *handler) changeClient(writer http.ResponseWriter, request *http.Request, archive bool) {
	if h.clients == nil {
		notFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	permission := identity.Permission("clients:restore")
	if archive {
		permission = "clients:archive"
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	var (
		client clients.Client
		err    error
	)
	if archive {
		client, err = h.clients.Archive(request.Context(), principal, workspaceID, clientID, h.auditContext(request))
	} else {
		client, err = h.clients.Unarchive(request.Context(), principal, workspaceID, clientID, h.auditContext(request))
	}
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

// deleteClient permanently removes a client.
func (h *handler) deleteClient(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		notFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "")
	if !ok {
		return
	}
	if _, err := h.identity.PlanResourceAccess(request.Context(), principal, workspaceID, "clients:delete"); err != nil {
		if _, err := h.identity.PlanOwnerRecoveryAccess(request.Context(), principal, workspaceID, "clients:delete"); err != nil {
			writeProblem(writer, request, http.StatusForbidden, "insufficient-scope", "The credential lacks the required scope.")
			return
		}
	}
	if err := h.clients.Delete(request.Context(), principal, workspaceID, clientID, h.auditContext(request)); err != nil {
		h.clientMutationError(writer, request, principal, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
