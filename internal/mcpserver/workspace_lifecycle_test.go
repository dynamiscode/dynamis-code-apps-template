package mcpserver

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestWorkspaceLifecycleMCPScope(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
	readOnly, err := state.auth.CreateAPIToken(context.Background(), state.actor, "read only", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session := connectClient(t, state.handler, readOnly.Secret, true)
	for _, name := range []string{"workspace_deletion_schedule", "workspace_deletion_cancel", "workspace_delete", "workspace_restore"} {
		args := map[string]any{"workspaceId": state.workspaceID}
		if name == "workspace_deletion_schedule" {
			args["at"] = "2030-01-02T03:04:05Z"
		}
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err == nil && result != nil && !result.IsError {
			t.Errorf("read-only credential invoked %s", name)
		}
	}
}
