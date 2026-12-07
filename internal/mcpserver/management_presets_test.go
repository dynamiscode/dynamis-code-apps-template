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

func TestManagementPresetMCPRejectsIncompleteSnapshots(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = NewHandler(state.auth, config.MCP{}, nil, WithManagement())
	manager := connectClient(t, state.handler, state.token.Secret, true)
	invalid := []map[string]any{
		{"grants": map[string]any{"limits": map[string]any{"exercise": true, "delegate": false}}},
		{"grants": map[string]any{"limits": map[string]any{"exercise": true}, "features": map[string]any{"exercise": false, "delegate": false}, "connections": map[string]any{"exercise": false, "delegate": false}}},
		{"grants": map[string]any{"limits": map[string]any{"exercise": nil, "delegate": false}, "features": map[string]any{"exercise": false, "delegate": false}, "connections": map[string]any{"exercise": false, "delegate": false}}},
	}
	for _, name := range []string{"descendants", "memberships", "clients", "retainedBytes"} {
		invalid = append(invalid, map[string]any{name: map[string]any{"action": "set"}}, map[string]any{name: map[string]any{"action": "set", "value": nil}})
	}
	for _, tool := range []string{"management_presets_save_v1", "management_preset_preview_v1", "management_preset_apply_v1"} {
		for _, controls := range invalid {
			input := map[string]any{"workspaceId": state.workspaceID, "controls": controls}
			if tool == "management_presets_save_v1" {
				input["name"] = "Incomplete"
			} else {
				input["targetId"] = state.workspaceID
				if tool == "management_preset_apply_v1" {
					input["reviewToken"] = "review"
				}
			}
			if result := callTool(t, manager, tool, input); !result.IsError {
				t.Fatalf("%s accepted incomplete controls: %+v", tool, controls)
			}
		}
	}
	for i, controls := range []map[string]any{
		{"descendants": map[string]any{"action": "set", "value": 0}},
		{"memberships": map[string]any{"action": "reset"}},
		{"clients": nil, "grants": nil},
		{"memberships": map[string]any{"action": "reset", "value": nil}},
		{"grants": map[string]any{"limits": map[string]any{"exercise": false, "delegate": false}, "features": map[string]any{"exercise": false, "delegate": false}, "connections": map[string]any{"exercise": false, "delegate": false}}},
	} {
		result := callTool(t, manager, "management_presets_save_v1", map[string]any{"workspaceId": state.workspaceID, "name": []string{"Zero", "Reset", "Unchanged", "Null reset", "Complete"}[i], "controls": controls})
		if result.IsError {
			t.Fatalf("valid controls %+v rejected: %s", controls, contentText(result))
		}
	}
}
