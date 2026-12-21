package uiapi

import (
	"context"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type clientAttendanceHistoryService interface {
	ClientAttendanceHistory(context.Context, identity.Principal, identity.WorkspaceID, clients.ClientID) ([]bookings.ClientAttendanceHistoryItem, error)
}

func (h *Handler) clientAttendanceHistory(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	actor, ok := h.schedulingActor(w, r, session, workspace, permissionBookingsRead)
	if !ok {
		return
	}
	client := clientDetailID(r)
	if client == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	service, ok := h.groupScheduling.(clientAttendanceHistoryService)
	if !ok {
		http.NotFound(w, r)
		return
	}
	history, err := service.ClientAttendanceHistory(r.Context(), actor, workspace, client)
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, struct {
		History []bookings.ClientAttendanceHistoryItem `json:"history"`
	}{history})
}
