package mcpserver

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestManagementPresetMCP(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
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
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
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

type presetNameTransport struct {
	authTransport
	name string
}

func (transport *presetNameTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	if transport.name != "" {
		clone.Header.Set("Mcp-Name", transport.name)
	}
	return transport.authTransport.RoundTrip(clone)
}

func TestManagementPresetNamedScopes(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	testManagementPresetNamedScopes(t, state)
}

func TestPostgresManagementPresetNamedScopes(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	testManagementPresetNamedScopes(t, &testState{db: db, auth: auth, actor: actor, workspaceID: owner.WorkspaceID.String(), workspaceKey: owner.WorkspaceID})
}

func testManagementPresetNamedScopes(t *testing.T, state *testState) {
	t.Helper()
	ctx := context.Background()
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
	server := httptest.NewServer(state.handler)
	t.Cleanup(server.Close)
	connect := func(actor identity.Principal, scopes ...identity.Permission) (*mcp.ClientSession, *presetNameTransport) {
		t.Helper()
		token, err := state.auth.CreateAPIToken(ctx, actor, string(scopes[0]), scopes, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		transport := &presetNameTransport{authTransport: authTransport{token: token.Secret}}
		client := mcp.NewClient(&mcp.Implementation{Name: "preset-scopes", Version: "1"}, &mcp.ClientOptions{
			ElicitationHandler: func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
				return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"confirm": true}}, nil
			},
		})
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL, HTTPClient: &http.Client{Transport: transport}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { session.Close() })
		return session, transport
	}
	read, readTransport := connect(state.actor, "invitations:read")
	write, writeTransport := connect(state.actor, "invitations:create")
	previewRead, previewReadTransport := connect(state.actor, identity.WorkspaceRead, "invitations:create")
	presetWrite, presetWriteTransport := connect(state.actor, identity.WorkspaceUpdate, "invitations:create")
	call := func(session *mcp.ClientSession, transport *presetNameTransport, name string, args map[string]any) (*mcp.CallToolResult, error) {
		transport.name = name
		return session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	}
	workspace := map[string]any{"workspaceId": state.workspaceID}
	result, err := call(read, readTransport, "management_presets_list_v1", workspace)
	if err != nil || result.IsError {
		t.Fatalf("invitation-read list: result=%+v error=%v", result, err)
	}
	save := map[string]any{"workspaceId": state.workspaceID, "name": "Scoped preset", "controls": map[string]any{}}
	for _, tc := range []struct {
		scope identity.Permission
		name  string
		args  map[string]any
	}{
		{"invitations:create", "management_presets_list_v1", workspace},
		{"invitations:read", "management_presets_save_v1", save},
		{identity.ResourcesRead, "management_presets_list_v1", workspace},
		{identity.ResourcesRead, "management_presets_save_v1", save},
	} {
		denied, deniedTransport := connect(state.actor, tc.scope)
		result, err := call(denied, deniedTransport, tc.name, tc.args)
		if err == nil || !strings.Contains(err.Error(), "Forbidden") {
			t.Fatalf("%s with scope %s: result=%+v error=%v", tc.name, tc.scope, result, err)
		}
	}
	result, err = call(write, writeTransport, "management_presets_save_v1", save)
	if err != nil || result.IsError {
		t.Fatalf("invitation-create save: result=%+v error=%v", result, err)
	}
	saved := decodeOutput[managementPresetOutput](t, result)
	var child identity.WorkspaceID
	if err := state.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Scoped child', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(fmt.Sprintf(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (%d, %d, '2026-01-01T00:00:00Z')`, child, state.workspaceKey)); err != nil {
		t.Fatal(err)
	}
	review := map[string]any{"workspaceId": state.workspaceID, "targetId": child.String(), "controls": map[string]any{}}
	apply := map[string]any{"workspaceId": state.workspaceID, "targetId": child.String(), "controls": map[string]any{}, "reviewToken": "invalid"}
	remove := map[string]any{"workspaceId": state.workspaceID, "presetId": saved.ID}
	for name, args := range map[string]map[string]any{"management_preset_preview_v1": review, "management_preset_apply_v1": apply, "management_presets_delete_v1": remove} {
		denied, deniedTransport := connect(state.actor, "invitations:read")
		result, err := call(denied, deniedTransport, name, args)
		if err == nil || !strings.Contains(err.Error(), "Forbidden") {
			t.Fatalf("%s with read-only scope: result=%+v error=%v", name, result, err)
		}
	}
	for name, args := range map[string]map[string]any{"management_preset_preview_v1": review, "management_preset_apply_v1": apply} {
		result, err := call(write, writeTransport, name, args)
		if err == nil || !strings.Contains(err.Error(), "Forbidden") {
			t.Fatalf("%s with invitation-create scope: result=%+v error=%v", name, result, err)
		}
	}
	result, err = call(previewRead, previewReadTransport, "management_preset_preview_v1", review)
	if err != nil || result.IsError {
		t.Fatalf("workspace-read preview: result=%+v content=%q error=%v", result, contentText(result), err)
	}
	apply["reviewToken"] = decodeOutput[managementPresetReviewOutput](t, result).ReviewToken
	result, err = call(presetWrite, presetWriteTransport, "management_preset_apply_v1", apply)
	if err != nil || result.IsError {
		t.Fatalf("workspace-update apply: result=%+v error=%v", result, err)
	}
	result, err = call(write, writeTransport, "management_presets_delete_v1", remove)
	if err != nil || result.IsError {
		t.Fatalf("invitation-create delete: result=%+v error=%v", result, err)
	}
	var admin identity.UserID
	if err := state.db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('scope-admin@example.com', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	if err := state.auth.AddMember(ctx, state.actor, admin, identity.Admin, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	adminActor, err := state.auth.Authorize(ctx, admin, state.workspaceKey, "invitations:read")
	if err != nil {
		t.Fatal(err)
	}
	adminSession, adminTransport := connect(adminActor, "invitations:read")
	result, err = call(adminSession, adminTransport, "management_presets_list_v1", workspace)
	if err != nil || result.IsError {
		t.Fatalf("admin list: result=%+v error=%v", result, err)
	}
	if _, err := state.db.Exec(`UPDATE workspace_members SET role = 'member' WHERE user_id = (SELECT id FROM users WHERE email = 'scope-admin@example.com')`); err != nil {
		t.Fatal(err)
	}
	result, err = call(adminSession, adminTransport, "management_presets_list_v1", workspace)
	if err == nil && result != nil && !result.IsError {
		t.Fatal("demoted administrator's token listed presets")
	}
}
