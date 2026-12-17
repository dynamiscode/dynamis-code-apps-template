package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestWorkspaceDeletionApprovalPreservesReview(t *testing.T) {
	ctx := context.Background()
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var workspace identity.WorkspaceID
	if err := state.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Managed", now).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, workspace, state.actor.UserID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, workspace, state.workspaceKey, now); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES (?, 7)`, workspace); err != nil {
		t.Fatal(err)
	}
	actor, err := state.auth.Authorize(ctx, state.actor.UserID, workspace, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	token, err := state.auth.CreateAPIToken(ctx, actor, "deletion", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, string(identity.WorkspaceDelete), token.ID); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(state.handler)
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "manual-confirmation", Version: "1"}, &mcp.ClientOptions{MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true}})
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL, HTTPClient: &http.Client{Transport: &authTransport{token: token.Secret}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	accept := mcp.InputResponseMap{approvalInputID: &mcp.ElicitResult{Action: "accept", Content: map[string]any{"confirm": true}}}
	invoke := func(name string, args map[string]any, requestState string, approve bool) *mcp.CallToolResult {
		t.Helper()
		params := &mcp.CallToolParams{Name: name, Arguments: args, RequestState: requestState}
		if approve {
			params.InputResponses = accept
		}
		result, err := session.CallTool(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	previewResult := invoke("workspace_deletion_preview_v1", map[string]any{"workspaceId": workspace.String()}, "", false)
	if previewResult.IsError {
		t.Fatalf("preview failed: %s", contentText(previewResult))
	}
	preview := decodeOutput[lifecyclePreview](t, previewResult)
	found := false
	for _, detail := range preview.ControlDetails {
		if detail.Kind == "limits" && detail.Resource == "clients" && detail.Value == "7" && detail.WorkspaceName == "Managed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("preview omitted affected client limit: %+v", preview.ControlDetails)
	}
	args := map[string]any{"workspaceId": workspace.String(), "at": time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}
	prompt := invoke("workspace_deletion_schedule_v1", args, "", false)
	if !prompt.NeedsInput() || prompt.RequestState == "" {
		t.Fatalf("expected review prompt: %+v", prompt)
	}
	if request, ok := prompt.InputRequests[approvalInputID].(*mcp.ElicitParams); !ok || !strings.Contains(request.Message, "clients") || !strings.Contains(request.Message, "7") {
		t.Fatalf("scheduling review omitted affected client limit: %+v", prompt.InputRequests)
	}
	var other identity.UserID
	if err := state.db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "other-owner@example.com", now).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, workspace, other, now); err != nil {
		t.Fatal(err)
	}
	otherActor, err := state.auth.Authorize(ctx, other, workspace, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := state.auth.CreateAPIToken(ctx, otherActor, "other owner", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, string(identity.WorkspaceDelete), otherToken.ID); err != nil {
		t.Fatal(err)
	}
	otherSession, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL, HTTPClient: &http.Client{Transport: &authTransport{token: otherToken.Secret}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer otherSession.Close()
	result, err := otherSession.CallTool(ctx, &mcp.CallToolParams{Name: "workspace_deletion_schedule_v1", Arguments: args, RequestState: prompt.RequestState, InputResponses: accept})
	if err != nil || result == nil || !result.IsError {
		t.Fatalf("another owner used review: %+v %v", result, err)
	}
	changed := map[string]any{"workspaceId": workspace.String(), "at": time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)}
	if result := invoke("workspace_deletion_schedule_v1", changed, prompt.RequestState, true); !result.IsError {
		t.Fatal("changed schedule accepted old approval")
	}
	if result := invoke("workspace_delete_v1", map[string]any{"workspaceId": workspace.String()}, prompt.RequestState, true); !result.IsError {
		t.Fatal("approval reused for deletion")
	}
	if _, err := state.db.Exec(`UPDATE workspaces SET name = ? WHERE id = ?`, "Changed", workspace); err != nil {
		t.Fatal(err)
	}
	if result := invoke("workspace_deletion_schedule_v1", args, prompt.RequestState, true); !result.IsError {
		t.Fatal("stale review was accepted")
	}
	expired := invoke("workspace_deletion_schedule_v1", args, "", false)
	if !expired.NeedsInput() {
		t.Fatal("missing review before expiry")
	}
	if _, err := state.db.Exec(`UPDATE workspace_deletion_reviews SET expires_at = ? WHERE workspace_id = ?`, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), workspace); err != nil {
		t.Fatal(err)
	}
	if result := invoke("workspace_deletion_schedule_v1", args, expired.RequestState, true); !result.IsError {
		t.Fatal("expired review was accepted")
	}
	prompt = invoke("workspace_deletion_schedule_v1", args, "", false)
	if !prompt.NeedsInput() {
		t.Fatal("missing refreshed review")
	}
	if result := invoke("workspace_deletion_schedule_v1", args, prompt.RequestState, true); result.IsError || result.NeedsInput() {
		t.Fatalf("reviewed scheduling failed: %+v", result)
	}
	if result := invoke("workspace_deletion_schedule_v1", args, prompt.RequestState, true); !result.IsError {
		t.Fatal("consumed review was replayed")
	}
	deleteArgs := map[string]any{"workspaceId": workspace.String()}
	deletePrompt := invoke("workspace_delete_v1", deleteArgs, "", false)
	if !deletePrompt.NeedsInput() {
		t.Fatal("missing deletion review")
	}
	if request, ok := deletePrompt.InputRequests[approvalInputID].(*mcp.ElicitParams); !ok || !strings.Contains(request.Message, "clients") || !strings.Contains(request.Message, "7") {
		t.Fatalf("deletion review omitted affected client limit: %+v", deletePrompt.InputRequests)
	}
	if result := invoke("workspace_delete_v1", deleteArgs, deletePrompt.RequestState, true); result.IsError || result.NeedsInput() {
		t.Fatalf("reviewed deletion failed: %+v", result)
	}
	var deleted int
	if err := state.db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?`, workspace).Scan(&deleted); err != nil || deleted != 1 {
		t.Fatalf("workspace not deleted: %d %v", deleted, err)
	}
}
