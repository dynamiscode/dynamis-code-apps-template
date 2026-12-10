package catalog

import (
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func (h *handler) moveSchedulingBooking(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(w, r, workspace, "bookings:update")
	if !ok {
		return
	}
	var body struct {
		Start time.Time `json:"start"`
	}
	if err := httpapi.DecodeJSON(r, &body); err != nil {
		h.BadJSON(w, r, err)
		return
	}
	h.schedulingResult(w, r, h.scheduling.MoveBooking(r.Context(), principal, workspace, scheduling.ParseResourceID(r.PathValue("resourceId")), bookingcatalog.ParseBookingID(r.PathValue("bookingId")), body.Start))
}

func (h *handler) schedulingBookingHistory(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(w, r, workspace, "bookings:read")
	if !ok {
		return
	}
	history, err := h.scheduling.BookingHistory(r.Context(), principal, workspace, scheduling.ParseResourceID(r.PathValue("resourceId")), bookingcatalog.ParseBookingID(r.PathValue("bookingId")))
	if err != nil {
		h.schedulingResult(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, history)
}

func (h *handler) setSchedulingBookingStatus(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(w, r, workspace, "bookings:update")
	if !ok {
		return
	}
	var body struct {
		Status bookingcatalog.BookingStatus `json:"status"`
	}
	if err := httpapi.DecodeJSON(r, &body); err != nil {
		h.BadJSON(w, r, err)
		return
	}
	h.schedulingBookingResult(w, r, principal, workspace, h.scheduling.SetBookingStatus(r.Context(), principal, workspace, scheduling.ParseResourceID(r.PathValue("resourceId")), bookingcatalog.ParseBookingID(r.PathValue("bookingId")), body.Status))
}

func (h *handler) schedulingBookings(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	permission := identity.Permission("bookings:read")
	if r.Method == http.MethodPost {
		permission = "bookings:create"
	}
	principal, ok := h.WorkspaceBearer(w, r, workspace, permission)
	if !ok {
		return
	}
	resource := scheduling.ParseResourceID(r.PathValue("resourceId"))
	if r.Method == http.MethodGet {
		bookings, zone, err := h.scheduleList.Schedule(r.Context(), principal, workspace, resource)
		if err != nil {
			h.schedulingResult(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, struct {
			Bookings []ScheduleBooking `json:"bookings"`
			TimeZone string            `json:"timeZone"`
		}{bookings, zone})
		return
	}
	var body struct {
		EntryID string    `json:"entryId"`
		Start   time.Time `json:"start"`
	}
	if err := httpapi.DecodeJSON(r, &body); err != nil {
		h.BadJSON(w, r, err)
		return
	}
	booking, err := h.scheduling.Book(r.Context(), principal, workspace, resource, catalog.ParseEntryID(body.EntryID), body.Start)
	if err != nil {
		h.schedulingResult(w, r, err)
		return
	}
	if _, err := h.Identity.AuthorizePrincipal(r.Context(), principal, workspace, "bookings:read"); err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, booking)
}

func (h *handler) schedulingBookingResult(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspace identity.WorkspaceID, err error) {
	if errors.Is(err, bookingcatalog.ErrNotFound) || errors.Is(err, bookingcatalog.ErrInvalidTransition) {
		if _, readErr := h.Identity.AuthorizePrincipal(r.Context(), principal, workspace, "bookings:read"); readErr != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	h.schedulingResult(w, r, err)
}

func (h *handler) schedulingResult(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, bookingcatalog.ErrInvalidInput):
		httpapi.WriteProblem(w, r, http.StatusUnprocessableEntity, "invalid-input", "Scheduling input is invalid.")
	case errors.Is(err, bookingcatalog.ErrNotFound):
		httpapi.WriteProblem(w, r, http.StatusNotFound, "not-found", "Resource not found.")
	case errors.Is(err, bookingcatalog.ErrNoDuration):
		httpapi.WriteProblem(w, r, http.StatusUnprocessableEntity, "no-duration", "Catalog entry has no duration.")
	case errors.Is(err, bookingcatalog.ErrOutsideHours):
		httpapi.WriteProblem(w, r, http.StatusUnprocessableEntity, "outside-hours", "Booking is outside working hours.")
	case errors.Is(err, bookingcatalog.ErrOverlap):
		httpapi.WriteProblem(w, r, http.StatusConflict, "overlap", "Booking overlaps another booking.")
	case errors.Is(err, bookingcatalog.ErrInvalidTransition):
		httpapi.WriteProblem(w, r, http.StatusConflict, "invalid-transition", "Booking outcome cannot be changed.")
	case err != nil:
		h.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
