package uiapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type groupSchedulingService interface {
	GroupSchedule(context.Context, identity.Principal, identity.WorkspaceID, scheduling.ResourceID) ([]bookings.GroupSession, string, error)
	GroupRoster(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID) ([]bookings.GroupReservation, error)
	CreateGroupSessionLocal(context.Context, identity.Principal, identity.WorkspaceID, scheduling.ResourceID, catalog.EntryID, time.Time, int, string) (bookings.Booking, error)
	SetGroupCapacity(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, int) error
	ClientCourtesyStatus(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID) (bookings.CourtesyStatus, error)
	ReserveGroupSession(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, appclients.ClientID, bool, string) (bookings.GroupReservation, error)
	CancelGroupReservation(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, bookings.GroupReservationID, string) (bookings.GroupReservation, error)
	MoveGroupReservation(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, bookings.BookingID, bookings.GroupReservationID, string) (bookings.GroupReservation, error)
	PreviewGroupSessionMove(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, scheduling.ResourceID, time.Time, int64) (bookings.GroupSessionMovePreview, error)
	MoveGroupSession(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, scheduling.ResourceID, time.Time, int64, string) (bookings.GroupSessionMoveResult, error)
	RecordGroupAttendance(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, bookings.GroupReservationID, string, string) (bookings.GroupReservation, error)
	CorrectGroupAttendance(context.Context, identity.Principal, identity.WorkspaceID, bookings.BookingID, bookings.GroupReservationID, string, string, string, string) (bookings.GroupReservation, error)
	CustomerWorkspaces(context.Context, identity.UserID) ([]bookings.CustomerWorkspace, error)
	CustomerBookings(context.Context, identity.UserID, identity.WorkspaceID) (bookings.CustomerBookings, error)
	CustomerCourtesy(context.Context, identity.UserID, identity.WorkspaceID) (bookings.CourtesyStatus, error)
	CustomerReserve(context.Context, identity.UserID, identity.WorkspaceID, bookings.BookingID, bool, string) (bookings.GroupReservation, error)
	CustomerCancel(context.Context, identity.UserID, identity.WorkspaceID, bookings.BookingID, bookings.GroupReservationID, string) (bookings.GroupReservation, error)
	CustomerMove(context.Context, identity.UserID, identity.WorkspaceID, bookings.BookingID, bookings.BookingID, bookings.GroupReservationID, string) (bookings.GroupReservation, error)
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
	canAttend := actor.Permissions[permissionBookingsUpdate] && actor.Permissions[permissionBookingsRead]
	canCorrect := canAttend && (actor.Role == identity.Owner || actor.Role == identity.Admin)
	writeJSON(w, http.StatusOK, struct {
		Reservations []bookings.GroupReservation `json:"reservations"`
		CanAttend    bool                        `json:"canAttend"`
		CanCorrect   bool                        `json:"canCorrect"`
	}{roster, canAttend, canCorrect})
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

func (h *Handler) groupProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, bookings.ErrSessionFull):
		writeProblem(w, http.StatusConflict, "group-session-full", "This session is full.", requestID(r))
	case errors.Is(err, bookings.ErrSessionStarted):
		writeProblem(w, http.StatusConflict, "group-session-started", "This session has already started.", requestID(r))
	case errors.Is(err, bookings.ErrAlreadyReserved):
		writeProblem(w, http.StatusConflict, "group-already-reserved", "The client already has an active reservation for this session.", requestID(r))
	case errors.Is(err, bookings.ErrCourtesyHeld):
		writeProblem(w, http.StatusConflict, "courtesy-held", "The client already holds a complimentary session reservation.", requestID(r))
	case errors.Is(err, bookings.ErrCourtesyUsed):
		writeProblem(w, http.StatusConflict, "courtesy-used", "The client already used the complimentary session.", requestID(r))
	case errors.Is(err, bookings.ErrCourtesyConflict):
		writeProblem(w, http.StatusConflict, "courtesy-conflict", "This correction conflicts with another active complimentary reservation or use and needs review.", requestID(r))
	case errors.Is(err, bookings.ErrAttendanceRecorded):
		writeProblem(w, http.StatusConflict, "attendance-recorded", "Attendance is already recorded. An owner or administrator can correct it with a reason.", requestID(r))
	case errors.Is(err, bookings.ErrAttendanceChanged):
		writeProblem(w, http.StatusConflict, "attendance-changed", "Attendance changed since review. Review the latest outcome before correcting it.", requestID(r))
	case errors.Is(err, bookings.ErrAttendanceMissing):
		writeProblem(w, http.StatusConflict, "attendance-missing", "Record attendance before making a correction.", requestID(r))
	case errors.Is(err, bookings.ErrAttendanceInvalid):
		writeProblem(w, http.StatusUnprocessableEntity, "attendance-invalid", "Choose attended or absent.", requestID(r))
	case errors.Is(err, bookings.ErrCorrectionReason):
		writeProblem(w, http.StatusUnprocessableEntity, "correction-reason", "Enter a reason for the correction.", requestID(r))
	case errors.Is(err, bookings.ErrCancelTooLate):
		writeProblem(w, http.StatusConflict, "cancel-too-late", "This reservation can no longer be cancelled.", requestID(r))
	case errors.Is(err, bookings.ErrIdempotencyConflict):
		writeProblem(w, http.StatusConflict, "idempotency-conflict", "This request key was already used for a different change.", requestID(r))
	case errors.Is(err, bookings.ErrSessionAttendance):
		writeProblem(w, http.StatusConflict, "session-attendance-recorded", "Attendance is already recorded. Resolve the session outcomes before moving.", requestID(r))
	case errors.Is(err, bookings.ErrSessionStale):
		writeProblem(w, http.StatusConflict, "session-version-conflict", "This session changed since it was reviewed. Review the latest session before moving.", requestID(r))
	case errors.Is(err, bookings.ErrSessionMoveSame):
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid", "Choose a different time or resource.", requestID(r))
	case errors.Is(err, bookings.ErrCapacityOccupied):
		writeProblem(w, http.StatusUnprocessableEntity, "group-occupied", "Capacity cannot be below confirmed reservations.", requestID(r))
	case errors.Is(err, bookings.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid", "Check the entered values, then try again.", requestID(r))
	default:
		h.schedulingProblem(w, r, err)
	}
}

func (h *Handler) clientCourtesyStatus(w http.ResponseWriter, r *http.Request) {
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
	clientID := clientDetailID(r)
	if clientID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	status, err := h.groupScheduling.ClientCourtesyStatus(r.Context(), actor, workspace, clientID)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) reserveGroupSession(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsCreate)
	if !ok {
		return
	}
	var input struct {
		ClientID       string `json:"clientId"`
		Courtesy       bool   `json:"courtesy"`
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	clientID := appclients.ParseClientIDOrZero(input.ClientID)
	if clientID == 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid", "Choose an authorized client.", requestID(r))
		return
	}
	reservation, err := h.groupScheduling.ReserveGroupSession(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), clientID, input.Courtesy, input.IdempotencyKey)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, reservation)
}

func (h *Handler) cancelGroupReservation(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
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
	reservation, err := h.groupScheduling.CancelGroupReservation(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), id, input.IdempotencyKey)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reservation)
}

func (h *Handler) moveGroupReservation(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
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
	reservation, err := h.groupScheduling.MoveGroupReservation(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), bookings.ParseBookingID(input.TargetBookingID), id, input.IdempotencyKey)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reservation)
}

func (h *Handler) groupSessionMoveStart(w http.ResponseWriter, r *http.Request, actor identity.Principal, workspace identity.WorkspaceID, rawStart, offset string) (time.Time, bool) {
	_, zone, err := h.schedulingResources.List(r.Context(), actor, workspace)
	if err != nil {
		h.schedulingProblem(w, r, err)
		return time.Time{}, false
	}
	start, err := bookings.GroupSessionStart(rawStart, offset, zone)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid-time", "Enter a valid local time and, if ambiguous, its UTC offset.", requestID(r))
		return time.Time{}, false
	}
	return start, true
}

func (h *Handler) previewGroupSessionMove(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	var input struct {
		ResourceID      string `json:"resourceId"`
		Start           string `json:"start"`
		Offset          string `json:"offset"`
		ExpectedVersion int64  `json:"expectedVersion"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	if input.ResourceID == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid", "Check the entered values, then try again.", requestID(r))
		return
	}
	start, ok := h.groupSessionMoveStart(w, r, actor, workspace, input.Start, input.Offset)
	if !ok {
		return
	}
	preview, err := h.groupScheduling.PreviewGroupSessionMove(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), scheduling.ParseResourceID(input.ResourceID), start, input.ExpectedVersion)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (h *Handler) moveGroupSession(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	var input struct {
		ResourceID      string `json:"resourceId"`
		Start           string `json:"start"`
		Offset          string `json:"offset"`
		ExpectedVersion int64  `json:"expectedVersion"`
		IdempotencyKey  string `json:"idempotencyKey"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	if input.ResourceID == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "group-invalid", "Check the entered values, then try again.", requestID(r))
		return
	}
	start, ok := h.groupSessionMoveStart(w, r, actor, workspace, input.Start, input.Offset)
	if !ok {
		return
	}
	result, err := h.groupScheduling.MoveGroupSession(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), scheduling.ParseResourceID(input.ResourceID), start, input.ExpectedVersion, input.IdempotencyKey)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) recordGroupAttendance(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	id, err := bookings.ParseGroupReservationID(r.PathValue("reservationId"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested reservation was not found.", requestID(r))
		return
	}
	var input struct {
		Status         string `json:"status"`
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	reservation, err := h.groupScheduling.RecordGroupAttendance(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), id, input.Status, input.IdempotencyKey)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reservation)
}

func (h *Handler) correctGroupAttendance(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	id, err := bookings.ParseGroupReservationID(r.PathValue("reservationId"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested reservation was not found.", requestID(r))
		return
	}
	var input struct {
		Status          string `json:"status"`
		Reason          string `json:"reason"`
		IdempotencyKey  string `json:"idempotencyKey"`
		ExpectedEventID string `json:"expectedEventId"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	reservation, err := h.groupScheduling.CorrectGroupAttendance(r.Context(), actor, workspace, bookings.ParseBookingID(r.PathValue("bookingId")), id, input.Status, input.Reason, input.IdempotencyKey, input.ExpectedEventID)
	if err != nil {
		h.groupProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reservation)
}
