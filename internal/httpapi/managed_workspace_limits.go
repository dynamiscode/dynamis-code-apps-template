package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedLimitsResponse struct {
	Descendants   *int64 `json:"descendants"`
	Memberships   *int64 `json:"memberships"`
	Clients       *int64 `json:"clients"`
	RetainedBytes *int64 `json:"retainedBytes"`
}
type managedLimitSourceResponse struct {
	WorkspaceName string                `json:"workspaceName"`
	Limits        managedLimitsResponse `json:"limits"`
}
type managedLimitViewResponse struct {
	Direct    managedLimitsResponse        `json:"direct"`
	Inherited []managedLimitSourceResponse `json:"inherited"`
	Editable  bool                         `json:"editable"`
	Revision  int64                        `json:"revision"`
}

func limitsDTO(l identity.ManagedWorkspaceLimits) managedLimitsResponse {
	return managedLimitsResponse{l.Descendants, l.Memberships, l.Clients, l.RetainedBytes}
}
func (h *handler) getManagedLimits(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	target := identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
	permission := identity.Permission("invitations:read")
	if r.PathValue("targetId") == "" {
		target = workspace
		permission = identity.WorkspaceRead
	}
	if target == 0 || len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The target is invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, permission)
	if !ok {
		return
	}
	view, err := h.identity.ManagedLimits(r.Context(), actor, target)
	if err != nil {
		h.identityProblem(w, r, err)
		return
	}
	out := managedLimitViewResponse{Direct: limitsDTO(view.Direct), Inherited: make([]managedLimitSourceResponse, 0, len(view.Inherited)), Editable: view.Editable, Revision: view.Revision}
	for _, source := range view.Inherited {
		out.Inherited = append(out.Inherited, managedLimitSourceResponse{source.WorkspaceName, limitsDTO(source.Limits)})
	}
	writeJSON(w, http.StatusOK, out)
}
func (h *handler) getManagedLimitsRevision(w http.ResponseWriter, r *http.Request) {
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
	revision, err := h.identity.ManagedLimitsRevisionForWrite(r.Context(), actor, target)
	if err != nil {
		h.identityProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Revision int64 `json:"revision"`
	}{Revision: revision})
}
func (h *handler) updateManagedLimits(w http.ResponseWriter, r *http.Request) {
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
		ExpectedRevision *int64          `json:"expectedRevision"`
		Descendants      json.RawMessage `json:"descendants"`
		Memberships      json.RawMessage `json:"memberships"`
		Clients          json.RawMessage `json:"clients"`
		RetainedBytes    json.RawMessage `json:"retainedBytes"`
	}
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	var limits identity.ManagedWorkspaceLimits
	if input.ExpectedRevision == nil || *input.ExpectedRevision < 0 || len(input.Descendants) == 0 || len(input.Memberships) == 0 || json.Unmarshal(input.Descendants, &limits.Descendants) != nil || json.Unmarshal(input.Memberships, &limits.Memberships) != nil || len(input.Clients) != 0 && json.Unmarshal(input.Clients, &limits.Clients) != nil || len(input.RetainedBytes) != 0 && json.Unmarshal(input.RetainedBytes, &limits.RetainedBytes) != nil || limits.Descendants != nil && *limits.Descendants < 0 || limits.Memberships != nil && *limits.Memberships < 0 || limits.Clients != nil && *limits.Clients < 0 || limits.RetainedBytes != nil && *limits.RetainedBytes < 0 {
		h.badJSON(w, r, errors.New("expectedRevision and non-negative integer or null limits are required"))
		return
	}
	err := h.identity.SetManagedLimitsIfUnchanged(r.Context(), actor, target, limits, *input.ExpectedRevision, h.auditContext(r), len(input.Clients) == 0, len(input.RetainedBytes) == 0)
	if errors.Is(err, identity.ErrManagedLimitsStale) {
		writeProblem(w, r, http.StatusConflict, "managed-limits-stale", "The managed workspace limits changed. Review the current state.")
		return
	}
	if err != nil {
		h.identityProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
