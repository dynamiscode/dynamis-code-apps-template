package uiapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type clientBookingsService interface {
	ClientBookings(context.Context, identity.Principal, identity.WorkspaceID, clients.ClientID, bool, int, int, time.Time) (catalogclients.ClientBookingPage, error)
}

func (h *Handler) clientBookings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.schedulingActor(w, r, session, workspaceID, permissionBookingsRead)
	if !ok {
		return
	}
	service, ok := h.schedulingClients.(clientBookingsService)
	if !ok {
		http.NotFound(w, r)
		return
	}
	clientID, err := clients.ParseClientID(r.PathValue("clientId"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	period := r.URL.Query().Get("period")
	page, limit := 1, 20
	if raw := r.URL.Query().Get("page"); raw != "" {
		page, err = strconv.Atoi(raw)
		if err != nil {
			page = 0
		}
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil {
			limit = 0
		}
	}
	if period != "" && period != "upcoming" && period != "past" {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request is invalid.", requestID(r))
		return
	}
	result, err := service.ClientBookings(r.Context(), principal, workspaceID, clientID, period == "past", page, limit, time.Now())
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
