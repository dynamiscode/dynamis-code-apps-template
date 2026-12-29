package catalogclients

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/api"
	"example.com/dynamis-code/apps-template/internal/engagement"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type handler struct {
	httpapi.Core
	service *catalogclients.Service
}

func Register(router *httpapi.Router, service *catalogclients.Service) error {
	if service == nil {
		return fmt.Errorf("register Clients-Catalog HTTP: nil service")
	}
	spec, err := api.Compose("clients_catalog")
	if err != nil {
		return err
	}
	h := &handler{Core: router.Core(), service: service}
	return router.RegisterExcept(spec, map[string]http.HandlerFunc{
		"setSchedulingEngagement": h.setSchedulingEngagement,
	}, map[string]bool{
		"setSchedulingEngagement": true,
		"listSchedulingBookings":  true, "createSchedulingBooking": true,
		"setSchedulingBookingStatus": true, "moveSchedulingBooking": true, "schedulingBookingHistory": true,
	})
}

func (h *handler) setSchedulingEngagement(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(w, r, workspace, "bookings:update")
	if !ok {
		return
	}
	var body struct {
		EngagementID json.RawMessage `json:"engagementId"`
	}
	if err := httpapi.DecodeJSON(r, &body); err != nil {
		h.BadJSON(w, r, err)
		return
	}
	if body.EngagementID == nil {
		h.bookingProblem(w, r, bookingcatalog.ErrInvalidInput)
		return
	}
	var raw *string
	if err := json.Unmarshal(body.EngagementID, &raw); err != nil {
		h.BadJSON(w, r, err)
		return
	}
	var link *engagement.ID
	if raw != nil {
		id := engagement.ParseID(*raw)
		link = &id
	}
	err := h.service.SetEngagement(r.Context(), principal, workspace, bookingcatalog.ParseBookingID(r.PathValue("bookingId")), link)
	h.bookingProblem(w, r, err)
}

func (h *handler) bookingProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, bookingcatalog.ErrInvalidInput):
		httpapi.WriteProblem(w, r, http.StatusUnprocessableEntity, "invalid-input", "Scheduling input is invalid.")
	case errors.Is(err, bookingcatalog.ErrNotFound):
		httpapi.WriteProblem(w, r, http.StatusNotFound, "not-found", "Resource not found.")
	case err != nil:
		h.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
