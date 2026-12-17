package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestManagedGrantMCPExistingTokenRevocationAndPrivacy(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement(), WithClients(clients.NewService(state.db, config.SQLite, state.auth, 25)))
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var middle, leaf, deep identity.WorkspaceID
	for _, dest := range []*identity.WorkspaceID{&middle, &leaf, &deep} {
		if err := state.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('private workspace', ?) RETURNING id`, now).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	both := `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}`
	for _, edge := range []struct{ child, parent identity.WorkspaceID }{{middle, state.workspaceKey}, {leaf, middle}, {deep, leaf}} {
		if _, err := state.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, now, both); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := state.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, middle, state.actor.UserID, now); err != nil {
		t.Fatal(err)
	}
	middleActor, err := state.auth.Authorize(context.Background(), state.actor.UserID, middle, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	oldMiddleToken, err := state.auth.CreateAPIToken(context.Background(), middleActor, "existing middle token", []identity.Permission{identity.WorkspaceUpdate, "invitations:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	middleSession := connectClient(t, state.handler, oldMiddleToken.Secret, true)
	deepArgs := map[string]any{"workspaceId": middle.String(), "targetId": deep.String()}
	if result := callTool(t, middleSession, "managed_grants_get_v1", deepArgs); result.IsError {
		t.Fatalf("initial middle authority: %s", contentText(result))
	}
	server := httptest.NewServer(state.handler)
	defer server.Close()
	var confirm atomic.Bool
	prompts := make(chan string, 2)
	client := mcp.NewClient(&mcp.Implementation{Name: "management-confirmation-test", Version: "1"}, &mcp.ClientOptions{
		ElicitationHandler: func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			prompts <- req.Params.Message
			if confirm.Load() {
				return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"confirm": true}}, nil
			}
			return &mcp.ElicitResult{Action: "decline"}, nil
		},
	})
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: &authTransport{token: state.token.Secret}},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	leafArgs := map[string]any{"workspaceId": state.workspaceID, "targetId": leaf.String()}
	if result := callTool(t, session, "managed_grants_get_v1", leafArgs); result.IsError {
		t.Fatalf("initial descendant access: %s", contentText(result))
	}
	leafUpdate := map[string]any{"workspaceId": state.workspaceID, "targetId": leaf.String(), "revision": int64(0), "grants": identity.ManagementGrants{}}
	if result := callTool(t, session, "managed_grants_update_v1", leafUpdate); !result.IsError {
		t.Fatal("indirect grants were writable")
	}
	if result := callTool(t, session, "clients_list_v1", map[string]any{"workspaceId": leaf.String()}); !result.IsError {
		t.Fatal("management exposed descendant client data")
	}
	mixedArgs := map[string]any{"workspaceId": state.workspaceID, "targetId": middle.String(), "revision": int64(0), "grants": identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: true}, Features: identity.ManagementRight{Exercise: true}}}
	if result := callTool(t, session, "managed_grants_update_v1", mixedArgs); !result.IsError {
		t.Fatal("declined mixed change was accepted")
	}
	if prompt := <-prompts; !strings.Contains(prompt, "Nothing changes until the owner approves the entire request") || !strings.Contains(prompt, `"delegate":true`) || !strings.Contains(prompt, `"delegate":false`) {
		t.Fatalf("mixed confirmation: %s", prompt)
	}
	confirm.Store(true)
	middleArgs := map[string]any{"workspaceId": state.workspaceID, "targetId": middle.String(), "revision": int64(0), "grants": identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: true}}}
	if result := callTool(t, session, "managed_grants_update_v1", middleArgs); result.IsError {
		t.Fatalf("delegation revocation: %s", contentText(result))
	}
	if prompt := <-prompts; !strings.Contains(prompt, "Changes take effect immediately") || !strings.Contains(prompt, "downstream authority") {
		t.Fatalf("narrowing confirmation: %s", prompt)
	}
	if result := callTool(t, session, "managed_grants_get_v1", leafArgs); !result.IsError {
		t.Fatal("old token retained descendant access")
	}
	if result := callTool(t, middleSession, "managed_grants_get_v1", deepArgs); !result.IsError {
		t.Fatal("old middle token retained ancestor-revoked authority")
	}
	if result := callTool(t, session, "managed_grants_update_v1", leafUpdate); !result.IsError {
		t.Fatal("revoked token changed descendant grants")
	}
	if result := callTool(t, session, "clients_list_v1", map[string]any{"workspaceId": leaf.String()}); !result.IsError {
		t.Fatal("revoked manager accessed descendant clients")
	}
}
