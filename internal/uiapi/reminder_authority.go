package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

// reminderAuthorityService is the slice of the clients-scheduling service the
// private UI adapter drives. The service re-authorizes workspace:update and
// validates the token's scopes and features inside its transaction.
type reminderAuthorityService interface {
	SetReminderAuthority(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, user identity.UserID, token identity.APITokenID) error
	ReminderStatus(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (catalogclients.ReminderStatus, error)
}

type reminderTokenJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type reminderAuthorityContextJSON struct {
	WorkspaceID      int64               `json:"workspaceId"`
	Status           string              `json:"status"`
	FailedDeliveries bool                `json:"failedDeliveries"`
	Tokens           []reminderTokenJSON `json:"tokens"`
}

func parseReminderWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

func (h *Handler) reminderActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// reminderContext builds the facts the legacy page renders: the caller's
// active API tokens and the workspace reminder status (disabled, configured
// but invalid, or enabled), exactly as renderAuthority derived them.
func (h *Handler) reminderContext(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID) (reminderAuthorityContextJSON, bool) {
	ctx := r.Context()
	status, err := h.reminderAuthority.ReminderStatus(ctx, principal, workspaceID)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		} else {
			writeProblem(w, http.StatusInternalServerError, "reminder-authority-failed", "Unable to load reminder delivery settings.", requestID(r))
		}
		return reminderAuthorityContextJSON{}, false
	}
	tokens, err := h.identity.ListAPITokens(ctx, principal)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "reminder-authority-failed", "Unable to load reminder delivery settings.", requestID(r))
		return reminderAuthorityContextJSON{}, false
	}
	name := "disabled"
	if status.Configured {
		name = "invalid"
		if status.Enabled {
			name = "enabled"
		}
	}
	out := reminderAuthorityContextJSON{
		WorkspaceID: int64(workspaceID), Status: name, FailedDeliveries: status.FailedDeliveries,
		Tokens: make([]reminderTokenJSON, 0),
	}
	now := time.Now()
	for _, token := range tokens {
		if token.RevokedAt == nil && (token.ExpiresAt == nil || token.ExpiresAt.After(now)) {
			out.Tokens = append(out.Tokens, reminderTokenJSON{ID: token.ID.String(), Name: token.Name})
		}
	}
	return out, true
}

// workspaceReminderAuthority serves the reminder-authority read: session and
// workspace:update, matching the legacy page gate.
func (h *Handler) workspaceReminderAuthority(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseReminderWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.reminderActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	contextOut, ok := h.reminderContext(w, r, principal, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, contextOut)
}

type reminderAuthorityRequestJSON struct {
	Action  string `json:"action"`
	TokenID string `json:"tokenId"`
}

// updateReminderAuthority saves or clears the reminder token, mirroring the
// legacy form actions. Session + CSRF required; an unusable token is a
// field-level 422 so the BFF can attach it to the select.
func (h *Handler) updateReminderAuthority(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseReminderWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.reminderActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input reminderAuthorityRequestJSON
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	var token identity.APITokenID
	switch input.Action {
	case "save":
		parsed, err := identity.ParseAPITokenID(input.TokenID)
		if err != nil || parsed == 0 {
			writeProblem(w, http.StatusUnprocessableEntity, "reminder-token-invalid", "The token cannot be used for reminder delivery.", requestID(r))
			return
		}
		token = parsed
	case "clear":
	default:
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The reminder action is invalid.", requestID(r))
		return
	}
	if err := h.reminderAuthority.SetReminderAuthority(r.Context(), principal, workspaceID, principal.UserID, token); err != nil {
		switch {
		case errors.Is(err, identity.ErrForbidden), errors.Is(err, identity.ErrNotFound):
			writeProblem(w, http.StatusUnprocessableEntity, "reminder-token-invalid", "The token cannot be used for reminder delivery.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "reminder-authority-failed", "Unable to save reminder delivery settings.", requestID(r))
		}
		return
	}
	contextOut, ok := h.reminderContext(w, r, principal, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, contextOut)
}
