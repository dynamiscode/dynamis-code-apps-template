package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestOAuthWorkspaceDeletionRequiresDeleteScope(t *testing.T) {
	ctx := context.Background()
	state := newTestStateWith(t, testOAuthConfig(), true)
	state.handler = managementRegistryHandler(t, state, testOAuthConfig(), WithManagement())
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var child identity.WorkspaceID
	if err := state.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Managed", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, child, state.actor.UserID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, state.workspaceKey, now); err != nil {
		t.Fatal(err)
	}
	metadata := httptest.NewRecorder()
	NewProtectedResourceMetadataHandler(testOAuthConfig()).ServeHTTP(metadata, httptest.NewRequest(http.MethodGet, testOAuthMetadataURL, nil))
	if metadata.Code != http.StatusOK || !strings.Contains(metadata.Body.String(), `"workspace:delete"`) {
		t.Fatalf("delete scope discovery: %d %s", metadata.Code, metadata.Body.String())
	}
	login, err := state.auth.CreateSession(ctx, state.actor.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	issue := func(name string, scopes []identity.Permission) string {
		t.Helper()
		client, err := state.auth.RegisterOAuthClient(ctx, name, []string{"https://client.example/callback"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		code, err := state.auth.ApproveOAuthConsent(ctx, login.Session, child, client.ClientID, scopes, "https://client.example/callback", s256(testPKCEVerifier), testOAuthResourceURL, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		token, err := state.auth.ExchangeOAuthCode(ctx, code, client.ClientID, "https://client.example/callback", testPKCEVerifier, testOAuthResourceURL, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return token.AccessToken
	}
	old := issue("existing update credential", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate})
	owner := issue("deletion credential", []identity.Permission{identity.WorkspaceDelete})
	oldSession := connectClient(t, state.handler, old, true)
	args := map[string]any{"workspaceId": child.String()}
	for _, name := range []string{"workspace_deletion_preview_v1", "workspace_deletion_schedule_v1", "workspace_deletion_cancel_v1", "workspace_delete_v1"} {
		input := map[string]any{"workspaceId": child.String()}
		if name == "workspace_deletion_schedule_v1" {
			input["at"] = time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
		}
		result, err := oldSession.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: input})
		if err == nil && result != nil && !result.IsError {
			t.Fatalf("existing update credential invoked %s", name)
		}
	}
	allowed := connectClient(t, state.handler, owner, true)
	if result := callTool(t, allowed, "workspace_deletion_preview_v1", args); result.IsError {
		t.Fatalf("delete scope preview: %s", contentText(result))
	}
	if result := callTool(t, allowed, "workspace_deletion_schedule_v1", map[string]any{"workspaceId": child.String(), "at": time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}); result.IsError {
		t.Fatalf("delete scope scheduling: %s", contentText(result))
	}
	if result := callTool(t, allowed, "workspace_deletion_cancel_v1", args); result.IsError {
		t.Fatalf("delete scope cancellation: %s", contentText(result))
	}
	if result := callTool(t, allowed, "workspace_delete_v1", args); result.IsError {
		t.Fatalf("delete scope deletion: %s", contentText(result))
	}
	var deleted int
	if err := state.db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?`, child).Scan(&deleted); err != nil || deleted != 1 {
		t.Fatalf("deletion not recorded: %d %v", deleted, err)
	}
}
