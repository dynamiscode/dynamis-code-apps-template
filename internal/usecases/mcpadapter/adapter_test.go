package mcpadapter_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/mcpadapter"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type allowAll struct{}

func (allowAll) PlanResourceAccess(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, _ identity.Permission) (identity.ResourceAccessPlan, error) {
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

func TestMCPAdapterRegistersExposedToolsAndCallsKernel(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Name string `json:"name"`
	}
	type output struct {
		Message string `json:"message"`
	}
	descriptor, err := usecases.Define[input, output](usecases.Meta{
		ID: "records_mcp_v1", Title: "MCP records", Description: "List records through MCP.",
		Permissions: []identity.Permission{"records:read"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAPIToken},
		Risk: usecases.RiskRead,
	}, func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[output], error) {
		return usecases.Reply[output]{Data: output{Message: "hello " + in.Name}, Summary: "ok"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, allowAll{})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := mcpadapter.New(registry, kernel, usecases.Exposure{}, func(context.Context) (mcpadapter.Identity, error) {
		return mcpadapter.Identity{
			Actor:       identity.Principal{UserID: 7, WorkspaceID: 3, Role: identity.Admin},
			WorkspaceID: 3, PrincipalKind: usecases.PrincipalAPIToken,
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	if err := adapter.Register(server); err != nil {
		t.Fatal(err)
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "1"}, nil)
	clientSession, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()
	tools, err := clientSession.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 1 || tools.Tools[0].Name != descriptor.ID {
		t.Fatalf("unexpected tools: %#v", tools.Tools)
	}
	result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{Name: descriptor.ID, Arguments: map[string]any{"name": "Ada"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("tool returned error: %#v", result.Content)
	}
	raw, _ := json.Marshal(result.StructuredContent)
	if string(raw) == "" || !strings.Contains(string(raw), "hello Ada") {
		t.Fatalf("unexpected structured content: %s", raw)
	}
}
