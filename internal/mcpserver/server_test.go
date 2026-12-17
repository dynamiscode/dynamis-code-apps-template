package mcpserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/mcpadapter"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const testRequestID = "0123456789abcdef0123456789abcdef"

// connectClient opens a session with a bearer token. confirm answers every
// human-approval prompt, so destructive calls either run or are declined.
func connectClient(t *testing.T, handler http.Handler, secret string, confirm bool) *mcp.ClientSession {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-test", Version: "1.0.0"}, &mcp.ClientOptions{
		ElicitationHandler: func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			if confirm {
				return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"confirm": true}}, nil
			}
			return &mcp.ElicitResult{Action: "decline"}, nil
		},
	})
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: &authTransport{token: secret}},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

type testState struct {
	db           *sql.DB
	auth         *identity.Service
	actor        identity.Principal
	workspaceID  string
	workspaceKey identity.WorkspaceID
	token        identity.NewAPIToken
	handler      http.Handler
}

type authTransport struct {
	token      string
	origin     string
	approval   atomic.Bool
	sawSession atomic.Bool
}

func (transport *authTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+transport.token)
	clone.Header.Set("X-Request-ID", testRequestID)
	if transport.origin != "" {
		clone.Header.Set("Origin", transport.origin)
	}
	if transport.approval.Load() {
		clone.Header.Set("Mcp-Human-Approval", "true")
	}
	response, err := http.DefaultTransport.RoundTrip(clone)
	if err == nil && response.Header.Get("Mcp-Session-Id") != "" {
		transport.sawSession.Store(true)
	}
	return response, err
}

func TestMCPHTTPBoundariesAndLegacyInitialize(t *testing.T) {
	state := newTestStateWith(t, config.MCP{AllowedOrigins: []string{"https://client.example"}}, true)

	denied := postMCP(state.handler, "", "https://other.example", `{}`)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("denied Origin status = %d", denied.Code)
	}
	missing := postMCP(state.handler, "", "https://client.example", `{}`)
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", missing.Code)
	}
	oversized := postMCP(state.handler, state.token.Secret, "https://client.example", strings.Repeat("x", maxResultBytes+1))
	if oversized.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized request status = %d", oversized.Code)
	}
	legacyBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"legacy-test","version":"1"}}}`
	legacy := postMCP(state.handler, state.token.Secret, "https://client.example", legacyBody)
	if legacy.Code != http.StatusOK || !strings.Contains(legacy.Body.String(), `"protocolVersion":"2025-11-25"`) ||
		legacy.Header().Get("Mcp-Session-Id") != "" {
		t.Fatalf("legacy initialize = %d %s headers=%v", legacy.Code, legacy.Body.String(), legacy.Header())
	}

	readToken, err := state.auth.CreateAPIToken(context.Background(), state.actor, "read-only",
		[]identity.Permission{identity.ResourcesRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(state.handler)
	t.Cleanup(server.Close)
	transport := &authTransport{token: readToken.Secret, origin: "https://client.example"}
	client := mcp.NewClient(&mcp.Implementation{Name: "scope-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: transport},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "clients_create_v1", Arguments: map[string]any{
			"workspaceId": state.workspaceID, "displayName": "blocked",
		},
	})
	if err == nil {
		t.Fatal("read-only token created a client")
	}
	_ = session.Close()

	if err := state.auth.RevokeAPIToken(context.Background(), state.actor, readToken.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	revoked := postMCP(state.handler, readToken.Secret, "https://client.example", legacyBody)
	if revoked.Code != http.StatusUnauthorized || strings.Contains(revoked.Body.String(), readToken.Secret) {
		t.Fatalf("revoked token response = %d %s", revoked.Code, revoked.Body.String())
	}
}

func newTestState(t *testing.T, mcpConfig config.MCP) *testState {
	t.Helper()
	return newTestStateWith(t, mcpConfig, false)
}

// managementRegistryHandler mounts the same registry-backed management and
// workspace lifecycle tools the composed application exposes through MCP.
func managementRegistryHandler(t *testing.T, state *testState, cfg config.MCP, options ...Option) http.Handler {
	t.Helper()
	registry := usecases.NewRegistry()
	connections := workspaceemail.NewService(state.db, config.SQLite, state.auth, secretbox.Keyring{}, nil, nil)
	for _, load := range []func() ([]*usecases.Descriptor, error){
		func() ([]*usecases.Descriptor, error) { return managementinput.ManagedWorkspaceUseCases(state.auth) },
		func() ([]*usecases.Descriptor, error) { return managementinput.WorkspaceLifecycleUseCases(state.auth) },
		func() ([]*usecases.Descriptor, error) { return managementinput.ManagedConnectionUseCases(connections) },
		func() ([]*usecases.Descriptor, error) {
			return clients.NewService(state.db, config.SQLite, state.auth, 50).UseCases()
		},
		func() ([]*usecases.Descriptor, error) {
			return transactions.NewService(state.db, state.auth).AssistantUseCases()
		},
	} {
		descriptors, err := load()
		if err != nil {
			t.Fatal(err)
		}
		for _, descriptor := range descriptors {
			if err := registry.Register(descriptor); err != nil {
				t.Fatal(err)
			}
		}
	}
	kernel, err := usecases.NewKernel(registry, state.auth)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := mcpadapter.New(registry, kernel, usecases.Exposure{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(state.auth, cfg, nil, append(options, WithUseCases(adapter))...)
}

// newTestStateWith builds the test workspace. withClients composes the Clients
// service and registers its tools, as bootstrap does when Agent and Clients are composed.
// registryAdapterForClientsTransactions builds the MCP adapter for client and
// transaction descriptors, mirroring the composed application's registry.
func registryAdapterForClientsTransactions(t *testing.T, authService *identity.Service, clientService *clients.Service, transactionService *transactions.Service) *mcpadapter.Adapter {
	t.Helper()
	registry := usecases.NewRegistry()
	for _, load := range []func() ([]*usecases.Descriptor, error){
		clientService.UseCases,
		transactionService.AssistantUseCases,
	} {
		descriptors, err := load()
		if err != nil {
			t.Fatal(err)
		}
		for _, descriptor := range descriptors {
			if err := registry.Register(descriptor); err != nil {
				t.Fatal(err)
			}
		}
	}
	kernel, err := usecases.NewKernel(registry, authService)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := mcpadapter.New(registry, kernel, usecases.Exposure{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return adapter
}

func newTestStateWith(t *testing.T, mcpConfig config.MCP, withClients bool) *testState {
	t.Helper()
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
	authService, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := authService.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "MCP test",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := authService.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	scopes := []identity.Permission{identity.ResourcesRead, identity.ResourcesWrite}
	if withClients {
		for _, scope := range supportedScopes[2:] {
			scopes = append(scopes, identity.Permission(scope))
		}
		scopes = append(scopes, identity.MembersRead)
	}
	// supportedScopes includes non-grantable workspace:delete; seed it directly.
	token, err := authService.CreateAPIToken(ctx, actor, "MCP test", []identity.Permission{identity.ResourcesRead, identity.ResourcesWrite}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	scopeValues := make([]string, len(scopes))
	for i, s := range scopes {
		scopeValues[i] = string(s)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, strings.Join(scopeValues, " "), token.ID); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	var options []Option
	if withClients {
		clientService := clients.NewService(db, cfg.Database.Driver, authService, cfg.ClientFieldsMaxPerWorkspace)
		options = append(options, WithClients(clientService))
		options = append(options, WithUseCases(registryAdapterForClientsTransactions(t, authService, clientService, transactions.NewService(db, authService))))
	}
	return &testState{
		db: db, auth: authService, actor: actor, workspaceID: owner.WorkspaceID.String(), workspaceKey: owner.WorkspaceID, token: token,
		handler: NewHandler(authService, mcpConfig, logger, options...),
	}
}

func connectSession(t *testing.T, state *testState) *mcp.ClientSession {
	t.Helper()
	server := httptest.NewServer(state.handler)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "contract-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: &authTransport{token: state.token.Secret}},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, arguments any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("CallTool(%s) error = %v", name, err)
	}
	return result
}

func decodeOutput[T any](t *testing.T, result *mcp.CallToolResult) T {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool returned an error: %s", contentText(result))
	}
	var output T
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("encode structured output %T: %v", result.StructuredContent, err)
	}
	if err := json.Unmarshal(encoded, &output); err != nil {
		t.Fatalf("decode structured output %T: %v", result.StructuredContent, err)
	}
	return output
}

func contentText(result *mcp.CallToolResult) string {
	if len(result.Content) == 0 {
		return ""
	}
	text, _ := result.Content[0].(*mcp.TextContent)
	if text == nil {
		return ""
	}
	return text.Text
}

func postMCP(handler http.Handler, token, origin, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("X-Request-ID", testRequestID)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

type auditRow struct {
	action, outcome, requestID, metadata string
}

func auditRows(t *testing.T, db *sql.DB, eventType string) []auditRow {
	t.Helper()
	rows, err := db.Query(`SELECT action, outcome, COALESCE(request_id, ''), metadata FROM audit_events
		WHERE event_type = ? ORDER BY created_at`, eventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []auditRow
	for rows.Next() {
		var row auditRow
		if err := rows.Scan(&row.action, &row.outcome, &row.requestID, &row.metadata); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func findAudit(t *testing.T, rows []auditRow, action string) auditRow {
	t.Helper()
	for _, row := range rows {
		if row.action == action {
			return row
		}
	}
	t.Fatalf("no audit row for action %q in %+v", action, rows)
	return auditRow{}
}

func TestMCPReceivingMiddlewareAuditsEveryKnownMethod(t *testing.T) {
	state := newTestState(t, config.MCP{})
	server := httptest.NewServer(state.handler)
	t.Cleanup(server.Close)
	transport := &authTransport{token: state.token.Secret}
	client := mcp.NewClient(&mcp.Implementation{Name: "middleware-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: transport},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	t.Cleanup(func() { session.Close() })
	if _, err := session.ListTools(context.Background(), nil); err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}

	promptsBody := `{"jsonrpc":"2.0","id":2,"method":"prompts/list","params":{"_meta":{` + statelessMeta + `}}}`
	prompts := postMCPMethod(state.handler, state.token.Secret, "prompts/list", promptsBody)
	if prompts.Code != http.StatusOK || !strings.Contains(prompts.Body.String(), `"prompts":[]`) {
		t.Fatalf("prompts/list response = %d %s", prompts.Code, prompts.Body.String())
	}

	if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "client-supplied-name-v9", Arguments: map[string]any{},
	}); err == nil {
		t.Fatal("unregistered tool call succeeded")
	}
	unknownAudited := false
	for _, row := range auditRows(t, state.db, "mcp.tool.called") {
		if strings.Contains(row.action, "client-supplied") {
			t.Fatalf("client-supplied tool name reached audit: %+v", row)
		}
		if row.action == "tools/call" && row.outcome == "failure" && strings.Contains(row.metadata, `"error_category":"protocol_error"`) {
			unknownAudited = true
		}
	}
	if !unknownAudited {
		t.Fatal("unregistered tool call was not audited as tools/call failure")
	}

	rows := auditRows(t, state.db, "mcp.request.called")
	listed := findAudit(t, rows, "tools/list")
	if listed.outcome != "success" || listed.requestID != testRequestID || !strings.Contains(listed.metadata, `"duration_ms"`) ||
		!strings.Contains(listed.metadata, `"method":"tools/list"`) || strings.Contains(listed.metadata, state.token.Secret) {
		t.Fatalf("tools/list audit = %+v", listed)
	}
	prompted := findAudit(t, rows, "prompts/list")
	if prompted.outcome != "success" || prompted.requestID != testRequestID ||
		!strings.Contains(prompted.metadata, `"method":"prompts/list"`) || !strings.Contains(prompted.metadata, `"duration_ms"`) {
		t.Fatalf("prompts/list audit = %+v", prompted)
	}
}

func TestMCPReceivingMiddlewareRecoversPanicsWithoutLeakingValues(t *testing.T) {
	state := newTestState(t, config.MCP{})
	var logs bytes.Buffer
	h := &handler{
		identity: state.auth, logger: slog.New(slog.NewTextHandler(&logs, nil)), tools: map[string]*mcp.Tool{},
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "panic-server", Version: "1"}, nil)
	server.AddReceivingMiddleware(h.observe)
	type none struct{}
	addTool(server, h, &mcp.Tool{
		Name: "panic_v1", Description: "Panics for middleware tests.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, nil, func(context.Context, *mcp.CallToolRequest, none) (none, toolRun) {
		panic("super-secret-panic-value")
	})
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "panic-test", Version: "1"}, nil).Connect(
		context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })

	result := callTool(t, session, "panic_v1", map[string]any{})
	if !result.IsError || contentText(result) != "internal failure" {
		t.Fatalf("panic result = %+v", result)
	}
	if strings.Contains(logs.String(), "super-secret-panic-value") {
		t.Fatalf("panic value leaked into logs: %s", logs.String())
	}
	row := findAudit(t, auditRows(t, state.db, "mcp.tool.called"), "panic_v1")
	if row.outcome != "failure" || !strings.Contains(row.metadata, `"error_category":"internal"`) {
		t.Fatalf("panic audit = %+v", row)
	}
}

func TestMCPUnknownMethodIsRejected(t *testing.T) {
	state := newTestState(t, config.MCP{})
	body := `{"jsonrpc":"2.0","id":3,"method":"x/unknown","params":{"_meta":{` + statelessMeta + `}}}`
	response := postMCPMethod(state.handler, state.token.Secret, "x/unknown", body)
	if !strings.Contains(response.Body.String(), `"code":-32601`) {
		t.Fatalf("unknown method response = %d %s", response.Code, response.Body.String())
	}
}

const statelessMeta = `"io.modelcontextprotocol/protocolVersion":"2026-07-28",` +
	`"io.modelcontextprotocol/clientInfo":{"name":"raw-test","version":"1"},` +
	`"io.modelcontextprotocol/clientCapabilities":{}`

func postMCPMethod(handler http.Handler, token, method, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("MCP-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", method)
	request.Header.Set("X-Request-ID", testRequestID)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestMCPToolsListCacheHints(t *testing.T) {
	state := newTestState(t, config.MCP{})
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	response := postMCP(state.handler, state.token.Secret, "", body)
	if response.Code != http.StatusOK {
		t.Fatalf("tools/list status = %d body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Mcp-Session-Id") != "" {
		t.Fatalf("tools/list issued Mcp-Session-Id")
	}
	var envelope struct {
		Result struct {
			Tools      []struct{ Name string } `json:"tools"`
			TTLMs      int                     `json:"ttlMs"`
			CacheScope string                  `json:"cacheScope"`
		} `json:"result"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode tools/list: %v body = %s", err, response.Body.String())
	}
	if envelope.Result.TTLMs != 300_000 || envelope.Result.CacheScope != "public" {
		t.Fatalf("cache hints = ttlMs %d cacheScope %q", envelope.Result.TTLMs, envelope.Result.CacheScope)
	}
	if len(envelope.Result.Tools) != 0 {
		t.Fatalf("tools/list returned %d tools, want 0", len(envelope.Result.Tools))
	}

	// Discovery of other results is untouched: an unscoped method must not gain hints.
	ping := postMCP(state.handler, state.token.Secret, "", `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if strings.Contains(ping.Body.String(), "ttlMs") || strings.Contains(ping.Body.String(), "cacheScope") {
		t.Fatalf("ping gained cache hints: %s", ping.Body.String())
	}
}

// TestMCPPackageHasNoSQLOrShellImports pins the boundary that MCP tools reach
// data only through application use cases. Non-test files may not import SQL,
// the database layer, or process execution.
func TestMCPPackageHasNoSQLOrShellImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "database/sql" || strings.HasPrefix(path, "database/sql/") ||
				path == "os/exec" || strings.HasSuffix(path, "/internal/platform/database") {
				t.Fatalf("%s imports %s; MCP tools must call application use cases only", name, path)
			}
		}
	}
}
