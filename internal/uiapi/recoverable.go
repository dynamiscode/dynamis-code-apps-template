package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type recoverableWorkspaceJSON struct {
	WorkspaceID       int64     `json:"workspaceId"`
	WorkspaceName     string    `json:"workspaceName"`
	ManagerID         int64     `json:"managerId"`
	ManagerName       string    `json:"managerName"`
	RecoveryDeadline  time.Time `json:"recoveryDeadline"`
	UnavailableReason string    `json:"unavailableReason"`
}

// recoverableActor resolves the session secret to the recovery principal:
// the same gate the legacy page used, so a session that still owes MFA
// cannot list or restore until it completes it.
func (h *Handler) recoverableActor(w http.ResponseWriter, r *http.Request) (identity.Principal, bool) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return identity.Principal{}, false
	}
	actor, err := h.identity.AuthenticateRecoverySession(r.Context(), secret)
	switch {
	case errors.Is(err, identity.ErrMFARequired):
		writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
		return identity.Principal{}, false
	case err != nil:
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return identity.Principal{}, false
	}
	return actor, true
}

// recoverableWorkspaces lists the caller's deleted workspaces that are
// still inside their recovery window. Eligibility is the deletion-owner
// roster enforced by the identity service; other users' rows never appear.
func (h *Handler) recoverableWorkspaces(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.recoverableActor(w, r)
	if !ok {
		return
	}
	items, err := h.identity.ListRecoverableWorkspaces(r.Context(), actor)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "forbidden", "Workspace recovery is not available.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "recoverable-failed", "Unable to load recoverable workspaces.", requestID(r))
		return
	}
	listed := make([]recoverableWorkspaceJSON, 0, len(items))
	for _, item := range items {
		listed = append(listed, recoverableWorkspaceJSON{
			WorkspaceID:       int64(item.WorkspaceID),
			WorkspaceName:     item.WorkspaceName,
			ManagerID:         int64(item.ManagerID),
			ManagerName:       item.ManagerName,
			RecoveryDeadline:  item.RecoveryDeadline,
			UnavailableReason: item.UnavailableReason,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Workspaces []recoverableWorkspaceJSON `json:"workspaces"`
	}{Workspaces: listed})
}

// restoreRecoverableWorkspace restores one deleted workspace through the
// existing identity service. Session + CSRF + explicit confirmation are
// required; a workspace the caller does not own is one concealed 404, and
// a workspace whose recovery window or manager is gone is a 409.
func (h *Handler) restoreRecoverableWorkspace(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Confirm the restoration before continuing.", requestID(r))
		return
	}
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested workspace was not found.", requestID(r))
		return
	}
	actor, ok := h.recoverableActor(w, r)
	if !ok {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.RestoreWorkspace(r.Context(), actor, identity.WorkspaceID(parsed), audit); err != nil {
		switch {
		case errors.Is(err, identity.ErrWorkspaceRecoveryUnavailable):
			writeProblem(w, http.StatusConflict, "workspace-recovery-unavailable", "The workspace cannot currently be restored.", requestID(r))
		case errors.Is(err, identity.ErrNotFound), errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusNotFound, "not-found", "The requested workspace was not found.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "recoverable-failed", "Unable to restore the workspace.", requestID(r))
		}
		return
	}
	writeJSON(w, http.StatusOK, struct {
		WorkspaceID int64 `json:"workspaceId"`
		Restored    bool  `json:"restored"`
	}{WorkspaceID: parsed, Restored: true})
}
