package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type managementRightInput struct {
	Exercise *bool `json:"exercise"`
	Delegate *bool `json:"delegate"`
}
type managementGrantsInput struct {
	Limits      *managementRightInput `json:"limits"`
	Features    *managementRightInput `json:"features"`
	Connections *managementRightInput `json:"connections"`
}

func (g *managementGrantsInput) grants() (identity.ManagementGrants, bool) {
	if g == nil || g.Limits == nil || g.Features == nil || g.Connections == nil || g.Limits.Exercise == nil || g.Limits.Delegate == nil || g.Features.Exercise == nil || g.Features.Delegate == nil || g.Connections.Exercise == nil || g.Connections.Delegate == nil {
		return identity.ManagementGrants{}, false
	}
	return identity.ManagementGrants{
		Limits:      identity.ManagementRight{Exercise: *g.Limits.Exercise, Delegate: *g.Limits.Delegate},
		Features:    identity.ManagementRight{Exercise: *g.Features.Exercise, Delegate: *g.Features.Delegate},
		Connections: identity.ManagementRight{Exercise: *g.Connections.Exercise, Delegate: *g.Connections.Delegate},
	}, true
}

type managedGrantProposalResponse struct {
	ID         string                             `json:"id"`
	Grants     identity.ManagementGrants          `json:"grants"`
	Controls   *identity.ManagementPresetControls `json:"controls,omitempty"`
	Connection *identity.PresetConnectionSummary  `json:"connection,omitempty"`
	CreatedAt  time.Time                          `json:"createdAt"`
	ExpiresAt  *time.Time                         `json:"expiresAt,omitempty"`
	Expired    bool                               `json:"expired,omitempty"`
	Stale      bool                               `json:"stale"`
}
type managedGrantSourceResponse struct {
	WorkspaceID   string                    `json:"workspaceId"`
	WorkspaceName string                    `json:"workspaceName"`
	Grants        identity.ManagementGrants `json:"grants"`
}
type managedGrantChangeResponse struct {
	Action            string    `json:"action"`
	ActorID           string    `json:"actorId"`
	ManagingWorkspace string    `json:"managingWorkspace"`
	CreatedAt         time.Time `json:"createdAt"`
}
type managedGrantViewResponse struct {
	WorkspaceID           string                        `json:"workspaceId"`
	ManagingWorkspaceID   string                        `json:"managingWorkspaceId"`
	ManagingWorkspaceName string                        `json:"managingWorkspaceName"`
	Revision              int64                         `json:"revision"`
	Direct                identity.ManagementGrants     `json:"direct"`
	Effective             identity.ManagementGrants     `json:"effective"`
	Pending               *managedGrantProposalResponse `json:"pending,omitempty"`
	Sources               []managedGrantSourceResponse  `json:"sources"`
	Changes               []managedGrantChangeResponse  `json:"changes"`
}

func managedGrantDTO(view identity.ManagedGrantView) managedGrantViewResponse {
	out := managedGrantViewResponse{WorkspaceID: view.WorkspaceID.String(), ManagingWorkspaceID: view.ManagingWorkspaceID.String(), ManagingWorkspaceName: view.ManagingWorkspaceName, Revision: view.Revision, Direct: view.Direct, Effective: view.Effective, Sources: make([]managedGrantSourceResponse, 0, len(view.Sources)), Changes: make([]managedGrantChangeResponse, 0, len(view.Changes))}
	if view.Pending != nil {
		out.Pending = &managedGrantProposalResponse{ID: id.EncodeKey(id.TypeManagedGrantProposal, view.Pending.ID), Grants: view.Pending.Grants, Controls: view.Pending.Controls, Connection: view.Pending.Connection, CreatedAt: view.Pending.CreatedAt, Stale: view.Pending.Stale}
		out.Pending.Expired = view.Pending.Expired
		if !view.Pending.ExpiresAt.IsZero() {
			out.Pending.ExpiresAt = &view.Pending.ExpiresAt
		}
	}
	for _, source := range view.Sources {
		out.Sources = append(out.Sources, managedGrantSourceResponse{WorkspaceID: source.WorkspaceID.String(), WorkspaceName: source.WorkspaceName, Grants: source.Grants})
	}
	for _, change := range view.Changes {
		out.Changes = append(out.Changes, managedGrantChangeResponse{Action: change.Action, ActorID: change.Actor.String(), ManagingWorkspace: change.ManagingWorkspace, CreatedAt: change.CreatedAt})
	}
	return out
}

func (h *handler) getManagedGrants(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	target := identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
	if target == 0 || len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The target is invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, "invitations:read")
	if !ok {
		return
	}
	view, err := h.identity.ManagedWorkspaceGrants(r.Context(), actor, target)
	if err != nil {
		h.managedGrantProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, managedGrantDTO(view))
}
func (h *handler) getOwnManagementGrants(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, identity.WorkspaceRead)
	if !ok {
		return
	}
	view, err := h.identity.ManagedWorkspaceGrants(r.Context(), actor, workspace)
	if err != nil {
		h.managedGrantProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, managedGrantDTO(view))
}
func (h *handler) updateManagedGrants(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	target := identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
	if target == 0 || len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The target is invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, "invitations:create")
	if !ok {
		return
	}
	var input struct {
		Revision *int64                 `json:"revision"`
		Grants   *managementGrantsInput `json:"grants"`
	}
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	grants, valid := input.Grants.grants()
	if input.Revision == nil || *input.Revision < 0 || !valid {
		h.badJSON(w, r, errors.New("revision and complete grants are required"))
		return
	}
	proposal, err := h.identity.UpdateManagedWorkspaceGrants(r.Context(), actor, target, *input.Revision, grants, h.auditContext(r))
	if err != nil {
		h.managedGrantProblem(w, r, err)
		return
	}
	status := "updated"
	if proposal != nil {
		status = "approval_requested"
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}
func (h *handler) resolveManagedGrants(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	proposal, err := id.DecodeKey(id.TypeManagedGrantProposal, r.PathValue("proposalId"))
	if err != nil || len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request is invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, identity.WorkspaceUpdate)
	if !ok {
		return
	}
	var input struct {
		Approve *bool `json:"approve"`
	}
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	if input.Approve == nil {
		h.badJSON(w, r, errors.New("approval decision is required"))
		return
	}
	if err := h.identity.ResolveManagedWorkspaceGrants(r.Context(), actor, proposal, *input.Approve, h.auditContext(r)); err != nil {
		h.managedGrantProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *handler) managedGrantProblem(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, identity.ErrManagedGrantExpired) {
		writeProblem(w, r, http.StatusConflict, "management-grant-expired", "The management request expired. The manager must submit a new request.")
		return
	}
	if errors.Is(err, identity.ErrManagedGrantStale) {
		writeProblem(w, r, http.StatusConflict, "management-grant-stale", "The management request or authority changed. Review the current state.")
		return
	}
	if errors.Is(err, identity.ErrManagementPresetUnavailable) {
		control := strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
		writeProblem(w, r, http.StatusUnprocessableEntity, "management-preset-unavailable", "The "+control+" control is unavailable. Remove it or install the required feature.")
		return
	}
	h.identityProblem(w, r, err)
}
