package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedGrantSourceJSON struct {
	WorkspaceID   int64                     `json:"workspaceId"`
	WorkspaceName string                    `json:"workspaceName"`
	Grants        identity.ManagementGrants `json:"grants"`
}

type managedGrantPendingJSON struct {
	Grants     identity.ManagementGrants          `json:"grants"`
	ExpiresAt  string                             `json:"expiresAt,omitempty"`
	Expired    bool                               `json:"expired"`
	Stale      bool                               `json:"stale"`
	Controls   *identity.ManagementPresetControls `json:"controls"`
	Connection *identity.PresetConnectionSummary  `json:"connection"`
}

type managedGrantChangeJSON struct {
	Action            string `json:"action"`
	ManagingWorkspace string `json:"managingWorkspace"`
	CreatedAt         string `json:"createdAt"`
}

type managedGrantsContextJSON struct {
	WorkspaceID           int64                     `json:"workspaceId"`
	TargetID              int64                     `json:"targetId"`
	TargetName            string                    `json:"targetName"`
	ManagingWorkspaceID   int64                     `json:"managingWorkspaceId"`
	ManagingWorkspaceName string                    `json:"managingWorkspaceName"`
	Manager               bool                      `json:"manager"`
	Revision              int64                     `json:"revision"`
	Direct                identity.ManagementGrants `json:"direct"`
	Effective             identity.ManagementGrants `json:"effective"`
	Sources               []managedGrantSourceJSON  `json:"sources"`
	Pending               *managedGrantPendingJSON  `json:"pending"`
	Changes               []managedGrantChangeJSON  `json:"changes"`
}

type managedGrantsRevisionRequestJSON struct {
	Revision int64                     `json:"revision"`
	Grants   identity.ManagementGrants `json:"grants"`
}

type managedGrantsPreviewResultJSON struct {
	ReviewToken string                    `json:"reviewToken"`
	Impact      identity.ManagementGrants `json:"impact"`
}

type managedGrantsApplyRequestJSON struct {
	Revision    int64                     `json:"revision"`
	Grants      identity.ManagementGrants `json:"grants"`
	ReviewToken string                    `json:"reviewToken"`
}

type managedGrantsApplyResultJSON struct {
	Status    string `json:"status"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

const grantsTimeLayout = "2006-01-02T15:04:05.000000000Z"

// managedGrantsActor authenticates the session in the managing workspace,
// mirroring the legacy page gate (workspace:read), then relies on the
// identity service for target read authority and on the preview/update
// services for invitations:create manager authority.
func (h *Handler) managedGrantsActor(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Principal{}, 0, false
	}
	parsedTarget, err := strconv.ParseInt(r.PathValue("targetId"), 10, 64)
	if err != nil || parsedTarget <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", requestID(r))
		return identity.Principal{}, 0, false
	}
	actor, err := h.identity.Authorize(r.Context(), session.UserID, identity.WorkspaceID(parsedWorkspace), identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "grants-denied", "The requested grants are not available with your current permissions.", requestID(r))
		return identity.Principal{}, 0, false
	}
	return actor, identity.WorkspaceID(parsedTarget), true
}

func writeManagedGrantsProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrManagedGrantStale):
		writeProblem(w, http.StatusConflict, "grants-stale", "This request or your authority changed. Review the current grants and submit a new request.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "grants-denied", "The change could not be made. Check your authority and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "grants-failed", "The change could not be made. Check your authority and try again.", requestID(r))
	}
}

func (h *Handler) managedGrantsContext(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedGrantsActor(w, r)
	if !ok {
		return
	}
	view, err := h.identity.ManagedWorkspaceGrants(r.Context(), actor, targetID)
	if err != nil {
		writeManagedGrantsProblem(w, r, err)
		return
	}
	targetName := ""
	workspaces, err := h.identity.ListWorkspaces(r.Context(), actor.UserID)
	if err == nil {
		for _, workspace := range workspaces {
			if workspace.ID == targetID {
				targetName = workspace.Name
			}
		}
	}
	if targetName == "" {
		var managed []identity.WorkspaceSummary
		if view.ManagingWorkspaceID == actor.WorkspaceID {
			managed, err = h.identity.ListManagedWorkspaces(r.Context(), actor)
		} else {
			managed, err = h.identity.ListManagedWorkspaceDescendants(r.Context(), actor)
		}
		if err == nil {
			for _, workspace := range managed {
				if workspace.ID == targetID {
					targetName = workspace.Name
				}
			}
		}
	}
	result := managedGrantsContextJSON{
		WorkspaceID:           int64(actor.WorkspaceID),
		TargetID:              int64(targetID),
		TargetName:            targetName,
		ManagingWorkspaceID:   int64(view.ManagingWorkspaceID),
		ManagingWorkspaceName: view.ManagingWorkspaceName,
		Manager:               view.ManagingWorkspaceID == actor.WorkspaceID,
		Revision:              view.Revision,
		Direct:                view.Direct,
		Effective:             view.Effective,
		Sources:               make([]managedGrantSourceJSON, 0, len(view.Sources)),
		Changes:               make([]managedGrantChangeJSON, 0, len(view.Changes)),
	}
	for _, source := range view.Sources {
		result.Sources = append(result.Sources, managedGrantSourceJSON{
			WorkspaceID: int64(source.WorkspaceID), WorkspaceName: source.WorkspaceName, Grants: source.Grants,
		})
	}
	for _, change := range view.Changes {
		result.Changes = append(result.Changes, managedGrantChangeJSON{
			Action: change.Action, ManagingWorkspace: change.ManagingWorkspace,
			CreatedAt: change.CreatedAt.Format(grantsTimeLayout),
		})
	}
	if view.Pending != nil {
		pending := &managedGrantPendingJSON{
			Grants: view.Pending.Grants, Expired: view.Pending.Expired, Stale: view.Pending.Stale,
			Controls: view.Pending.Controls, Connection: view.Pending.Connection,
		}
		if !view.Pending.ExpiresAt.IsZero() {
			pending.ExpiresAt = view.Pending.ExpiresAt.Format(grantsTimeLayout)
		}
		result.Pending = pending
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) managedGrantsPreview(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedGrantsActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input managedGrantsRevisionRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-grants", "The grants are invalid.", requestID(r))
		return
	}
	preview, err := h.identity.PreviewManagedWorkspaceGrants(r.Context(), actor, targetID, input.Revision, input.Grants)
	if err != nil {
		writeManagedGrantsProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, managedGrantsPreviewResultJSON{ReviewToken: preview.Token, Impact: preview.Impact})
}

func (h *Handler) managedGrantsApply(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedGrantsActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input managedGrantsApplyRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-grants", "The grants are invalid.", requestID(r))
		return
	}
	if input.ReviewToken == "" {
		writeProblem(w, http.StatusBadRequest, "invalid-grants", "Review the grants before applying them.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	preview := identity.ManagedGrantPreview{Token: input.ReviewToken}
	proposal, err := h.identity.UpdateReviewedManagedWorkspaceGrants(r.Context(), actor, targetID, input.Revision, input.Grants, preview, audit)
	if err != nil {
		writeManagedGrantsProblem(w, r, err)
		return
	}
	result := managedGrantsApplyResultJSON{Status: "updated"}
	if proposal != nil {
		result.Status = "pending-approval"
		if !proposal.ExpiresAt.IsZero() {
			result.ExpiresAt = proposal.ExpiresAt.Format(time.RFC3339Nano)
		}
	}
	writeJSON(w, http.StatusOK, result)
}
