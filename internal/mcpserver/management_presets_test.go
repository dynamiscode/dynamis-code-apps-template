package mcpserver

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestManagementPresetMCP(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = NewHandler(state.auth, config.MCP{}, nil, WithManagement())
	manager := connectClient(t, state.handler, state.token.Secret, true)
	declining := connectClient(t, state.handler, state.token.Secret, false)
	input := map[string]any{"workspaceId": state.workspaceID, "name": "Small", "controls": map[string]any{"memberships": map[string]any{"action": "set", "value": 0}, "retainedBytes": map[string]any{"action": "reset"}}}
	if result := callTool(t, declining, "management_presets_save_v1", input); !result.IsError {
		t.Fatal("unconfirmed save succeeded")
	}
	result := callTool(t, manager, "management_presets_save_v1", input)
	if result.IsError {
		t.Fatalf("save: %s", contentText(result))
	}
	saved := decodeOutput[managementPresetOutput](t, result)
	if saved.ID == "" || saved.Controls.Memberships == nil || saved.Controls.Memberships.Value != 0 || saved.Controls.RetainedBytes == nil || saved.Controls.RetainedBytes.Action != "reset" {
		t.Fatalf("saved preset: %+v", saved)
	}
	result = callTool(t, manager, "management_presets_list_v1", map[string]any{"workspaceId": state.workspaceID})
	if result.IsError {
		t.Fatalf("list: %s", contentText(result))
	}
	listed := decodeOutput[managementPresetListOutput](t, result)
	if len(listed.Presets) != 1 || listed.Presets[0].ID != saved.ID {
		t.Fatalf("listed presets: %+v", listed)
	}
	result = callTool(t, manager, "management_presets_delete_v1", map[string]any{"workspaceId": state.workspaceID, "presetId": saved.ID})
	if result.IsError {
		t.Fatalf("delete: %s", contentText(result))
	}
	listed = decodeOutput[managementPresetListOutput](t, callTool(t, manager, "management_presets_list_v1", map[string]any{"workspaceId": state.workspaceID}))
	if len(listed.Presets) != 0 {
		t.Fatalf("deleted preset remains: %+v", listed)
	}
}
