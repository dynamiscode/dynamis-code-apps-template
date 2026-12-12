package uiapi

import (
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type managementPresetControlsJSON struct {
	Grants        *identity.ManagementGrants       `json:"grants,omitempty"`
	Descendants   *identity.PresetLimit            `json:"descendants,omitempty"`
	Memberships   *identity.PresetLimit            `json:"memberships,omitempty"`
	Clients       *identity.PresetLimit            `json:"clients,omitempty"`
	RetainedBytes *identity.PresetLimit            `json:"retainedBytes,omitempty"`
	Features      map[string]identity.PresetAction `json:"features,omitempty"`
	Connection    identity.PresetAction            `json:"connection,omitempty"`
}

type managementPresetJSON struct {
	Key         string                       `json:"key"`
	Name        string                       `json:"name"`
	Description string                       `json:"description"`
	Controls    managementPresetControlsJSON `json:"controls"`
}

type managementPresetsContextJSON struct {
	WorkspaceID       int64                  `json:"workspaceId"`
	WorkspaceName     string                 `json:"workspaceName"`
	Role              identity.Role          `json:"role"`
	Presets           []managementPresetJSON `json:"presets"`
	SelectedPresetKey *string                `json:"selectedPresetKey"`
	PresetUnavailable bool                   `json:"presetUnavailable"`
}

// managementPresets serves the saved-presets read for one managing workspace.
// The gate mirrors the legacy page: invitations:read plus the owner/admin
// manager role, rechecked by ListManagementPresets itself. The optional
// preset query is the legacy ?preset= reference: a live reference selects
// that preset, while an unknown or malformed one reports presetUnavailable
// (a deleted preset stays honest instead of masquerading as a new one).
func (h *Handler) managementPresets(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsed)
	principal, err := h.identity.Authorize(ctx, session.UserID, workspaceID, "invitations:read")
	if err != nil || (principal.Role != identity.Owner && principal.Role != identity.Admin) {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	saved, err := h.identity.ListManagementPresets(ctx, principal)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	workspaceName := ""
	if summaries, listErr := h.identity.ListWorkspaces(ctx, session.UserID); listErr == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				workspaceName = summary.Name
			}
		}
	}
	presets := make([]managementPresetJSON, 0, len(saved))
	for _, preset := range saved {
		presets = append(presets, managementPresetJSON{
			Key:         id.EncodeKey(id.TypeManagementPreset, preset.ID),
			Name:        preset.Name,
			Description: preset.Description,
			Controls: managementPresetControlsJSON{
				Grants:        preset.Controls.Grants,
				Descendants:   preset.Controls.Descendants,
				Memberships:   preset.Controls.Memberships,
				Clients:       preset.Controls.Clients,
				RetainedBytes: preset.Controls.RetainedBytes,
				Features:      preset.Controls.Features,
				Connection:    preset.Controls.Connection,
			},
		})
	}
	var selected *string
	unavailable := false
	if ref := r.URL.Query().Get("preset"); ref != "" {
		key, decodeErr := id.DecodeKey(id.TypeManagementPreset, ref)
		found := false
		if decodeErr == nil {
			for _, preset := range saved {
				if preset.ID == key {
					encoded := id.EncodeKey(id.TypeManagementPreset, preset.ID)
					selected = &encoded
					found = true
					break
				}
			}
		}
		unavailable = !found
	}
	writeJSON(w, http.StatusOK, managementPresetsContextJSON{
		WorkspaceID: parsed, WorkspaceName: workspaceName, Role: principal.Role,
		Presets: presets, SelectedPresetKey: selected, PresetUnavailable: unavailable,
	})
}
