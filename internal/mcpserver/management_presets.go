package mcpserver

import (
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type managementPresetInput struct {
	WorkspaceID workspaceShortID         `json:"workspaceId"`
	PresetID    string                   `json:"presetId,omitempty"`
	Name        string                   `json:"name"`
	Description string                   `json:"description,omitempty"`
	Controls    managementinput.Controls `json:"controls"`
}

type managementPresetDeleteInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	PresetID    string           `json:"presetId"`
}

type managementPresetReviewOutput struct {
	ReviewToken      string                            `json:"reviewToken"`
	Revision         int64                             `json:"revision"`
	Controls         identity.ManagementPresetControls `json:"controls"`
	Connection       *identity.PresetConnectionSummary `json:"connection,omitempty"`
	RequiresApproval bool                              `json:"requiresApproval"`
}

type managementPresetOutput struct {
	ID          string                            `json:"id"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type managementPresetListOutput struct {
	Presets []managementPresetOutput `json:"presets"`
}

func managementPresetToolOutput(p identity.ManagementPreset) managementPresetOutput {
	return managementPresetOutput{ID: id.EncodeKey(id.TypeManagementPreset, p.ID), Name: p.Name, Description: p.Description, Controls: p.Controls}
}

// registerManagementPresetTools is intentionally empty: management_presets_save_v1
// and management_presets_delete_v1 are owned by registry descriptors in
// managementinput and reach MCP only through a registry adapter.
func registerManagementPresetTools(h *handler, server *mcp.Server) {
}
