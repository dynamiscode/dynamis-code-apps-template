package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var migratedRegistryMCPTools = []string{
	"managed_connection_apply_v1",
	"managed_connection_remove_v1",
	"managed_grants_get_v1",
	"managed_grants_update_v1",
	"management_grants_get_v1",
	"management_grants_resolve_v1",
	"managed_limits_get_v1",
	"managed_limits_update_v1",
	"management_limits_get_v1",
	"management_presets_list_v1",
	"management_preset_preview_v1",
	"management_preset_apply_v1",
	"workspace_deletion_preview_v1",
	"workspace_deletion_schedule_v1",
	"workspace_deletion_cancel_v1",
	"workspace_delete_v1",
	"recoverable_workspaces_list_v1",
	"workspace_restore_v1",
	"clients_timeline_list_v1",
	"clients_timeline_add_v1",
	"clients_list_v1",
	"clients_get_v1",
	"clients_create_v1",
	"clients_update_v1",
	"clients_archive_v1",
	"clients_unarchive_v1",
	"clients_delete_v1",
	"clients_values_list_v1",
	"clients_value_set_v1",
	"clients_value_clear_v1",
	"client_fields_list_v1",
	"client_fields_define_v1",
	"client_fields_archive_v1",
	"client_fields_restore_v1",
	"client_fields_delete_v1",
	"client_field_options_list_v1",
	"client_field_options_add_v1",
	"client_field_options_delete_v1",
	"transactions_list_v1",
	"transactions_totals_v1",
	"transactions_methods_v1",
	"transactions_method_list_v1",
	"transactions_method_create_v1",
	"transactions_method_update_v1",
	"transactions_create_v1",
	"transactions_categories_v1",
	"transactions_category_create_v1",
	"transactions_category_rename_v1",
	"transactions_category_archive_v1",
	"transactions_void_v1",
	"managed_connection_review_v1",
	"managed_limits_revision_v1",
	"management_presets_save_v1",
	"management_presets_delete_v1",
}

func TestMCPMigratedRegistryToolsListOnceWithDescriptorMetadata(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
	listed, err := connectSession(t, state).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	count := make(map[string]int, len(listed.Tools))
	tools := make(map[string]*mcp.Tool, len(listed.Tools))
	for _, tool := range listed.Tools {
		count[tool.Name]++
		tools[tool.Name] = tool
	}
	for _, name := range migratedRegistryMCPTools {
		if count[name] != 1 {
			t.Fatalf("migrated tool %s count = %d, want 1", name, count[name])
		}
		tool := tools[name]
		if tool.Annotations == nil || tool.InputSchema == nil || tool.OutputSchema == nil {
			t.Fatalf("tool %s lacks descriptor metadata: %+v", name, tool)
		}
	}
	if !tools["management_presets_list_v1"].Annotations.ReadOnlyHint {
		t.Fatal("reads preset list was not annotated read-only")
	}
	if tools["management_preset_apply_v1"].Annotations.ReadOnlyHint {
		t.Fatal("management preset apply was annotated read-only")
	}
	if !strings.Contains(fmt.Sprint(tools["management_preset_preview_v1"].InputSchema), "targetId") {
		t.Fatalf("preview schema = %v", tools["management_preset_preview_v1"].InputSchema)
	}
	if !tools["clients_list_v1"].Annotations.ReadOnlyHint || tools["clients_list_v1"].Annotations.DestructiveHint == nil || *tools["clients_list_v1"].Annotations.DestructiveHint {
		t.Fatalf("clients_list annotations = %+v", tools["clients_list_v1"].Annotations)
	}
	for _, destructive := range []string{"clients_delete_v1", "client_fields_delete_v1", "client_field_options_delete_v1", "transactions_void_v1", "management_presets_save_v1", "management_presets_delete_v1"} {
		annotations := tools[destructive].Annotations
		if annotations.ReadOnlyHint || annotations.DestructiveHint == nil || !*annotations.DestructiveHint || annotations.OpenWorldHint == nil || *annotations.OpenWorldHint {
			t.Fatalf("%s annotations = %+v, want destructive non-open-world", destructive, annotations)
		}
	}
	if strings.Contains(fmt.Sprint(tools["clients_get_v1"].InputSchema), `"workspaceId"`) {
		t.Fatalf("clients_get schema still carries the legacy envelope field: %v", tools["clients_get_v1"].InputSchema)
	}

	legacyOnly := newTestStateWith(t, config.MCP{}, true)
	legacyOnly.handler = NewHandler(legacyOnly.auth, config.MCP{}, nil, WithManagement())
	legacyList, err := connectSession(t, legacyOnly).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	legacyCount := make(map[string]int, len(legacyList.Tools))
	for _, tool := range legacyList.Tools {
		legacyCount[tool.Name]++
	}
	for _, name := range migratedRegistryMCPTools {
		if legacyCount[name] != 0 {
			t.Fatalf("legacy handler still registers migrated tool %s", name)
		}
	}
}

func TestMCPMigratedRegistryToolCallAuditAndScope(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
	session := connectClient(t, state.handler, state.token.Secret, true)
	result := callTool(t, session, "management_presets_list_v1", map[string]any{"workspaceId": state.workspaceID})
	if result.IsError {
		t.Fatalf("preset list failed: %s", contentText(result))
	}
	var action, outcome, workspaceID, metadata string
	if err := state.db.QueryRow(`SELECT action, outcome, COALESCE(CAST(workspace_id AS TEXT), ''), metadata
		FROM audit_events WHERE event_type = 'mcp.tool.called' AND action = 'management_presets_list_v1'
		ORDER BY rowid DESC LIMIT 1`).Scan(&action, &outcome, &workspaceID, &metadata); err != nil {
		t.Fatal(err)
	}
	if outcome != "success" || workspaceID != fmt.Sprintf("%d", state.workspaceKey) ||
		!strings.Contains(metadata, `"annotations"`) || !strings.Contains(metadata, `"readOnlyHint":true`) {
		t.Fatalf("registry audit = action %q outcome %q workspace %q metadata %s", action, outcome, workspaceID, metadata)
	}

	readOnly, err := state.auth.CreateAPIToken(context.Background(), state.actor, "read-only scope", []identity.Permission{identity.ResourcesRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	transport := &presetNameTransport{authTransport: authTransport{token: readOnly.Secret}}
	client := mcp.NewClient(&mcp.Implementation{Name: "scope-check", Version: "1"}, nil)
	server := httptest.NewServer(state.handler)
	defer server.Close()
	deniedSession, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: transport},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer deniedSession.Close()
	transport.name = "managed_limits_update_v1"
	if _, err := deniedSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "managed_limits_update_v1", Arguments: map[string]any{"targetId": state.workspaceID},
	}); err == nil || !strings.Contains(err.Error(), "Forbidden") {
		t.Fatalf("scope denial error = %v", err)
	}
}

func TestMCPRegistryApprovalAuditAndReplayBinding(t *testing.T) {
	ctx := context.Background()
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var child identity.WorkspaceID
	if err := state.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, child, state.actor.UserID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, grants, created_at) VALUES (?, ?, '{"limits":{"exercise":true}}', ?)`, child, state.workspaceKey, now); err != nil {
		t.Fatal(err)
	}

	autoSession := connectClient(t, state.handler, state.token.Secret, true)
	getRevision := func() int64 {
		t.Helper()
		result := callTool(t, autoSession, "managed_limits_get_v1", map[string]any{
			"workspaceId": state.workspaceID, "targetId": child.String(),
		})
		if result.IsError {
			t.Fatalf("limits get failed: %s (raw %+v)", contentText(result), result)
		}
		var view struct {
			Revision int64 `json:"revision"`
		}
		encoded, err := json.Marshal(result.StructuredContent)
		if err != nil || json.Unmarshal(encoded, &view) != nil {
			t.Fatalf("decode revision: %v %s", err, encoded)
		}
		return view.Revision
	}
	auditCount := func() int {
		t.Helper()
		var count int
		if err := state.db.QueryRow(`SELECT COUNT(*) FROM audit_events
			WHERE event_type = 'mcp.tool.called' AND action = 'managed_limits_update_v1'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	server := httptest.NewServer(state.handler)
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "manual-approval", Version: "1"}, &mcp.ClientOptions{
		MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true},
	})
	manual, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: &authTransport{token: state.token.Secret}},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer manual.Close()

	revision := getRevision()
	args := map[string]any{
		"workspaceId": state.workspaceID, "targetId": child.String(),
		"expectedRevision": revision, "descendants": 0,
	}
	prompt, err := manual.CallTool(ctx, &mcp.CallToolParams{Name: "managed_limits_update_v1", Arguments: args})
	if err != nil || !prompt.NeedsInput() || prompt.RequestState == "" {
		t.Fatalf("approval prompt = %+v, %v", prompt, err)
	}
	if _, ok := prompt.InputRequests[approvalInputID].(*mcp.ElicitParams); !ok {
		t.Fatalf("approval input request = %+v", prompt.InputRequests)
	}
	if got := auditCount(); got != 0 {
		t.Fatalf("prompt was audited: %d rows", got)
	}
	accepted, err := manual.CallTool(ctx, &mcp.CallToolParams{
		Name: "managed_limits_update_v1", Arguments: args, RequestState: prompt.RequestState,
		InputResponses: mcp.InputResponseMap{approvalInputID: &mcp.ElicitResult{Action: "accept", Content: map[string]any{"confirm": true}}},
	})
	if err != nil || accepted.IsError {
		t.Fatalf("accepted update = %+v, %v", accepted, err)
	}
	if got := auditCount(); got != 1 {
		t.Fatalf("accepted update audit rows = %d, want 1", got)
	}
	var outcome, metadata string
	if err := state.db.QueryRow(`SELECT outcome, metadata FROM audit_events
		WHERE event_type = 'mcp.tool.called' AND action = 'managed_limits_update_v1'
		ORDER BY rowid DESC LIMIT 1`).Scan(&outcome, &metadata); err != nil {
		t.Fatal(err)
	}
	if outcome != "success" || !strings.Contains(metadata, `"readOnlyHint":false`) {
		t.Fatalf("accepted audit = outcome %q metadata %s", outcome, metadata)
	}

	nextRevision := getRevision()
	nextArgs := map[string]any{
		"workspaceId": state.workspaceID, "targetId": child.String(),
		"expectedRevision": nextRevision, "descendants": 1,
	}
	secondPrompt, err := manual.CallTool(ctx, &mcp.CallToolParams{Name: "managed_limits_update_v1", Arguments: nextArgs})
	if err != nil || !secondPrompt.NeedsInput() {
		t.Fatalf("second approval prompt = %+v, %v", secondPrompt, err)
	}
	declined, err := manual.CallTool(ctx, &mcp.CallToolParams{
		Name: "managed_limits_update_v1", Arguments: nextArgs, RequestState: secondPrompt.RequestState,
		InputResponses: mcp.InputResponseMap{approvalInputID: &mcp.ElicitResult{Action: "decline"}},
	})
	if err != nil || declined == nil || !declined.IsError || !strings.Contains(contentText(declined), "human approval was declined") {
		t.Fatalf("declined update = %+v, %v", declined, err)
	}
	if got := auditCount(); got != 2 {
		t.Fatalf("declined update audit rows = %d, want 2", got)
	}
	if err := state.db.QueryRow(`SELECT outcome, metadata FROM audit_events
		WHERE event_type = 'mcp.tool.called' AND action = 'managed_limits_update_v1'
		ORDER BY rowid DESC LIMIT 1`).Scan(&outcome, &metadata); err != nil {
		t.Fatal(err)
	}
	if outcome != "failure" || !strings.Contains(metadata, `"error_category":"approval_declined"`) {
		t.Fatalf("declined audit = outcome %q metadata %s", outcome, metadata)
	}
	if got := getRevision(); got != nextRevision {
		t.Fatalf("declined update changed revision: got %d, want %d", got, nextRevision)
	}
}
