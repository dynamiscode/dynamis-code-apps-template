package core

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func (h *handler) listSchedulingResources(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.workspaceBearer(w, r, workspace, "scheduling_resources:read")
	if !ok {
		return
	}
	resources, zone, err := h.scheduling.List(r.Context(), principal, workspace)
	if err != nil {
		h.schedulingResult(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Resources []scheduling.Resource `json:"resources"`
		TimeZone  string                `json:"timeZone"`
	}{resources, zone})
}

type schedulingResourceInput struct {
	Name   string  `json:"name"`
	UserID *string `json:"userId"`
}

func (in schedulingResourceInput) user() (*identity.UserID, error) {
	if in.UserID == nil {
		return nil, nil
	}
	user, err := identity.ParseUserID(*in.UserID)
	if err != nil {
		return nil, scheduling.ErrInvalidInput
	}
	return &user, nil
}

func (h *handler) createSchedulingResource(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.workspaceBearer(w, r, workspace, "scheduling_resources:create")
	if !ok {
		return
	}
	var body schedulingResourceInput
	if err := decodeJSON(r, &body); err != nil {
		h.badJSON(w, r, err)
		return
	}
	user, err := body.user()
	if err != nil {
		h.schedulingResult(w, r, err)
		return
	}
	resource, err := h.scheduling.Create(r.Context(), principal, workspace, body.Name, user)
	if err != nil {
		h.schedulingResult(w, r, err)
		return
	}
	if _, err := h.identity.AuthorizePrincipal(r.Context(), principal, workspace, "scheduling_resources:read"); err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusCreated, resource)
}

func (h *handler) updateSchedulingResource(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.workspaceBearer(w, r, workspace, "scheduling_resources:update")
	if !ok {
		return
	}
	var body schedulingResourceInput
	if err := decodeJSON(r, &body); err != nil {
		h.badJSON(w, r, err)
		return
	}
	user, err := body.user()
	if err != nil {
		h.schedulingResult(w, r, err)
		return
	}
	err = h.scheduling.Update(r.Context(), principal, workspace, scheduling.ParseResourceID(r.PathValue("resourceId")), body.Name, user)
	if errors.Is(err, scheduling.ErrNotFound) {
		if _, readErr := h.identity.AuthorizePrincipal(r.Context(), principal, workspace, "scheduling_resources:read"); readErr != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	h.schedulingResult(w, r, err)
}

func (h *handler) setSchedulingTimeZone(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.workspaceBearer(w, r, workspace, "working_hours:update")
	if !ok {
		return
	}
	var body struct {
		TimeZone string `json:"timeZone"`
	}
	if err := decodeJSON(r, &body); err != nil {
		h.badJSON(w, r, err)
		return
	}
	h.schedulingResult(w, r, h.scheduling.SetTimeZone(r.Context(), principal, workspace, body.TimeZone))
}

func (h *handler) setSchedulingWorkingHours(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.workspaceBearer(w, r, workspace, "working_hours:update")
	if !ok {
		return
	}
	var body struct {
		Hours    []scheduling.WorkingHours `json:"hours"`
		Expected *scheduling.HoursSnapshot `json:"expected,omitempty"`
	}
	if err := decodeJSON(r, &body); err != nil {
		h.badJSON(w, r, err)
		return
	}
	if body.Hours == nil {
		h.schedulingResult(w, r, scheduling.ErrInvalidInput)
		return
	}
	err := h.scheduling.ReplaceWorkingHours(r.Context(), principal, workspace, scheduling.ParseResourceID(r.PathValue("resourceId")), body.Hours, body.Expected)
	if errors.Is(err, scheduling.ErrHoursChanged) {
		writeProblem(w, r, http.StatusConflict, "scheduling-hours-changed", "Review the current schedule before replacing working hours.")
		return
	}
	if errors.Is(err, scheduling.ErrInvalidInput) {
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-input", "Working hours must have valid weekdays and non-overlapping ranges with the end after the start.")
		return
	}
	h.schedulingResult(w, r, err)
}

func (h *handler) schedulingResult(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, r, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, scheduling.ErrInvalidInput):
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-input", "Scheduling input is invalid.")
	case errors.Is(err, scheduling.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "not-found", "Resource not found.")
	case err != nil:
		h.internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
