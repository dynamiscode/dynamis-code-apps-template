package httpapi

import (
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type lifecycleChild struct {
	ID   identity.WorkspaceID `json:"id"`
	Name string               `json:"name"`
}
type deletionPreview struct {
	WorkspaceID      identity.WorkspaceID                `json:"workspaceId"`
	WorkspaceName    string                              `json:"workspaceName"`
	ManagerID        identity.WorkspaceID                `json:"managerId"`
	ManagerName      string                              `json:"managerName"`
	DirectChildren   []lifecycleChild                    `json:"directChildren"`
	RecoveryDeadline time.Time                           `json:"recoveryDeadline"`
	ScheduledAt      *time.Time                          `json:"scheduledAt"`
	ConsequenceToken string                              `json:"consequenceToken"`
	AffectedControls []string                            `json:"affectedControls"`
	ControlDetails   []identity.WorkspaceDeletionControl `json:"controlDetails"`
}
type recoverableWorkspace struct {
	WorkspaceID       identity.WorkspaceID `json:"workspaceId"`
	WorkspaceName     string               `json:"workspaceName"`
	ManagerID         identity.WorkspaceID `json:"managerId"`
	ManagerName       string               `json:"managerName"`
	RecoveryDeadline  time.Time            `json:"recoveryDeadline"`
	UnavailableReason string               `json:"unavailableReason"`
}

func (h *handler) workspaceDeletion(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId")), identity.WorkspaceDelete)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		v, err := h.identity.PreviewWorkspaceDeletion(r.Context(), actor)
		if err != nil {
			h.lifecycleProblem(w, r, err)
			return
		}
		children := make([]lifecycleChild, 0, len(v.DirectChildren))
		for _, child := range v.DirectChildren {
			children = append(children, lifecycleChild{ID: child.ID, Name: child.Name})
		}
		if v.AffectedControls == nil {
			v.AffectedControls = []string{}
		}
		if v.ControlDetails == nil {
			v.ControlDetails = []identity.WorkspaceDeletionControl{}
		}
		writeJSON(w, http.StatusOK, deletionPreview{
			WorkspaceID: v.WorkspaceID, WorkspaceName: v.WorkspaceName,
			ManagerID: v.ManagerID, ManagerName: v.ManagerName, DirectChildren: children,
			RecoveryDeadline: v.RecoveryDeadline, ScheduledAt: v.ScheduledAt,
			ConsequenceToken: v.ConsequenceToken, AffectedControls: v.AffectedControls,
			ControlDetails: v.ControlDetails,
		})
		return
	}
	var err error
	switch r.Method {
	case http.MethodPut:
		var input struct {
			At               *time.Time `json:"at"`
			ConsequenceToken string     `json:"consequenceToken"`
		}
		if e := decodeJSON(r, &input); e != nil {
			h.badJSON(w, r, e)
			return
		}
		if input.At == nil || input.ConsequenceToken == "" {
			h.invalidRequest(w, r, "A scheduled date and preview token are required.")
			return
		}
		err = h.identity.ScheduleWorkspaceDeletion(r.Context(), actor, *input.At, input.ConsequenceToken, h.auditContext(r))
	case http.MethodDelete:
		err = h.identity.CancelWorkspaceDeletion(r.Context(), actor, h.auditContext(r))
	case http.MethodPost:
		var input struct {
			ConsequenceToken string `json:"consequenceToken"`
		}
		if e := decodeJSON(r, &input); e != nil {
			h.badJSON(w, r, e)
			return
		}
		if input.ConsequenceToken == "" {
			h.invalidRequest(w, r, "A preview token is required.")
			return
		}
		err = h.identity.DeleteWorkspace(r.Context(), actor, input.ConsequenceToken, h.auditContext(r))
	}
	if err != nil {
		h.lifecycleProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) workspaceRecovery(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	permission := identity.WorkspaceRead
	if r.Method == http.MethodPost {
		permission = identity.WorkspaceUpdate
	}
	actor, ok := h.bearerPrincipal(w, r, permission)
	if !ok {
		return
	}
	if r.Method == http.MethodPost {
		workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
		if workspace == 0 {
			notFoundProblem(w, r)
			return
		}
		if err := h.identity.RestoreWorkspace(r.Context(), actor, workspace, h.auditContext(r)); err != nil {
			h.lifecycleProblem(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	items, err := h.identity.ListRecoverableWorkspaces(r.Context(), actor)
	if err != nil {
		h.lifecycleProblem(w, r, err)
		return
	}
	result := make([]recoverableWorkspace, 0, len(items))
	for _, v := range items {
		result = append(result, recoverableWorkspace{v.WorkspaceID, v.WorkspaceName, v.ManagerID, v.ManagerName, v.RecoveryDeadline, v.UnavailableReason})
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": result})
}

func (h *handler) lifecycleProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrWorkspaceDeletionRoot):
		writeProblem(w, r, http.StatusConflict, "workspace-deletion-root", "An unmanaged root workspace cannot be deleted. Contact an instance administrator for assistance.")
	case errors.Is(err, identity.ErrWorkspaceDeletionChanged):
		writeProblem(w, r, http.StatusConflict, "workspace-deletion-changed", "Deletion consequences changed. Review them again.")
	case errors.Is(err, identity.ErrWorkspaceRecoveryUnavailable):
		writeProblem(w, r, http.StatusConflict, "workspace-recovery-unavailable", "The workspace cannot currently be restored.")
	case errors.Is(err, identity.ErrNotFound), errors.Is(err, identity.ErrForbidden):
		notFoundProblem(w, r)
	case errors.Is(err, identity.ErrInvalidProfile):
		h.invalidRequest(w, r, "The request is invalid.")
	default:
		h.internal(w, r)
	}
}
