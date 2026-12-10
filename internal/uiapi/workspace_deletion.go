package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type deletionChildJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type deletionPreviewJSON struct {
	WorkspaceID      int64                               `json:"workspaceId"`
	WorkspaceName    string                              `json:"workspaceName"`
	ManagerID        int64                               `json:"managerId"`
	ManagerName      string                              `json:"managerName"`
	DirectChildren   []deletionChildJSON                 `json:"directChildren"`
	RecoveryDeadline time.Time                           `json:"recoveryDeadline"`
	ScheduledAt      *time.Time                          `json:"scheduledAt"`
	ConsequenceToken string                              `json:"consequenceToken"`
	AffectedControls []string                            `json:"affectedControls"`
	ControlDetails   []identity.WorkspaceDeletionControl `json:"controlDetails"`
}

// deletionActor resolves the session and the workspace-delete authority for
// the deletion operations. The identity service rechecks owner-only deletion
// inside its own transaction; this gate only shapes the denied response.
func (h *Handler) deletionActor(w http.ResponseWriter, r *http.Request) (identity.Principal, int64, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Principal{}, 0, false
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, identity.WorkspaceID(parsed), identity.WorkspaceDelete)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, 0, false
	}
	return principal, parsed, true
}

func (h *Handler) deletionProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrWorkspaceDeletionRoot):
		writeProblem(w, http.StatusConflict, "workspace-deletion-root", "An unmanaged root workspace cannot be deleted. Contact an instance administrator for assistance.", requestID(r))
	case errors.Is(err, identity.ErrWorkspaceDeletionChanged):
		writeProblem(w, http.StatusConflict, "workspace-deletion-changed", "Deletion consequences changed. Review them again.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
	case errors.Is(err, identity.ErrInvalidProfile):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-deletion", "Check the confirmation and future deletion date, then try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "workspace-deletion-failed", "Unable to complete the deletion request.", requestID(r))
	}
}

func (h *Handler) workspaceDeletionPreview(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := h.deletionActor(w, r)
	if !ok {
		return
	}
	preview, err := h.identity.PreviewWorkspaceDeletion(r.Context(), actor)
	if err != nil {
		h.deletionProblem(w, r, err)
		return
	}
	children := make([]deletionChildJSON, 0, len(preview.DirectChildren))
	for _, child := range preview.DirectChildren {
		children = append(children, deletionChildJSON{ID: int64(child.ID), Name: child.Name})
	}
	affected := preview.AffectedControls
	if affected == nil {
		affected = []string{}
	}
	details := preview.ControlDetails
	if details == nil {
		details = []identity.WorkspaceDeletionControl{}
	}
	writeJSON(w, http.StatusOK, deletionPreviewJSON{
		WorkspaceID: int64(preview.WorkspaceID), WorkspaceName: preview.WorkspaceName,
		ManagerID: int64(preview.ManagerID), ManagerName: preview.ManagerName,
		DirectChildren: children, RecoveryDeadline: preview.RecoveryDeadline,
		ScheduledAt: preview.ScheduledAt, ConsequenceToken: preview.ConsequenceToken,
		AffectedControls: affected, ControlDetails: details,
	})
}

type deletionMutationInput struct {
	Confirm          bool   `json:"confirm"`
	ConsequenceToken string `json:"consequenceToken"`
	At               string `json:"at"`
}

// deletionMutation runs one confirmed deletion command. Session and CSRF are
// checked before the body, so a request without either never reaches the
// destructive service call; the service then rechecks owner authority and
// the consequence token against the current snapshot.
func (h *Handler) deletionMutation(w http.ResponseWriter, r *http.Request, command string) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input deletionMutationInput
	if command != "cancel" {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
			return
		}
		if !input.Confirm || input.ConsequenceToken == "" {
			writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Check the confirmation and future deletion date, then try again.", requestID(r))
			return
		}
	}
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	actor, err := h.identity.Authorize(r.Context(), session.UserID, identity.WorkspaceID(parsed), identity.WorkspaceDelete)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	result := map[string]any{"workspaceId": parsed}
	switch command {
	case "delete":
		if err := h.identity.DeleteWorkspace(r.Context(), actor, input.ConsequenceToken, audit); err != nil {
			h.deletionProblem(w, r, err)
			return
		}
		result["deleted"] = true
	case "schedule":
		at, parseErr := time.Parse(time.RFC3339, input.At)
		if parseErr != nil {
			writeProblem(w, http.StatusUnprocessableEntity, "invalid-deletion", "Check the confirmation and future deletion date, then try again.", requestID(r))
			return
		}
		if err := h.identity.ScheduleWorkspaceDeletion(r.Context(), actor, at, input.ConsequenceToken, audit); err != nil {
			h.deletionProblem(w, r, err)
			return
		}
		result["scheduled"] = true
		result["scheduledAt"] = at.UTC()
	case "cancel":
		if err := h.identity.CancelWorkspaceDeletion(r.Context(), actor, audit); err != nil {
			h.deletionProblem(w, r, err)
			return
		}
		result["canceled"] = true
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) deleteWorkspace(w http.ResponseWriter, r *http.Request) {
	h.deletionMutation(w, r, "delete")
}

func (h *Handler) scheduleWorkspaceDeletion(w http.ResponseWriter, r *http.Request) {
	h.deletionMutation(w, r, "schedule")
}

func (h *Handler) cancelWorkspaceDeletion(w http.ResponseWriter, r *http.Request) {
	h.deletionMutation(w, r, "cancel")
}
