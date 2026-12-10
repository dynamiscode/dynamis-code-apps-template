package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestOptionalAdaptersExposeOnlyTheirMCPTools(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Agent module test",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "Agent module test", []identity.Permission{
		identity.ResourcesRead, identity.ResourcesWrite, identity.MembersRead,
	}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	clientService := clients.NewService(db, cfg.Database.Driver, auth, cfg.ClientFieldsMaxPerWorkspace)
	transactionsService := transactions.NewService(db, auth)
	cases := []struct {
		name        string
		withClients bool
		withTx      bool
		wantClients bool
		wantTrans   bool
	}{
		{name: "agent only"},
		{name: "agent and clients", withClients: true, wantClients: true},
		{name: "agent and transactions", withTx: true, wantTrans: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shared := base.NewServices(db, nil, cfg.Config, auth, nil, nil, nil)
			services, err := Compose(shared, &core.Services{}, cfg.AgentConfig)
			if err != nil {
				t.Fatal(err)
			}
			if tc.withClients {
				if err := ComposeClients(services, clientService); err != nil {
					t.Fatal(err)
				}
			}
			if tc.withTx {
				if err := ComposeTransactions(services, transactionsService); err != nil {
					t.Fatal(err)
				}
			}
			if err := Register(shared, services); err != nil {
				t.Fatal(err)
			}
			tools := listAgentTools(t, shared.Router.Handler(), token.Secret)
			hasClients, hasTransactions := false, false
			for _, tool := range tools {
				hasClients = hasClients || tool.Name == "clients_list_v1"
				hasTransactions = hasTransactions || tool.Name == "transactions_list_v1"
			}
			if hasClients != tc.wantClients {
				t.Errorf("clients_list_v1 present = %t, want %t", hasClients, tc.wantClients)
			}
			if hasTransactions != tc.wantTrans {
				t.Errorf("transactions_list_v1 present = %t, want %t", hasTransactions, tc.wantTrans)
			}
		})
	}
}

func listAgentTools(t *testing.T, handler http.Handler, token string) []*mcp.Tool {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "agent-module-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             server.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: agentAuthTransport{token: token}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatalf("connect MCP client: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list MCP tools: %v", err)
	}
	return result.Tools
}

type agentAuthTransport struct{ token string }

func (transport agentAuthTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+transport.token)
	return http.DefaultTransport.RoundTrip(clone)
}
