package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedInvitationProofStatus struct {
	Valid bool   `json:"valid"`
	Email string `json:"email,omitempty"`
}

type managedInvitationProofCompleteResult struct {
	HandoffToken     string    `json:"handoffToken"`
	Binding          string    `json:"binding"`
	HandoffExpiresAt time.Time `json:"handoffExpiresAt"`
	SessionSecret    string    `json:"sessionSecret,omitempty"`
	CSRFSecret       string    `json:"csrfSecret,omitempty"`
	SessionExpiresAt time.Time `json:"sessionExpiresAt,omitempty"`
}

// managedInvitationProofCheck reports whether a managed-invitation email-proof
// token is currently usable, without consuming it, and returns the invited
// email. The token travels in the JSON body only; this unauthenticated read
// is guarded by the service credential and exact-origin middleware, matching
// the legacy signed-out proof page.
func (h *Handler) managedInvitationProofCheck(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-proof-failed", "Unable to check the invitation link. Please try again.", requestID(r))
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
	email, err := h.identity.ManagedInvitationForEmailVerification(r.Context(), input.Token)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeJSON(w, http.StatusOK, managedInvitationProofStatus{Valid: false})
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-proof-failed", "Unable to check the invitation link. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, managedInvitationProofStatus{Valid: true, Email: email})
}

// managedInvitationProofComplete mirrors the legacy proof POST: create the
// invited account, mint a continuation handoff, and open a session whose
// secrets go only to the BFF. Token validity is checked first so a dead link
// reports the dead link; a weak password leaves the token usable. When
// session creation fails the handoff still returns (session fields empty),
// matching the legacy redirect to sign-in with the continuation as return
// target.
func (h *Handler) managedInvitationProofComplete(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-proof-failed", "Unable to create the account. Please try again.", requestID(r))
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
	if _, err := h.identity.ManagedInvitationForEmailVerification(ctx, input.Token); errors.Is(err, identity.ErrInvalidInvitation) {
		writeProblem(w, http.StatusUnprocessableEntity, "managed-invitation-token-invalid", "This invitation link is unavailable.", requestID(r))
		return
	} else if err != nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-proof-failed", "Unable to create the account. Please try again.", requestID(r))
		return
	}
	if len(input.Password) < 12 || len(input.Password) > 1024 {
		writeProblem(w, http.StatusUnprocessableEntity, "managed-invitation-password-invalid", "The password must be 12 to 1024 UTF-8 bytes.", requestID(r))
		return
	}
	userID, handoff, err := h.identity.RegisterManagedWorkspaceInvitee(ctx, input.Token, input.Password)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeProblem(w, http.StatusUnprocessableEntity, "managed-invitation-registration-failed", "The account could not be created. The link may have expired or the account may already exist.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-proof-failed", "Unable to create the account. Please try again.", requestID(r))
		return
	}
	result := managedInvitationProofCompleteResult{
		HandoffToken:     handoff.Token,
		Binding:          handoff.Binding,
		HandoffExpiresAt: handoff.ExpiresAt,
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if session, err := h.identity.CreateSession(ctx, userID, "local", "", 0, audit); err == nil {
		result.SessionSecret = session.Secret
		result.CSRFSecret = session.CSRFSecret
		result.SessionExpiresAt = session.ExpiresAt
	}
	writeJSON(w, http.StatusOK, result)
}
