package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type invitationProofStatus struct {
	Valid bool   `json:"valid"`
	Email string `json:"email,omitempty"`
}

type invitationProofCompleteResult struct {
	WorkspaceID        identity.WorkspaceID `json:"workspaceId"`
	SessionSecret      string               `json:"sessionSecret"`
	CSRFSecret         string               `json:"csrfSecret"`
	ExpiresAt          time.Time            `json:"expiresAt"`
	NotificationFailed bool                 `json:"notificationFailed"`
}

// invitationProofCheck reports whether an invitation email-proof token is
// currently usable, without consuming it, and returns the invited email the
// legacy page shows. The token travels in the JSON body only; this
// unauthenticated read is guarded by the service credential and exact-origin
// middleware, matching the legacy signed-out proof page.
func (h *Handler) invitationProofCheck(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-proof-check-failed", "Unable to check the invitation link. Please try again.", requestID(r))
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
	invitation, err := h.identity.InvitationForEmailVerification(r.Context(), input.Token)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeJSON(w, http.StatusOK, invitationProofStatus{Valid: false})
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-proof-check-failed", "Unable to check the invitation link. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, invitationProofStatus{Valid: true, Email: invitation.Email})
}

// invitationProofComplete mirrors the legacy proof POST: create the invited
// account, accept the invitation, and open a session whose secrets go only
// to the BFF. The returned workspace is the safe continuation target. A
// membership-notification failure still signs the new user in (legacy notice
// state) and is flagged for the page. Token validity is checked first so a
// dead link reports the dead link; a weak password leaves the token usable.
func (h *Handler) invitationProofComplete(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-proof-failed", "Unable to create the account. Please try again.", requestID(r))
		return
	}
	var input struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	ctx := r.Context()
	if _, err := h.identity.InvitationForEmailVerification(ctx, input.Token); errors.Is(err, identity.ErrInvalidInvitation) {
		writeProblem(w, http.StatusUnprocessableEntity, "invitation-token-invalid", "This invitation link is unavailable.", requestID(r))
		return
	} else if err != nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-proof-failed", "Unable to create the account. Please try again.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	userID, workspaceID, err := h.identity.CreateInvitedLocalUser(ctx, input.Token, input.Password, audit)
	notificationFailed := errors.Is(err, identity.ErrMembershipNotification) && userID != 0
	if err != nil && !notificationFailed {
		switch {
		case errors.Is(err, identity.ErrManagedMembershipCapacity):
			writeProblem(w, http.StatusUnprocessableEntity, "invitation-capacity-reached", "This workspace has reached its membership limit.", requestID(r))
		case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
			writeProblem(w, http.StatusUnprocessableEntity, "invitation-capacity-unknown", "Membership capacity could not be verified. Please try again.", requestID(r))
		case errors.Is(err, identity.ErrManagedWorkspaceAdmissionRetry):
			writeProblem(w, http.StatusUnprocessableEntity, "invitation-admission-retry", "Membership admission conflicted. Please try again.", requestID(r))
		case len(input.Password) < 12 || len(input.Password) > 1024:
			writeProblem(w, http.StatusUnprocessableEntity, "invitation-password-invalid", "The password must be 12 to 1024 UTF-8 bytes.", requestID(r))
		case errors.Is(err, identity.ErrInvalidInvitation):
			writeProblem(w, http.StatusUnprocessableEntity, "invitation-registration-failed", "We could not create an account from this invitation. Sign in if you already have an account, check the password, or ask the inviter to send a new link.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "invitation-proof-failed", "Unable to create the account. Please try again.", requestID(r))
		}
		return
	}
	session, err := h.identity.CreateSession(ctx, userID, "local", "", 0, audit)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-proof-failed", "Unable to create the account. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, invitationProofCompleteResult{
		WorkspaceID:        workspaceID,
		SessionSecret:      session.Secret,
		CSRFSecret:         session.CSRFSecret,
		ExpiresAt:          session.ExpiresAt,
		NotificationFailed: notificationFailed,
	})
}
