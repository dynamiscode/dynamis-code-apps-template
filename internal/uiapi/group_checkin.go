package uiapi

import (
	"context"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type groupCheckinService interface {
	CustomerCheckinCode(context.Context, identity.UserID, identity.WorkspaceID, bookings.BookingID, bookings.GroupReservationID) (bookings.CheckinCode, error)
	ResolveCheckinCode(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, string) (string, error)
	ConfirmCheckinCode(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, string) (bookings.GroupReservation, error)
}

func (h *Handler) customerCheckinCode(w http.ResponseWriter, r *http.Request) {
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
		h.groupProblem(w, r, bookings.ErrNotFound)
		return
	}
	service, ok := h.groupScheduling.(groupCheckinService)
	if !ok {
		h.groupProblem(w, r, bookings.ErrNotFound)
		return
	}
	code, err := service.CustomerCheckinCode(r.Context(), session.UserID, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), id)
	if err != nil {
		h.customerBookingProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, code)
}

func (h *Handler) resolveGroupCheckin(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	service, ok := h.groupScheduling.(groupCheckinService)
	if !ok {
		h.groupProblem(w, r, bookings.ErrNotFound)
		return
	}
	id, err := service.ResolveCheckinCode(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), input.Code)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, struct {
		ReservationID string `json:"reservationId"`
	}{id})
}

func (h *Handler) confirmGroupCheckin(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	service, ok := h.groupScheduling.(groupCheckinService)
	if !ok {
		h.groupProblem(w, r, bookings.ErrNotFound)
		return
	}
	reservation, err := service.ConfirmCheckinCode(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), input.Code)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, reservation)
}
