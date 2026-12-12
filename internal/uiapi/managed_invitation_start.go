package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedInvitationStartStatus struct {
	Valid        bool      `json:"valid"`
	HandoffToken string    `json:"handoffToken,omitempty"`
	Binding      string    `json:"binding,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitempty"`
}

// managedInvitationStart mirrors the legacy GET /managed-invitations/{secret}:
// a usable secret opens a return handoff (the invitation itself stays
// unconsumed) whose token and binding go only to the BFF, which sets them as
// cookies for the continuation page. Unknown, expired, revoked, and used
// secrets all report unavailable with no handoff secret. The token travels
// in the JSON body only; this unauthenticated read is guarded by the service
// credential and exact-origin middleware, matching the legacy signed-out
// start page.
func (h *Handler) managedInvitationStart(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-start-failed", "Unable to check the invitation link. Please try again.", requestID(r))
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
	handoff, err := h.identity.BeginManagedWorkspaceInvitationReturn(r.Context(), input.Token)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeJSON(w, http.StatusOK, managedInvitationStartStatus{Valid: false})
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "managed-invitation-start-failed", "Unable to check the invitation link. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, managedInvitationStartStatus{
		Valid:        true,
		HandoffToken: handoff.Token,
		Binding:      handoff.Binding,
		ExpiresAt:    handoff.ExpiresAt,
	})
}
