package uiapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const managedInvitationUnavailableDetail = "This invitation is unavailable. Ask the sender for a new invitation."

type managedContinuationInput struct {
	HandoffToken   string `json:"handoffToken"`
	HandoffBinding string `json:"handoffBinding"`
	Name           string `json:"name,omitempty"`
	Locale         string `json:"locale,omitempty"`
}

type managedContinuationOffer struct {
	Available             bool                               `json:"available"`
	Email                 string                             `json:"email,omitempty"`
	ManagingWorkspaceName string                             `json:"managingWorkspaceName,omitempty"`
	Grants                identity.ManagementGrants          `json:"grants,omitempty"`
	Controls              *identity.ManagementPresetControls `json:"controls,omitempty"`
	Connection            *identity.PresetConnectionSummary  `json:"connection,omitempty"`
	ModeEnabled           bool                               `json:"modeEnabled"`
}

func decodeManagedContinuationInput(w http.ResponseWriter, r *http.Request) (managedContinuationInput, bool) {
	var input managedContinuationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return input, false
	}
	return input, true
}

// managedContinuationActive resolves the handoff exactly like the legacy
// continue page: an unknown, consumed, expired, or declined handoff is the
// one unavailable state, reported before any session question.
func (h *Handler) managedContinuationActive(w http.ResponseWriter, r *http.Request, input managedContinuationInput) bool {
	if !h.identity.ManagedWorkspaceInvitationReturnActive(r.Context(), input.HandoffToken, input.HandoffBinding) {
		writeProblem(w, http.StatusNotFound, "managed-invitation-unavailable", managedInvitationUnavailableDetail, requestID(r))
		return false
	}
	return true
}

func (h *Handler) managedContinuationSession(w http.ResponseWriter, r *http.Request) (identity.Session, string, bool) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return identity.Session{}, "", false
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return identity.Session{}, "", false
	}
	return session, secret, true
}

func (h *Handler) managedContinuationCSRF(w http.ResponseWriter, r *http.Request, session identity.Session) bool {
	csrf := r.Header.Get("X-CSRF-Token")
	if csrf == "" || !h.identity.VerifyCSRF(r.Context(), session.ID, csrf) {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return false
	}
	return true
}

// managedContinuationCheck peeks at the offer for a live handoff without
// consuming it. A valid session whose verified email does not match the
// invitation reports available=false (the legacy identity-required state)
// with no offer detail. The handoff travels in the POST body only.
func (h *Handler) managedContinuationCheck(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-continuation-failed", "Unable to load the invitation. Please try again.", requestID(r))
		return
	}
	input, ok := decodeManagedContinuationInput(w, r)
	if !ok {
		return
	}
	if !h.managedContinuationActive(w, r, input) {
		return
	}
	_, secret, ok := h.managedContinuationSession(w, r)
	if !ok {
		return
	}
	offer, err := h.identity.ManagedWorkspaceInvitationOffer(r.Context(), secret, input.HandoffToken, input.HandoffBinding)
	if err != nil {
		writeJSON(w, http.StatusOK, managedContinuationOffer{Available: false})
		return
	}
	writeJSON(w, http.StatusOK, managedContinuationOffer{
		Available:             true,
		Email:                 offer.Email,
		ManagingWorkspaceName: offer.ManagingWorkspaceName,
		Grants:                offer.Grants,
		Controls:              offer.Controls,
		Connection:            offer.Connection,
		ModeEnabled:           h.identity.WorkspaceCreationEnabled(),
	})
}

// managedContinuationAccept mirrors the legacy continue POST: session + CSRF,
// then AcceptManagedWorkspaceInvitation creates the invitee's workspace under
// the managing workspace exactly once (the handoffs are deleted in the same
// transaction, so a replay reports unavailable).
func (h *Handler) managedContinuationAccept(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-continuation-failed", "Unable to create the workspace. Please try again.", requestID(r))
		return
	}
	input, ok := decodeManagedContinuationInput(w, r)
	if !ok {
		return
	}
	if !h.managedContinuationActive(w, r, input) {
		return
	}
	session, secret, ok := h.managedContinuationSession(w, r)
	if !ok {
		return
	}
	if !h.managedContinuationCSRF(w, r, session) {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	workspaceID, err := h.identity.AcceptManagedWorkspaceInvitation(r.Context(), secret, input.HandoffToken, input.HandoffBinding, identity.WorkspaceCreateInput{Name: input.Name, Locale: input.Locale}, audit)
	if err != nil {
		if !h.identity.ManagedWorkspaceInvitationReturnActive(r.Context(), input.HandoffToken, input.HandoffBinding) {
			writeProblem(w, http.StatusNotFound, "managed-invitation-unavailable", managedInvitationUnavailableDetail, requestID(r))
			return
		}
		var allowance *identity.WorkspaceCreatorAllowanceError
		switch {
		case errors.Is(err, identity.ErrInvalidWorkspaceName), errors.Is(err, identity.ErrInvalidLocale):
			writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace details are invalid.", requestID(r))
		case errors.As(err, &allowance):
			writeProblem(w, http.StatusConflict, "managed-allowance-reached", fmt.Sprintf("Your workspace creation allowance has been reached. You have created %d of %d allowed workspaces. Contact an instance administrator.", allowance.Count, allowance.Limit), requestID(r))
		case errors.Is(err, identity.ErrWorkspaceCreatorUnknown):
			writeProblem(w, http.StatusConflict, "managed-attribution-unknown", "Workspace creator records are incomplete. Ask an instance administrator to resolve the records before retrying.", requestID(r))
		case errors.Is(err, identity.ErrManagedWorkspaceCountCapacity):
			writeProblem(w, http.StatusConflict, "managed-workspace-capacity-reached", "Workspace capacity has been reached. Ask the managing workspace to increase capacity, then retry.", requestID(r))
		case errors.Is(err, identity.ErrManagedMembershipCapacity):
			writeProblem(w, http.StatusConflict, "managed-membership-capacity-reached", "Membership capacity has been reached. Ask the managing workspace to increase capacity, then retry.", requestID(r))
		case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
			writeProblem(w, http.StatusConflict, "managed-capacity-unknown", "Capacity cannot be verified. Ask an instance administrator to investigate, then retry.", requestID(r))
		case errors.Is(err, identity.ErrManagedWorkspaceAdmissionRetry):
			writeProblem(w, http.StatusConflict, "managed-admission-retry", "Membership admission conflicted with another change. Try again.", requestID(r))
		case errors.Is(err, identity.ErrMFARequired):
			writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
		case errors.Is(err, identity.ErrWorkspaceCreationDisabled):
			writeProblem(w, http.StatusConflict, "managed-single-mode", "Workspace creation is unavailable in single-workspace mode.", requestID(r))
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusConflict, "managed-authority-changed", "The sender no longer has authority to create this workspace. Ask the managing workspace for help.", requestID(r))
		default:
			writeProblem(w, http.StatusConflict, "managed-accept-failed", "The workspace could not be created. Check your details or contact an administrator, then try again.", requestID(r))
		}
		return
	}
	writeJSON(w, http.StatusOK, struct {
		WorkspaceID int64 `json:"workspaceId"`
	}{int64(workspaceID)})
}

// managedContinuationDecline mirrors the legacy decline action: session +
// CSRF, then the invitation is declined and its handoffs deleted.
func (h *Handler) managedContinuationDecline(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-continuation-failed", "Unable to decline the invitation. Please try again.", requestID(r))
		return
	}
	input, ok := decodeManagedContinuationInput(w, r)
	if !ok {
		return
	}
	if !h.managedContinuationActive(w, r, input) {
		return
	}
	session, secret, ok := h.managedContinuationSession(w, r)
	if !ok {
		return
	}
	if !h.managedContinuationCSRF(w, r, session) {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.DeclineManagedWorkspaceInvitation(r.Context(), secret, input.HandoffToken, input.HandoffBinding, audit); err != nil {
		if !h.identity.ManagedWorkspaceInvitationReturnActive(r.Context(), input.HandoffToken, input.HandoffBinding) {
			writeProblem(w, http.StatusNotFound, "managed-invitation-unavailable", managedInvitationUnavailableDetail, requestID(r))
			return
		}
		writeProblem(w, http.StatusConflict, "managed-action-failed", "The invitation action could not be completed. Refresh and try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Declined bool `json:"declined"`
	}{true})
}
