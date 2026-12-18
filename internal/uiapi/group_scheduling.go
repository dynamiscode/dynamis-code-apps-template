package uiapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type groupSchedulingService interface {
	GroupSchedule(context.Context, identity.Principal, identity.WorkspaceID, scheduling.ResourceID) ([]bookings.GroupSession, string, error)
	GroupRoster(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID) ([]bookings.GroupReservation, error)
	CreateGroupSessionLocal(context.Context, identity.Principal, identity.WorkspaceID, scheduling.ResourceID, catalog.EntryID, time.Time, int, string) (bookings.Booking, error)
	SetGroupCapacity(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, int) error
}

func WithGroupScheduling(service groupSchedulingService) Option {
	return func(h *Handler) { h.groupScheduling = service }
}

func (h *Handler) groupSchedule(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	actor, ok := h.schedulingActor(w, r, session, workspace, permissionSchedulingRead)
	if !ok {
		return
	}
	sessions, zone, err := h.groupScheduling.GroupSchedule(r.Context(), actor, workspace, scheduling.ParseResourceID(r.PathValue("resourceId")))
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		TimeZone string                  `json:"timeZone"`
		Sessions []bookings.GroupSession `json:"sessions"`
	}{zone, sessions})
}

func (h *Handler) groupRoster(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	actor, ok := h.schedulingActor(w, r, session, workspace, permissionSchedulingRead)
	if !ok {
		return
	}
	roster, err := h.groupScheduling.GroupRoster(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")))
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Reservations []bookings.GroupReservation `json:"reservations"`
	}{roster})
}

func (h *Handler) createGroupSession(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionSchedulingRead)
	if !ok {
		return
	}
	var input struct {
		EntryID  string `json:"entryId"`
		Start    string `json:"start"`
		Offset   string `json:"offset"`
		Capacity int    `json:"capacity"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	_, zone, err := h.schedulingResources.List(r.Context(), actor, workspace)
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	start, err := bookings.GroupSessionStart(input.Start, input.Offset, zone)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid-time", "Enter a valid local time and, if ambiguous, its UTC offset.", requestID(r))
		return
	}
	booking, err := h.groupScheduling.CreateGroupSessionLocal(r.Context(), actor, workspace, scheduling.ParseResourceID(r.PathValue("resourceId")), catalog.ParseEntryID(input.EntryID), start, input.Capacity, zone)
	if errors.Is(err, bookings.ErrInvalidInput) {
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid", "Enter a capacity from 1 to 10,000 and a valid service.", requestID(r))
		return
	}
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ID string `json:"id"`
	}{booking.ID.String()})
}

func (h *Handler) setGroupCapacity(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionSchedulingRead)
	if !ok {
		return
	}
	var input struct {
		Capacity int `json:"capacity"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	err := h.groupScheduling.SetGroupCapacity(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), input.Capacity)
	if errors.Is(err, bookings.ErrCapacityOccupied) {
		writeProblem(w, http.StatusUnprocessableEntity, "group-occupied", "Capacity cannot be below confirmed reservations.", requestID(r))
		return
	}
	if errors.Is(err, bookings.ErrInvalidInput) {
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid", "Enter a capacity from 1 to 10,000.", requestID(r))
		return
	}
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		OK bool `json:"ok"`
	}{true})
}
