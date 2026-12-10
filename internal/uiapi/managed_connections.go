package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

// managedConnectionService is the workspaceemail surface the legacy page
// used: review a managed connection snapshot and apply or remove it by
// review token. The service rechecks the connections management grant on
// every call; this adapter only authenticates the session and workspace
// read gate the legacy page applied first.
type managedConnectionService interface {
	Managed(context.Context, identity.Principal, identity.WorkspaceID) (workspaceemail.ManagedView, error)
	ApplyManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error
	RemoveManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error
}

type managedConnectionSummaryJSON struct {
	Configured      bool   `json:"configured"`
	Provider        string `json:"provider"`
	SenderAddress   string `json:"senderAddress"`
	SenderName      string `json:"senderName"`
	ManagerID       int64  `json:"managerId"`
	ManagerName     string `json:"managerName"`
	Locked          bool   `json:"locked"`
	InstanceDefault bool   `json:"instanceDefault"`
}

type managedConnectionsContextJSON struct {
	WorkspaceID     int64                         `json:"workspaceId"`
	TargetID        int64                         `json:"targetId"`
	TargetName      string                        `json:"targetName"`
	ReviewToken     string                        `json:"reviewToken"`
	Effective       managedConnectionSummaryJSON  `json:"effective"`
	Source          managedConnectionSummaryJSON  `json:"source"`
	Applied         *managedConnectionSummaryJSON `json:"applied"`
	AfterApply      managedConnectionSummaryJSON  `json:"afterApply"`
	AfterRemoval    managedConnectionSummaryJSON  `json:"afterRemoval"`
	AppliedOutdated bool                          `json:"appliedOutdated"`
	DeliveryFailed  bool                          `json:"deliveryFailed"`
}

type managedConnectionMutationRequestJSON struct {
	ReviewToken string `json:"reviewToken"`
}

type managedConnectionMutationResultJSON struct {
	Status string `json:"status"`
}

func summaryJSON(summary workspaceemail.ConnectionSummary) managedConnectionSummaryJSON {
	return managedConnectionSummaryJSON{
		Configured: summary.Configured, Provider: summary.Provider,
		SenderAddress: summary.SenderAddress, SenderName: summary.SenderName,
		ManagerID: int64(summary.ManagerID), ManagerName: summary.ManagerName,
		Locked: summary.Locked, InstanceDefault: summary.InstanceDefault,
	}
}

// managedConnectionsActor mirrors the legacy page gate: a session with
// workspace:read in the managing workspace. The connections grant itself
// is rechecked by the workspaceemail service on every operation.
func (h *Handler) managedConnectionsActor(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.WorkspaceID, bool) {
	if h.managedConnections == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return identity.Principal{}, 0, false
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Principal{}, 0, false
	}
	actor, err := h.identity.Authorize(r.Context(), session.UserID, identity.WorkspaceID(parsedWorkspace), identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "managed-connections-denied", "Only managers of this workspace can view managed connections.", requestID(r))
		return identity.Principal{}, 0, false
	}
	parsedTarget, err := strconv.ParseInt(r.PathValue("targetId"), 10, 64)
	if err != nil || parsedTarget <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", requestID(r))
		return identity.Principal{}, 0, false
	}
	return actor, identity.WorkspaceID(parsedTarget), true
}

func (h *Handler) managedConnectionsContext(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedConnectionsActor(w, r)
	if !ok {
		return
	}
	view, err := h.managedConnections.Managed(r.Context(), actor, targetID)
	if err != nil {
		h.writeManagedConnectionsProblem(w, r, actor, targetID, err)
		return
	}
	result := managedConnectionsContextJSON{
		WorkspaceID:     int64(actor.WorkspaceID),
		TargetID:        int64(targetID),
		TargetName:      view.TargetName,
		ReviewToken:     view.ReviewToken,
		Effective:       summaryJSON(view.Effective),
		Source:          summaryJSON(view.Source),
		AfterApply:      summaryJSON(view.AfterApply),
		AfterRemoval:    summaryJSON(view.AfterRemoval),
		AppliedOutdated: view.AppliedOutdated,
		DeliveryFailed:  view.DeliveryFailed,
	}
	if view.Applied != nil {
		applied := summaryJSON(*view.Applied)
		result.Applied = &applied
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) managedConnectionApply(w http.ResponseWriter, r *http.Request) {
	h.managedConnectionMutation(w, r, true)
}

func (h *Handler) managedConnectionRemove(w http.ResponseWriter, r *http.Request) {
	h.managedConnectionMutation(w, r, false)
}

func (h *Handler) managedConnectionMutation(w http.ResponseWriter, r *http.Request, apply bool) {
	actor, targetID, ok := h.managedConnectionsActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input managedConnectionMutationRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.ReviewToken == "" {
		writeProblem(w, http.StatusBadRequest, "invalid-review", "Review the connection snapshot before confirming.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	var err error
	status := "removed"
	if apply {
		status = "applied"
		err = h.managedConnections.ApplyManaged(r.Context(), actor, targetID, input.ReviewToken, audit)
	} else {
		err = h.managedConnections.RemoveManaged(r.Context(), actor, targetID, input.ReviewToken, audit)
	}
	if err != nil {
		h.writeManagedConnectionsProblem(w, r, actor, targetID, err)
		return
	}
	writeJSON(w, http.StatusOK, managedConnectionMutationResultJSON{Status: status})
}

// writeManagedConnectionsProblem maps service errors onto the legacy
// page's connection states. A forbidden result on a target the actor does
// not manage at all is the invalid-target state; a managed target without
// the connections grant (or after losing it) is denied.
func (h *Handler) writeManagedConnectionsProblem(w http.ResponseWriter, r *http.Request, actor identity.Principal, targetID identity.WorkspaceID, err error) {
	var loginErr *workspaceemail.LoginError
	switch {
	case errors.Is(err, workspaceemail.ErrManagedReviewStale):
		writeProblem(w, http.StatusConflict, "connection-stale", "The connection or authority changed. Review the current configuration again before confirming.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		h.writeManagedConnectionsForbidden(w, r, actor, targetID)
	case errors.Is(err, appmail.ErrNotConfigured):
		writeProblem(w, http.StatusConflict, "connection-unavailable", "No valid source or fallback connection is available. Configure one and try again.", requestID(r))
	case errors.Is(err, workspaceemail.ErrUnreadable), errors.As(err, &loginErr):
		writeProblem(w, http.StatusConflict, "connection-failed", "The connection could not be updated. Check the source configuration and try again. Nothing was changed.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "managed-connections-failed", "The connection could not be loaded or updated. Try again.", requestID(r))
	}
}

func (h *Handler) writeManagedConnectionsForbidden(w http.ResponseWriter, r *http.Request, actor identity.Principal, targetID identity.WorkspaceID) {
	known, checked := false, false
	for _, list := range []func(context.Context, identity.Principal) ([]identity.WorkspaceSummary, error){
		h.identity.ListManagedWorkspaces,
		h.identity.ListManagedWorkspaceDescendants,
	} {
		items, err := list(r.Context(), actor)
		if err != nil {
			continue
		}
		checked = true
		for _, item := range items {
			if item.ID == targetID {
				known = true
			}
		}
	}
	if checked && !known {
		writeProblem(w, http.StatusForbidden, "target-invalid", "The target workspace is not managed here. It may have been removed or transferred.", requestID(r))
		return
	}
	writeProblem(w, http.StatusForbidden, "managed-connections-denied", "You need the connections management grant for this target. Ask an owner to review your management grants.", requestID(r))
}
