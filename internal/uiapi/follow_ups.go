package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type followUpService interface {
	FollowUpContext(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID) (appclients.FollowUpContext, error)
	ScheduleFollowUp(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID, catalogclients.FollowUpScheduleRequest, identity.AuditContext) (appclients.FollowUp, bool, error)
	CancelFollowUp(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID, int64, identity.AuditContext) (appclients.FollowUp, error)
	FollowUpSettings(context.Context, identity.Principal, identity.WorkspaceID) (appclients.FollowUpSettingsView, error)
	SaveFollowUpSettings(context.Context, identity.Principal, identity.WorkspaceID, appclients.FollowUpSettingsInput, identity.AuditContext) (appclients.FollowUpSettingsView, error)
}

// WithFollowUps enables the consented client follow-up operations backed by
// the Clients+Catalog scheduling service. Without it the routes stay 404.
func WithFollowUps(service followUpService) Option {
	return func(h *Handler) { h.followUps = service }
}

type scheduleFollowUpRequest struct {
	EventType string `json:"eventType"`
	EventID   string `json:"eventId"`
	Purpose   string `json:"purpose"`
	Channel   string `json:"channel"`
	Template  string `json:"template"`
	Confirmed bool   `json:"confirmed"`
}

type updateFollowUpSettingsRequest struct {
	Enabled          bool   `json:"enabled"`
	Subject          string `json:"subject"`
	Body             string `json:"body"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

func (h *Handler) followUpContext(w http.ResponseWriter, r *http.Request) {
	if h.followUps == nil {
		http.NotFound(w, r)
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	clientID := clientDetailID(r)
	if clientID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	principal, ok := h.clientDetailActor(w, r, session, workspaceID, "clients:read")
	if !ok {
		return
	}
	contextValue, err := h.followUps.FollowUpContext(r.Context(), principal, workspaceID, clientID)
	if err != nil {
		h.followUpProblem(w, r, err, false)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, contextValue)
}

func (h *Handler) scheduleFollowUp(w http.ResponseWriter, r *http.Request) {
	if h.followUps == nil {
		http.NotFound(w, r)
		return
	}
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:read")
	if !ok {
		return
	}
	var input scheduleFollowUpRequest
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	eventID, err := strconv.ParseInt(input.EventID, 10, 64)
	if err != nil || eventID <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "followup-invalid", "Choose an eligible session event and confirm the follow-up.", requestID(r))
		return
	}
	followUp, created, err := h.followUps.ScheduleFollowUp(r.Context(), principal, workspaceID, clientID, catalogclients.FollowUpScheduleRequest{
		EventType: input.EventType, EventID: eventID, Purpose: input.Purpose,
		Channel: input.Channel, Template: input.Template, Confirmed: input.Confirmed,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.followUpProblem(w, r, err, false)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, status, followUp)
}

func (h *Handler) cancelFollowUp(w http.ResponseWriter, r *http.Request) {
	if h.followUps == nil {
		http.NotFound(w, r)
		return
	}
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:read")
	if !ok {
		return
	}
	followUpID, err := strconv.ParseInt(r.PathValue("followUpId"), 10, 64)
	if err != nil || followUpID <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-followup-id", "The follow-up is invalid.", requestID(r))
		return
	}
	followUp, err := h.followUps.CancelFollowUp(r.Context(), principal, workspaceID, clientID, followUpID, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.followUpProblem(w, r, err, false)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, followUp)
}

func (h *Handler) clientFollowUpSettings(w http.ResponseWriter, r *http.Request) {
	if h.followUps == nil {
		http.NotFound(w, r)
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, "workspace:update")
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "Only workspace administrators can view follow-up settings.", requestID(r))
		return
	}
	view, err := h.followUps.FollowUpSettings(r.Context(), principal, workspaceID)
	if err != nil {
		h.followUpProblem(w, r, err, true)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) updateClientFollowUpSettings(w http.ResponseWriter, r *http.Request) {
	if h.followUps == nil {
		http.NotFound(w, r)
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, "workspace:update")
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "Only workspace administrators can update follow-up settings.", requestID(r))
		return
	}
	var input updateFollowUpSettingsRequest
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	view, err := h.followUps.SaveFollowUpSettings(r.Context(), principal, workspaceID, appclients.FollowUpSettingsInput{
		Enabled: input.Enabled, Subject: input.Subject, Body: input.Body, ExpectedRevision: input.ExpectedRevision,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.followUpProblem(w, r, err, true)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, view)
}

func followUpBlockCode(reason string) string {
	switch reason {
	case "settings-missing":
		return "followup-settings-missing"
	case "follow-ups-disabled":
		return "followup-disabled"
	case "consent-missing":
		return "followup-consent-missing"
	case "consent-withdrawn":
		return "followup-consent-withdrawn"
	case "email-unverified":
		return "followup-email-unverified"
	case "address-mismatch", "address-changed", "address-changed-after-grant":
		return "followup-address-changed"
	case "client-archived":
		return "followup-client-archived"
	case "template-invalid":
		return "followup-template-invalid"
	case "courtesy-ineligible", "attendance-changed", "booking-canceled", "booking-changed", "source-changed", "source-unavailable", "event-not-found":
		return "followup-event-ineligible"
	}
	return "followup-blocked"
}

func followUpBlockDetail(reason string) string {
	switch reason {
	case "settings-missing":
		return "The workspace has no approved follow-up template."
	case "follow-ups-disabled":
		return "Follow-up delivery is disabled for this workspace."
	case "consent-missing":
		return "No current promotional permission supports this follow-up."
	case "consent-withdrawn":
		return "Promotional permission is withdrawn."
	case "email-unverified":
		return "The email address is not verified."
	case "address-mismatch", "address-changed", "address-changed-after-grant":
		return "The recipient address changed."
	case "client-archived":
		return "The client is archived."
	case "template-invalid":
		return "The approved template is invalid for this recipient or session."
	case "courtesy-ineligible", "attendance-changed", "booking-canceled", "booking-changed", "source-changed", "source-unavailable", "event-not-found":
		return "This session event is not eligible for a follow-up."
	}
	return "Current permission or eligibility changed."
}

func (h *Handler) followUpProblem(w http.ResponseWriter, r *http.Request, err error, settings bool) {
	var blocked *appclients.FollowUpBlockedError
	switch {
	case errors.As(err, &blocked):
		writeProblem(w, http.StatusConflict, followUpBlockCode(blocked.Reason), followUpBlockDetail(blocked.Reason), requestID(r))
	case errors.Is(err, appclients.ErrFollowUpNotCancelable):
		writeProblem(w, http.StatusConflict, "followup-not-cancelable", "This follow-up can no longer be canceled.", requestID(r))
	case errors.Is(err, appclients.ErrFollowUpSettingsConflict):
		writeProblem(w, http.StatusConflict, "followup-settings-conflict", "Follow-up settings changed. Review the current settings and try again.", requestID(r))
	case errors.Is(err, appclients.ErrFollowUpSettingsInvalid):
		writeProblem(w, http.StatusUnprocessableEntity, "followup-settings-invalid", "Check the approved subject and body, then try again.", requestID(r))
	case errors.Is(err, appclients.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "followup-invalid", "Check the follow-up selection and explicit confirmation, then try again.", requestID(r))
	case errors.Is(err, appclients.ErrFollowUpUnavailable):
		writeProblem(w, http.StatusServiceUnavailable, "followup-unavailable", "Follow-up delivery is unavailable.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		if settings {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "Only workspace administrators can change follow-up settings.", requestID(r))
		} else {
			writeProblem(w, http.StatusForbidden, "client-detail-denied", "The requested client action is not available.", requestID(r))
		}
	case errors.Is(err, appclients.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client record is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "followup-failed", "Unable to complete the follow-up request.", requestID(r))
	}
}
