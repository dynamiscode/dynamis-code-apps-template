package httpapi

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type managementPresetResponse struct {
	ID          string                            `json:"id"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type managementPresetRequest struct {
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Controls    managementinput.Controls `json:"controls"`
}

func managementPresetDTO(p identity.ManagementPreset) managementPresetResponse {
	return managementPresetResponse{ID: id.EncodeKey(id.TypeManagementPreset, p.ID), Name: p.Name, Description: p.Description, Controls: p.Controls}
}

func (h *handler) listManagementPresets(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, "invitations:read")
	if !ok {
		return
	}
	presets, err := h.identity.ListManagementPresets(r.Context(), actor)
	if err != nil {
		h.identityProblem(w, r, err)
		return
	}
	out := make([]managementPresetResponse, 0, len(presets))
	for _, preset := range presets {
		out = append(out, managementPresetDTO(preset))
	}
	writeJSON(w, http.StatusOK, map[string]any{"presets": out})
}

func (h *handler) saveManagementPreset(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, "invitations:create")
	if !ok {
		return
	}
	var key int64
	if r.Method == http.MethodPut {
		var err error
		key, err = id.DecodeKey(id.TypeManagementPreset, r.PathValue("presetId"))
		if err != nil {
			h.invalidRequest(w, r, "The preset is invalid.")
			return
		}
	}
	var input managementPresetRequest
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	controls, valid := input.Controls.Snapshot()
	if !valid {
		h.invalidRequest(w, r, "Grants must be complete and set limits require a value.")
		return
	}
	preset, err := h.identity.SaveManagementPreset(r.Context(), actor, identity.ManagementPreset{ID: key, Name: input.Name, Description: input.Description, Controls: controls}, h.auditContext(r))
	if err != nil {
		h.identityProblem(w, r, err)
		return
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	writeJSON(w, status, managementPresetDTO(preset))
}

func (h *handler) deleteManagementPreset(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	key, err := id.DecodeKey(id.TypeManagementPreset, r.PathValue("presetId"))
	if err != nil || len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The preset is invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, "invitations:create")
	if !ok {
		return
	}
	if err := h.identity.DeleteManagementPreset(r.Context(), actor, key, h.auditContext(r)); err != nil {
		h.identityProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) previewManagementPreset(w http.ResponseWriter, r *http.Request) {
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
		Controls managementinput.Controls `json:"controls"`
	}
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	controls, valid := input.Controls.Snapshot()
	if !valid {
		h.invalidRequest(w, r, "Grants must be complete and set limits require a value.")
		return
	}
	preview, err := h.identity.PreviewManagementPreset(r.Context(), actor, target, controls)
	if err != nil {
		h.managedGrantProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviewToken": preview.Token, "revision": preview.Revision, "controls": preview.Controls, "requiresApproval": preview.RequiresApproval, "connection": preview.Connection})
}

func (h *handler) applyManagementPreset(w http.ResponseWriter, r *http.Request) {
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
		Controls    managementinput.Controls `json:"controls"`
		ReviewToken string                   `json:"reviewToken"`
	}
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	if input.ReviewToken == "" || len(input.ReviewToken) > 4096 {
		h.invalidRequest(w, r, "A valid review token is required.")
		return
	}
	controls, valid := input.Controls.Snapshot()
	if !valid {
		h.invalidRequest(w, r, "Grants must be complete and set limits require a value.")
		return
	}
	proposal, err := h.identity.ApplyManagementPreset(r.Context(), actor, target, controls, input.ReviewToken, h.auditContext(r))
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
