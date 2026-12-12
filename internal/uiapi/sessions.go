package uiapi

import (
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type accountSessionJSON struct {
	ID             string    `json:"id"`
	AuthMethod     string    `json:"authMethod"`
	OIDCProviderID *string   `json:"oidcProviderId"`
	CreatedAt      time.Time `json:"createdAt"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

// accountSessions lists the current user's sessions that have not been
// revoked, newest first, with the current session marked. Expired sessions
// stay listed (the page shows them as expired); revoked ones drop out, so
// revoking another device removes its row on the next load. No session or
// CSRF secret ever leaves Go.
func (h *Handler) accountSessions(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	sessions, err := h.identity.ListSessions(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "sessions-failed", "Unable to load sessions.", requestID(r))
		return
	}
	listed := make([]accountSessionJSON, 0, len(sessions))
	for _, listedSession := range sessions {
		if listedSession.RevokedAt != nil {
			continue
		}
		entry := accountSessionJSON{
			ID: listedSession.ID, AuthMethod: listedSession.AuthMethod,
			CreatedAt: listedSession.CreatedAt, ExpiresAt: listedSession.ExpiresAt,
		}
		if listedSession.OIDCProviderID != "" {
			provider := listedSession.OIDCProviderID
			entry.OIDCProviderID = &provider
		}
		listed = append(listed, entry)
	}
	writeJSON(w, http.StatusOK, struct {
		CurrentSessionID string               `json:"currentSessionId"`
		Sessions         []accountSessionJSON `json:"sessions"`
	}{session.ID, listed})
}

// accountSessionRevoke revokes one of the current user's sessions through
// the existing identity service. Session + CSRF required. Unknown, foreign,
// expired-already, or already-revoked ids are one concealed 409, matching
// the legacy page. Revoking the current session reports it so the BFF can
// end the local session.
func (h *Handler) accountSessionRevoke(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	targetID := r.PathValue("sessionId")
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if _, err := h.identity.RevokeSession(r.Context(), session.UserID, targetID, audit); err != nil {
		if errors.Is(err, identity.ErrInvalidSession) {
			writeProblem(w, http.StatusConflict, "session-unavailable", "This session is no longer available.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "sessions-failed", "Unable to revoke session.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		RevokedSessionID      string `json:"revokedSessionId"`
		CurrentSessionRevoked bool   `json:"currentSessionRevoked"`
	}{targetID, targetID == session.ID})
}
