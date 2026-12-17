package mcpserver

import (
	"context"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestClientCapacityMCP(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	testClientCapacityMCP(t, state)
}

func TestClientCapacityPostgresMCP(t *testing.T) {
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
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "test", []identity.Permission{"clients:read", "clients:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	state := &testState{db: db, auth: auth, actor: actor, workspaceID: owner.WorkspaceID.String(), workspaceKey: owner.WorkspaceID, token: token, handler: managementRegistryHandler(t, &testState{db: db, auth: auth}, config.MCP{}, WithClients(clients.NewService(db, config.Postgres, auth, 50)))}
	testClientCapacityMCP(t, state)
}

func testClientCapacityMCP(t *testing.T, state *testState) {
	t.Helper()
	if _, err := state.db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES ($1, 0)`, state.workspaceKey); err != nil {
		t.Fatal(err)
	}
	session := connectClient(t, state.handler, state.token.Secret, true)
	input := map[string]any{"workspaceId": state.workspaceID, "displayName": "Blocked"}
	result := callTool(t, session, "clients_create_v1", input)
	if text := contentText(result); !result.IsError || !strings.Contains(text, "client limit") || strings.Contains(text, "remaining") {
		t.Fatalf("quota feedback: %s", text)
	}
	if _, err := state.db.Exec(`UPDATE managed_workspace_limits SET client_limit = NULL WHERE workspace_id = $1`, state.workspaceKey); err != nil {
		t.Fatal(err)
	}
	result = callTool(t, session, "clients_create_v1", input)
	if result.IsError {
		t.Fatalf("create after limit removal: %s", contentText(result))
	}
}
