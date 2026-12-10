package uiapi

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// Client write-result contract (DCS-414): the browser returns only to
// /workspaces/$workspaceId/clients/result. Go owns the gate via
// GET /_internal/ui/v1/workspaces/{workspaceId}/clients/result. The
// legacy page (clientWriteResult) required only a workspace-member
// session (workspaceSession with no permission), so any member who
// performed a write that Go concealed — a write-only create or update
// — lands here; the response carries no client id, name, or result
// token, matching the legacy static page. A non-member is concealed
// with 404, as the legacy workspace denial did.
type clientWriteResultContextJSON struct {
	WorkspaceID int64 `json:"workspaceId"`
}

func (h *Handler) clientWriteResultContext(w http.ResponseWriter, r *http.Request) {

	if _, ok := h.accountSession(w, r); !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	if _, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, ""); err != nil {
		switch {
		case errors.Is(err, identity.ErrMFARequired):
			writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
		case errors.Is(err, identity.ErrInvalidSession):
			writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusNotFound, "client-result-not-found", "The requested client result is not available.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "client-result-failed", "Unable to load the client result.", requestID(r))
		}
		return
	}
	writeJSON(w, http.StatusOK, clientWriteResultContextJSON{WorkspaceID: int64(workspaceID)})
}
