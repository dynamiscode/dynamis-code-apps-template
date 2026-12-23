package mcpadapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/mcpadapter"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type failingAuthorizer struct{ err error }

func (a failingAuthorizer) PlanResourceAccess(context.Context, identity.Principal, identity.WorkspaceID, identity.Permission) (identity.ResourceAccessPlan, error) {
	return identity.ResourceAccessPlan{}, a.err
}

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
		ID: "records_mcp", Version: "v1", Title: "MCP records", Description: "List records through MCP.",
		Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAPIToken},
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
	if tools.Tools[0].Annotations == nil || !tools.Tools[0].Annotations.ReadOnlyHint ||
		tools.Tools[0].OutputSchema == nil || tools.Tools[0].InputSchema == nil {
		t.Fatalf("unexpected tool metadata: %#v", tools.Tools[0])
	}
	scopes := adapter.ToolPermissions()
	if perms := scopes[descriptor.ID]; len(perms) != 1 || perms[0] != "clients:read" {
		t.Fatalf("declared MCP permissions = %#v", scopes)
	}
}

func TestMCPAdapterAuthorizationErrorsAreSafe(t *testing.T) {
	const secret = "database-password-sensitive-sentinel"
	for _, tc := range []struct {
		name       string
		authorizer usecases.Authorizer
		resolveErr error
		argument   string
		want       string
	}{
		{name: "unexpected authorization failure", authorizer: failingAuthorizer{errors.New(secret)}, argument: "Ada", want: "internal"},
		{name: "access denied", authorizer: failingAuthorizer{identity.ErrForbidden}, argument: "Ada", want: "forbidden"},
		{name: "unexpected identity resolution failure", authorizer: allowAll{}, resolveErr: errors.New(secret), argument: "Ada", want: "internal"},
		{name: "identity resolution denied", authorizer: allowAll{}, resolveErr: identity.ErrForbidden, argument: "Ada", want: "forbidden"},
		{name: "validation failure", authorizer: allowAll{}, argument: "", want: "name is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type input struct {
				Name string `json:"name"`
			}
			type output struct {
				Message string `json:"message"`
			}
			registry := usecases.NewRegistry()
			descriptor, err := usecases.Define[input, output](usecases.Meta{
				ID: "records_error", Version: "v1", Title: "Records", Description: "Read records.",
				Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAPIToken},
				Risk: usecases.RiskRead,
			}, func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[output], error) {
				if in.Name == "" {
					return usecases.Reply[output]{}, errors.New("name is required")
				}
				return usecases.Reply[output]{Data: output{Message: in.Name}}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := registry.Register(descriptor); err != nil {
				t.Fatal(err)
			}
			kernel, err := usecases.NewKernel(registry, tc.authorizer)
			if err != nil {
				t.Fatal(err)
			}
			adapter, err := mcpadapter.New(registry, kernel, usecases.Exposure{}, func(context.Context) (mcpadapter.Identity, error) {
				if tc.resolveErr != nil {
					return mcpadapter.Identity{}, tc.resolveErr
				}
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
			result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
				Name: descriptor.ID, Arguments: map[string]any{"name": tc.argument},
			})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || !strings.Contains(strings.ToLower(string(raw)), tc.want) || strings.Contains(string(raw), secret) {
				t.Fatalf("tool error = %s", raw)
			}
		})
	}
}

func TestMCPAdapterMiddlewareWrapsRegistryTool(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Name string `json:"name"`
	}
	type output struct {
		Message string `json:"message"`
	}
	descriptor, err := usecases.Define[input, output](usecases.Meta{
		ID: "records_wrapped", Version: "v1", Title: "Wrapped records", Description: "List records.",
		Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAPIToken},
		Risk: usecases.RiskRead,
	}, func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[output], error) {
		return usecases.Reply[output]{Data: output{Message: "wrapped " + in.Name}}, nil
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
	middlewareCalled := false
	if err := adapter.RegisterWithMiddleware(server, func(gotDescriptor *usecases.Descriptor, tool *mcp.Tool, next mcp.ToolHandler) mcp.ToolHandler {
		middlewareCalled = true
		if gotDescriptor.ID != descriptor.ID || tool.Name != descriptor.ID {
			t.Fatalf("middleware metadata = %q %q", gotDescriptor.ID, tool.Name)
		}
		return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			result, err := next(ctx, req)
			if result != nil && !result.IsError {
				result.Content = append(result.Content, &mcp.TextContent{Text: "wrapped"})
			}
			return result, err
		}
	}); err != nil {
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
	result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{Name: descriptor.ID, Arguments: map[string]any{"name": "Ada"}})
	if err != nil || result.IsError {
		t.Fatalf("call = %+v, %v", result, err)
	}
	if !middlewareCalled || len(result.Content) != 2 || result.Content[1].(*mcp.TextContent).Text != "wrapped" {
		t.Fatalf("middleware = %v content = %#v", middlewareCalled, result.Content)
	}
}
