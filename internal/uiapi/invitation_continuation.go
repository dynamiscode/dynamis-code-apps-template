package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type invitationContinuationOffer struct {
	Email         string               `json:"email"`
	WorkspaceName string               `json:"workspaceName"`
	Role          identity.Role        `json:"role"`
	WorkspaceID   identity.WorkspaceID `json:"workspaceId"`
}

type invitationContinuationBeginResult struct {
	HandoffToken   string    `json:"handoffToken"`
	HandoffBinding string    `json:"handoffBinding"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

type invitationContinuationAcceptResult struct {
	WorkspaceID        identity.WorkspaceID `json:"workspaceId"`
	NotificationFailed bool                 `json:"notificationFailed"`
}

type invitationContinuationInput struct {
	HandoffToken   string `json:"handoffToken"`
	HandoffBinding string `json:"handoffBinding"`
}

func decodeInvitationContinuationInput(w http.ResponseWriter, r *http.Request) (invitationContinuationInput, bool) {
	var input invitationContinuationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return input, false
	}
	return input, true
}

// invitationContinuationForReturn resolves the handoff exactly like the
// legacy continue page: an unknown, consumed, expired, or no-longer-pending
// handoff is the one unavailable state, reported before any session question.
func (h *Handler) invitationContinuationForReturn(w http.ResponseWriter, r *http.Request, input invitationContinuationInput) (identity.Invitation, bool) {
	invitation, err := h.identity.InvitationForReturn(r.Context(), input.HandoffToken, input.HandoffBinding)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "invitation-unavailable", "This invitation link is unavailable.", requestID(r))
		return identity.Invitation{}, false
	}
	return invitation, true
}

func (h *Handler) invitationContinuationSession(w http.ResponseWriter, r *http.Request) (identity.Session, bool) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return identity.Session{}, false
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return identity.Session{}, false
	}
	return session, true
}

// invitationContinuationBegin issues the opaque return handoff for a live
// invitation secret, mirroring the legacy landing sign-in start. Unauthenticated
// behind the service credential and exact-origin middleware, matching the
// legacy signed-out start; a forwarded valid session must also pass CSRF.
func (h *Handler) invitationContinuationBegin(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-continuation-failed", "Unable to start the invitation. Please try again.", requestID(r))
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if secret, ok := sessionSecret(r); ok {
		if session, err := h.identity.AuthenticateSession(r.Context(), secret); err == nil {
			csrf := r.Header.Get("X-CSRF-Token")
			if csrf == "" || !h.identity.VerifyCSRF(r.Context(), session.ID, csrf) {
				writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
				return
			}
		}
		// An expired or revoked session cookie falls back to the anonymous
		// start, as the legacy sign-in start did.
	}
	handoff, err := h.identity.BeginInvitationReturn(r.Context(), input.Token)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeProblem(w, http.StatusUnprocessableEntity, "invitation-token-invalid", "This invitation link is unavailable.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-continuation-failed", "Unable to start the invitation. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, invitationContinuationBeginResult{
		HandoffToken: handoff.Token, HandoffBinding: handoff.Binding, ExpiresAt: handoff.ExpiresAt,
	})
}

// invitationContinuationCheck peeks at the offer for a valid handoff and a
// signed-in invitee without consuming it. The handoff travels in the POST
// body only; this read is session-checked in Go but needs no CSRF token.
func (h *Handler) invitationContinuationCheck(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-continuation-failed", "Unable to load the invitation. Please try again.", requestID(r))
		return
	}
	input, ok := decodeInvitationContinuationInput(w, r)
	if !ok {
		return
	}
	invitation, ok := h.invitationContinuationForReturn(w, r, input)
	if !ok {
		return
	}
	if _, ok := h.invitationContinuationSession(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, invitationContinuationOffer{
		Email: invitation.Email, WorkspaceName: invitation.WorkspaceName,
		Role: invitation.Role, WorkspaceID: invitation.WorkspaceID,
	})
}

// invitationContinuationAccept mirrors the legacy continue POST: session +
// CSRF, then AcceptInvitationReturn joins the session user (whose verified
// email must match the invitation) exactly once. A membership-notification
// failure still joins and is flagged; other refusals recheck the handoff so
// a stale invitation reports unavailable instead of a stale offer.
func (h *Handler) invitationContinuationAccept(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-continuation-failed", "Unable to accept the invitation. Please try again.", requestID(r))
		return
	}
	input, ok := decodeInvitationContinuationInput(w, r)
	if !ok {
		return
	}
	if _, ok := h.invitationContinuationForReturn(w, r, input); !ok {
		return
	}
	session, ok := h.invitationContinuationSession(w, r)
	if !ok {
		return
	}
	csrf := r.Header.Get("X-CSRF-Token")
	if csrf == "" || !h.identity.VerifyCSRF(r.Context(), session.ID, csrf) {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	workspaceID, err := h.identity.AcceptInvitationReturn(r.Context(), input.HandoffToken, input.HandoffBinding, session.UserID, audit)
	if errors.Is(err, identity.ErrMembershipNotification) {
		writeJSON(w, http.StatusOK, invitationContinuationAcceptResult{WorkspaceID: workspaceID, NotificationFailed: true})
		return
	}
	if err != nil {
		if _, lookupErr := h.identity.InvitationForReturn(r.Context(), input.HandoffToken, input.HandoffBinding); lookupErr != nil {
			writeProblem(w, http.StatusNotFound, "invitation-unavailable", "This invitation link is unavailable.", requestID(r))
			return
		}
		switch {
		case errors.Is(err, identity.ErrManagedMembershipCapacity):
			writeProblem(w, http.StatusConflict, "invitation-capacity-reached", "Membership capacity has been reached. Ask the managing workspace to increase capacity, then retry.", requestID(r))
		case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
			writeProblem(w, http.StatusConflict, "invitation-capacity-unknown", "Capacity cannot be verified. Ask an instance administrator to investigate, then retry.", requestID(r))
		case errors.Is(err, identity.ErrManagedWorkspaceAdmissionRetry):
			writeProblem(w, http.StatusConflict, "invitation-admission-retry", "Membership admission conflicted with another change. Try again.", requestID(r))
		default:
			writeProblem(w, http.StatusConflict, "invitation-accept-failed", "This invitation cannot be accepted. Verify that your account email matches and is verified. The invitation may have expired, been revoked, or lost authorization, or its roles may have changed. Ask the inviter to review the access and send a new invitation.", requestID(r))
		}
		return
	}
	writeJSON(w, http.StatusOK, invitationContinuationAcceptResult{WorkspaceID: workspaceID})
}
