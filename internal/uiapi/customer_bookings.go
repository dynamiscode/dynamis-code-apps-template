package uiapi

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func (h *Handler) customerWorkspaces(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaces, err := h.groupScheduling.CustomerWorkspaces(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "bookings-failed", "Unable to load bookings.", requestID(r))
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, struct {
		Workspaces []bookings.CustomerWorkspace `json:"workspaces"`
	}{workspaces})
}

func (h *Handler) customerGroupBookings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	data, err := h.groupScheduling.CustomerBookings(r.Context(), session.UserID, workspace)
	if err != nil {
		h.customerBookingProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, data)
}

func (h *Handler) customerCourtesy(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	status, err := h.groupScheduling.CustomerCourtesy(r.Context(), session.UserID, workspace)
	if err != nil {
		h.customerBookingProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) customerReserveGroupSession(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input struct {
		Courtesy       bool   `json:"courtesy"`
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	reservation, err := h.groupScheduling.CustomerReserve(r.Context(), session.UserID, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), input.Courtesy, input.IdempotencyKey)
	if err != nil {
		h.customerBookingProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusCreated, reservation)
}

func (h *Handler) customerCancelGroupReservation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	id, err := bookings.ParseGroupReservationID(r.PathValue("reservationId"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested reservation was not found.", requestID(r))
		return
	}
	var input struct {
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	reservation, err := h.groupScheduling.CustomerCancel(r.Context(), session.UserID, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), id, input.IdempotencyKey)
	if err != nil {
		h.customerBookingProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, reservation)
}

func (h *Handler) customerMoveGroupReservation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok || !h.accountCSRF(w, r, session) {
		return
	}
	id, err := bookings.ParseGroupReservationID(r.PathValue("reservationId"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested reservation was not found.", requestID(r))
		return
	}
	var input struct {
		TargetBookingID string `json:"targetBookingId"`
		IdempotencyKey  string `json:"idempotencyKey"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	reservation, err := h.groupScheduling.CustomerMove(r.Context(), session.UserID, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), bookings.ParseBookingID(input.TargetBookingID), id, input.IdempotencyKey)
	if err != nil {
		h.customerBookingProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, reservation)
}

func (h *Handler) customerBookingProblem(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusForbidden, "customer-forbidden", "The linked customer access is not available.", requestID(r))
		return
	}
	h.groupProblem(w, r, err)
}
