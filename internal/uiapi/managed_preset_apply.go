package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type presetApplyPresetJSON struct {
	ID          int64                             `json:"id"`
	Key         string                            `json:"key"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type presetApplyContextJSON struct {
	WorkspaceID int64                   `json:"workspaceId"`
	TargetID    int64                   `json:"targetId"`
	TargetName  string                  `json:"targetName"`
	Presets     []presetApplyPresetJSON `json:"presets"`
	Features    []string                `json:"features"`
}

type presetPreviewRequestJSON struct {
	Controls identity.ManagementPresetControls `json:"controls"`
}

type presetPreviewResultJSON struct {
	ReviewToken      string                            `json:"reviewToken"`
	RequiresApproval bool                              `json:"requiresApproval"`
	Controls         identity.ManagementPresetControls `json:"controls"`
	Connection       *identity.PresetConnectionSummary `json:"connection"`
}

type presetApplyRequestJSON struct {
	Controls    identity.ManagementPresetControls `json:"controls"`
	ReviewToken string                            `json:"reviewToken"`
}

type presetApplyResultJSON struct {
	Status    string `json:"status"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

// presetApplyActor authenticates the managing owner/admin for the target
// preset editor, mirroring the legacy page: an invitations:create session in
// the managing workspace plus owner/admin role, and the target must be one
// of the actor's managed workspaces.
func (h *Handler) presetApplyActor(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.WorkspaceID, string, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, "", false
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Principal{}, 0, "", false
	}
	workspaceID := identity.WorkspaceID(parsedWorkspace)
	actor, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.Permission("invitations:create"))
	if err != nil {
		writeProblem(w, http.StatusForbidden, "preset-apply-denied", "This workspace is not available with your current permissions.", requestID(r))
		return identity.Principal{}, 0, "", false
	}
	if actor.Role != identity.Owner && actor.Role != identity.Admin {
		writeProblem(w, http.StatusForbidden, "preset-apply-denied", "Only a managing owner or admin can apply a preset.", requestID(r))
		return identity.Principal{}, 0, "", false
	}
	parsedTarget, err := strconv.ParseInt(r.PathValue("targetId"), 10, 64)
	if err != nil || parsedTarget <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", requestID(r))
		return identity.Principal{}, 0, "", false
	}
	targetID := identity.WorkspaceID(parsedTarget)
	targets, err := h.identity.ListManagedWorkspaces(r.Context(), actor)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "preset-apply-denied", "Managed workspaces are not available with your current permissions.", requestID(r))
		return identity.Principal{}, 0, "", false
	}
	for _, target := range targets {
		if target.ID == targetID {
			return actor, targetID, target.Name, true
		}
	}
	writeProblem(w, http.StatusForbidden, "target-invalid", "The target workspace is not managed here. It may have been removed or transferred.", requestID(r))
	return identity.Principal{}, 0, "", false
}

func (h *Handler) presetApplyContext(w http.ResponseWriter, r *http.Request) {
	actor, targetID, targetName, ok := h.presetApplyActor(w, r)
	if !ok {
		return
	}
	presets, err := h.identity.ListManagementPresets(r.Context(), actor)
	if err != nil {
		writePresetApplyProblem(w, r, err)
		return
	}
	features, err := h.identity.InstalledManagedFeatures(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "preset-apply-failed", "Workspace settings could not be loaded.", requestID(r))
		return
	}
	result := presetApplyContextJSON{
		WorkspaceID: int64(actor.WorkspaceID),
		TargetID:    int64(targetID),
		TargetName:  targetName,
		Presets:     make([]presetApplyPresetJSON, 0, len(presets)),
		Features:    features,
	}
	for _, preset := range presets {
		result.Presets = append(result.Presets, presetApplyPresetJSON{
			ID: preset.ID, Key: id.EncodeKey(id.TypeManagementPreset, preset.ID),
			Name: preset.Name, Description: preset.Description, Controls: preset.Controls,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) presetApplyPreview(w http.ResponseWriter, r *http.Request) {
	actor, targetID, _, ok := h.presetApplyActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input presetPreviewRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-controls", "The preset controls are invalid.", requestID(r))
		return
	}
	if !h.presetControlsAvailable(w, r, input.Controls) {
		return
	}
	preview, err := h.identity.PreviewManagementPreset(r.Context(), actor, targetID, input.Controls)
	if err != nil {
		writePresetApplyProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presetPreviewResultJSON{
		ReviewToken: preview.Token, RequiresApproval: preview.RequiresApproval,
		Controls: preview.Controls, Connection: preview.Connection,
	})
}

func (h *Handler) presetApply(w http.ResponseWriter, r *http.Request) {
	actor, targetID, _, ok := h.presetApplyActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input presetApplyRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-controls", "The preset controls are invalid.", requestID(r))
		return
	}
	if input.ReviewToken == "" {
		writeProblem(w, http.StatusBadRequest, "invalid-controls", "Review the preset snapshot before applying it.", requestID(r))
		return
	}
	if !h.presetControlsAvailable(w, r, input.Controls) {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	proposal, err := h.identity.ApplyManagementPreset(r.Context(), actor, targetID, input.Controls, input.ReviewToken, audit)
	if err != nil {
		writePresetApplyProblem(w, r, err)
		return
	}
	result := presetApplyResultJSON{Status: "applied"}
	if proposal != nil {
		result.Status = "pending-approval"
		result.ExpiresAt = proposal.ExpiresAt.Format("2006-01-02T15:04:05.000000000Z")
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) presetControlsAvailable(w http.ResponseWriter, r *http.Request, controls identity.ManagementPresetControls) bool {
	if len(controls.Features) == 0 {
		return true
	}
	installed, err := h.identity.InstalledManagedFeatures(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "preset-apply-failed", "Workspace settings could not be loaded.", requestID(r))
		return false
	}
	available := make(map[string]bool, len(installed))
	for _, feature := range installed {
		available[feature] = true
	}
	for feature := range controls.Features {
		if !available[feature] {
			writeProblem(w, http.StatusConflict, "preset-unavailable", "The "+feature+" control is unavailable. Remove it from this snapshot or install the required feature, then review again.", requestID(r))
			return false
		}
	}
	return true
}

func writePresetApplyProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrManagedGrantStale):
		writeProblem(w, http.StatusConflict, "preset-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", requestID(r))
	case errors.Is(err, identity.ErrManagementPresetUnavailable):
		detail := strings.TrimSpace(strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()))
		detail = strings.TrimPrefix(detail, ":")
		detail = strings.TrimSpace(detail)
		if detail == "" {
			detail = "A control in this request is unavailable. Remove it from this snapshot or install the required feature, then review again."
		} else {
			detail = "The " + detail + " control is unavailable. Remove it from this snapshot or install the required feature, then review again."
		}
		writeProblem(w, http.StatusConflict, "preset-unavailable", detail, requestID(r))
	case errors.Is(err, identity.ErrInvalidProfile):
		writeProblem(w, http.StatusBadRequest, "invalid-controls", "The preset controls are invalid. Check the control values and review again.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "preset-apply-denied", "The update could not be reviewed or applied. Check your authority, then review again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "preset-apply-failed", "The update could not be reviewed or applied. Try again.", requestID(r))
	}
}
