package root

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appctl"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type smokeTransport struct {
	token string
}

func (transport smokeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+transport.token)
	clone.Header.Set("X-Request-ID", "0123456789abcdef0123456789abcdef")
	return http.DefaultTransport.RoundTrip(clone)
}

func TestAgentSurfacesLiveSmoke(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	app, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	owner, err := app.Identity.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "smoke@example.com", Password: "long-enough-password", WorkspaceName: "Smoke",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := app.Identity.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	token, err := app.Identity.CreateAPIToken(ctx, actor, "smoke",
		[]identity.Permission{identity.ResourcesRead, identity.ResourcesWrite, "clients:read", "clients:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Handler)
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	// Browser pages (/login, clients list) are owned by the TanStack frontend;
	// the Go service must not serve them.
	loginPage, err := browser.Get(server.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	loginPage.Body.Close()
	if loginPage.StatusCode != http.StatusNotFound {
		t.Fatalf("Go /login status = %d, want 404 (TanStack-owned)", loginPage.StatusCode)
	}
	clientsPage, err := browser.Get(server.URL + "/workspaces/" + owner.WorkspaceID.String() + "/clients")
	if err != nil {
		t.Fatal(err)
	}
	clientsPage.Body.Close()
	if clientsPage.StatusCode != http.StatusNotFound {
		t.Fatalf("Go clients page status = %d, want 404 (TanStack-owned)", clientsPage.StatusCode)
	}
	// API login establishes the session/CSRF cookies the SSE stream below needs.
	loginResponse, err := browser.Post(server.URL+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"email":"smoke@example.com","password":"long-enough-password"}`))
	if err != nil {
		t.Fatal(err)
	}
	loginResponse.Body.Close()
	if loginResponse.StatusCode != http.StatusOK {
		t.Fatalf("API login status=%d", loginResponse.StatusCode)
	}

	endpoint := server.URL + "/api/v1/workspaces/" + owner.WorkspaceID.String() + "/clients"
	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewBufferString(`{"displayName":"smoke client"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token.Secret)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var created struct {
		ID string `json:"id"`
	}
	if response.StatusCode != http.StatusCreated || json.NewDecoder(response.Body).Decode(&created) != nil || created.ID == "" {
		t.Fatalf("REST create status = %d", response.StatusCode)
	}

	var stdout, stderr bytes.Buffer
	exit := appctl.Run([]string{"clients", "show", "--workspace", owner.WorkspaceID.String(), "--client", created.ID},
		func(key string) string {
			if key == "APPCTL_BASE_URL" {
				return server.URL
			}
			if key == "APPCTL_TOKEN" {
				return token.Secret
			}
			return ""
		}, &stdout, &stderr)
	if exit != 0 || stderr.Len() != 0 || !json.Valid(stdout.Bytes()) {
		t.Fatalf("CLI exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
	}
	var shown struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &shown); err != nil || shown.ID != created.ID || shown.DisplayName != "smoke client" {
		t.Fatalf("CLI show = %q, %v", stdout.String(), err)
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "live-smoke", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             server.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: smokeTransport{token: token.Secret}},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatalf("MCP connect error = %v", err)
	}
	t.Cleanup(func() { session.Close() })
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "clients_get_v1", Arguments: map[string]any{
			"workspaceId": owner.WorkspaceID.String(), "clientId": created.ID,
		},
	})
	if err != nil || result.IsError || len(result.Content) != 1 {
		t.Fatalf("MCP get result=%+v error=%v", result, err)
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !bytes.Contains([]byte(text.Text), []byte(created.ID)) {
		t.Fatalf("MCP content = %#v", result.Content)
	}

	streamContext, cancelStream := context.WithTimeout(ctx, 5*time.Second)
	defer cancelStream()
	streamRequest, err := http.NewRequestWithContext(streamContext, http.MethodGet,
		server.URL+"/workspaces/"+owner.WorkspaceID.String()+"/clients/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	streamResponse, err := browser.Do(streamRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer streamResponse.Body.Close()
	if streamResponse.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d", streamResponse.StatusCode)
	}
	ready := make(chan struct{})
	events := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(streamResponse.Body)
		readySent := false
		resync := false
		for scanner.Scan() {
			line := scanner.Text()
			if line == "event: resync" && !readySent {
				resync = true
			}
			if strings.HasPrefix(line, "data: ") {
				if resync {
					close(ready)
					readySent = true
					resync = false
					continue
				}
				events <- line
				return
			}
		}
	}()
	select {
	case <-ready:
	case <-streamContext.Done():
		t.Fatal("SSE initial resync timed out")
	}
	secondRequest, err := http.NewRequest(http.MethodPost, endpoint,
		bytes.NewBufferString(`{"displayName":"SSE smoke client"}`))
	if err != nil {
		t.Fatal(err)
	}
	secondRequest.Header.Set("Authorization", "Bearer "+token.Secret)
	secondRequest.Header.Set("Content-Type", "application/json")
	secondResponse, err := http.DefaultClient.Do(secondRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer secondResponse.Body.Close()
	var second struct {
		ID string `json:"id"`
	}
	if secondResponse.StatusCode != http.StatusCreated || json.NewDecoder(secondResponse.Body).Decode(&second) != nil || second.ID == "" {
		t.Fatalf("second REST create status = %d", secondResponse.StatusCode)
	}
	select {
	case event := <-events:
		if !strings.Contains(event, second.ID) {
			t.Fatalf("SSE event = %s, want client %s", event, second.ID)
		}
	case <-streamContext.Done():
		t.Fatal("SSE client notification timed out")
	}
}

func TestAgentOAuthMetadataRouteIsOptIn(t *testing.T) {
	ctx := context.Background()
	const (
		metadataPath = "/.well-known/oauth-protected-resource/mcp"
		challenge    = `Bearer resource_metadata="https://app.example.com/.well-known/oauth-protected-resource/mcp"`
	)
	newApp := func(t *testing.T, oauth bool) *App {
		t.Helper()
		cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
		if err != nil {
			t.Fatal(err)
		}
		cfg.Database.SQLitePath = ":memory:"
		cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
		if oauth {
			cfg.PublicURL = "https://app.example.com"
			cfg.MCP.OAuthAuthorizationServer = "https://idp.example.com/tenant"
			cfg.MCP.OAuthResourceURL = "https://app.example.com/mcp"
		}
		app, err := New(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { app.Close() })
		return app
	}

	newBuiltInApp := func(t *testing.T) *App {
		t.Helper()
		cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
		if err != nil {
			t.Fatal(err)
		}
		cfg.Database.SQLitePath = ":memory:"
		cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
		cfg.PublicURL = "https://app.example.com"
		cfg.MCP.OAuthBuiltIn = true
		cfg.MCP.OAuthAuthorizationServer = "https://app.example.com"
		cfg.MCP.OAuthResourceURL = "https://app.example.com/mcp"
		app, err := New(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { app.Close() })
		return app
	}

	enabled := newApp(t, true)
	metadata := httptest.NewRecorder()
	enabled.Handler.ServeHTTP(metadata, httptest.NewRequest(http.MethodGet, metadataPath, nil))
	if metadata.Code != http.StatusOK || !strings.Contains(metadata.Body.String(), `"resource":"https://app.example.com/mcp"`) {
		t.Fatalf("enabled metadata = %d %s", metadata.Code, metadata.Body.String())
	}
	challengeResponse := httptest.NewRecorder()
	enabled.Handler.ServeHTTP(challengeResponse, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`)))
	if challengeResponse.Code != http.StatusUnauthorized || challengeResponse.Header().Get("WWW-Authenticate") != challenge {
		t.Fatalf("enabled /mcp challenge = %d WWW-Authenticate=%q", challengeResponse.Code, challengeResponse.Header().Get("WWW-Authenticate"))
	}

	builtIn := newBuiltInApp(t)
	// The consent page is owned by the TanStack frontend; Go must not serve it.
	authorize := httptest.NewRecorder()
	builtIn.Handler.ServeHTTP(authorize, httptest.NewRequest(http.MethodGet, "/oauth/authorize?response_type=code", nil))
	if authorize.Code != http.StatusNotFound {
		t.Fatalf("built-in consent = %d, want 404 (TanStack-owned)", authorize.Code)
	}
	serverMetadata := httptest.NewRecorder()
	builtIn.Handler.ServeHTTP(serverMetadata, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	if serverMetadata.Code != http.StatusOK || !strings.Contains(serverMetadata.Body.String(), `"registration_endpoint":"https://app.example.com/oauth/register"`) {
		t.Fatalf("built-in AS metadata = %d %s", serverMetadata.Code, serverMetadata.Body.String())
	}

	disabled := newApp(t, false)
	absentAuthorize := httptest.NewRecorder()
	disabled.Handler.ServeHTTP(absentAuthorize, httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil))
	if absentAuthorize.Code != http.StatusNotFound {
		t.Fatalf("disabled consent route = %d, want 404", absentAuthorize.Code)
	}
	absent := httptest.NewRecorder()
	disabled.Handler.ServeHTTP(absent, httptest.NewRequest(http.MethodGet, metadataPath, nil))
	if absent.Code != http.StatusNotFound {
		t.Fatalf("disabled metadata = %d, want 404", absent.Code)
	}
	plain := httptest.NewRecorder()
	disabled.Handler.ServeHTTP(plain, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`)))
	if plain.Code != http.StatusUnauthorized || plain.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("disabled /mcp challenge = %d WWW-Authenticate=%q", plain.Code, plain.Header().Get("WWW-Authenticate"))
	}
}

func TestWorkspaceLifecycleRealCLI(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.WorkspaceMode = config.WorkspaceModeSingle
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	app, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	root, err := app.Identity.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "cli@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var workspace, child identity.WorkspaceID
	for _, target := range []struct {
		id   *identity.WorkspaceID
		name string
	}{{&workspace, "Managed"}, {&child, "Promoted"}} {
		if err := app.DB.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, target.name, now).Scan(target.id); err != nil {
			t.Fatal(err)
		}
		if _, err := app.DB.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, *target.id, root.UserID, now); err != nil {
			t.Fatal(err)
		}
	}
	grants := `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":true,"delegate":true},"connections":{"exercise":true,"delegate":true}}`
	for _, edge := range [][2]identity.WorkspaceID{{workspace, root.WorkspaceID}, {child, workspace}} {
		if _, err := app.DB.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge[0], edge[1], now, grants); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.DB.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'private-sender@example.com', '', 'localhost', 25, '', 'private-ciphertext', 1, '', 0, '', ?, ?)`, child, workspace, now, now); err != nil {
		t.Fatal(err)
	}
	actor, err := app.Identity.Authorize(ctx, root.UserID, workspace, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	deletion, err := app.Identity.CreateAPIToken(ctx, actor, "delete", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, string(identity.WorkspaceDelete), deletion.ID); err != nil {
		t.Fatal(err)
	}
	limited, err := app.Identity.CreateAPIToken(ctx, actor, "limited", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	rootActor, err := app.Identity.Authorize(ctx, root.UserID, root.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := app.Identity.CreateAPIToken(ctx, rootActor, "recovery", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Handler)
	t.Cleanup(server.Close)
	binary := filepath.Join(t.TempDir(), "appctl")
	build := exec.Command("go", "build", "-o", binary, "../../../cmd/appctl")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build appctl: %v: %s", err, output)
	}
	run := func(token string, args ...string) (string, error) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		cmd.Env = append(os.Environ(), "APPCTL_BASE_URL="+server.URL, "APPCTL_TOKEN="+token)
		output, err := cmd.CombinedOutput()
		text := string(output)
		for _, secret := range []string{deletion.Secret, limited.Secret, recovery.Secret, "private-ciphertext", "private-sender@example.com"} {
			if strings.Contains(text, secret) {
				t.Fatal("CLI output disclosed credentials or unauthorized sender details")
			}
		}
		return text, err
	}
	if output, err := run(limited.Secret, "workspace", "deletion-preview", "--workspace", workspace.String()); err == nil {
		t.Fatalf("token without deletion scope succeeded: %s", output)
	}
	if _, err := app.DB.Exec(`UPDATE workspace_members SET role = 'admin' WHERE workspace_id = ? AND user_id = ?`, workspace, root.UserID); err != nil {
		t.Fatal(err)
	}
	if output, err := run(deletion.Secret, "workspace", "deletion-preview", "--workspace", workspace.String()); err == nil {
		t.Fatalf("non-owner preview succeeded: %s", output)
	}
	if _, err := app.DB.Exec(`UPDATE workspace_members SET role = 'owner' WHERE workspace_id = ? AND user_id = ?`, workspace, root.UserID); err != nil {
		t.Fatal(err)
	}
	preview := func() string {
		t.Helper()
		output, err := run(deletion.Secret, "workspace", "deletion-preview", "--workspace", workspace.String())
		var result struct {
			WorkspaceID      string `json:"workspaceId"`
			ConsequenceToken string `json:"consequenceToken"`
			DirectChildren   []struct {
				Name string `json:"name"`
			} `json:"directChildren"`
		}
		if err != nil || json.Unmarshal([]byte(output), &result) != nil || result.WorkspaceID != workspace.String() || result.ConsequenceToken == "" || len(result.DirectChildren) != 1 || result.DirectChildren[0].Name != "Promoted" {
			t.Fatalf("CLI preview failed: %v %s", err, output)
		}
		return result.ConsequenceToken
	}
	secret := preview()
	at := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if output, err := run(deletion.Secret, "workspace", "deletion-schedule", "--workspace", workspace.String(), "--at", at, "--preview-token", secret, "--confirm"); err != nil {
		t.Fatalf("CLI schedule failed: %v %s", err, output)
	}
	scheduledOutput, err := run(deletion.Secret, "workspace", "deletion-preview", "--workspace", workspace.String())
	var scheduledPreview struct {
		ScheduledAt *time.Time `json:"scheduledAt"`
	}
	expectedAt, _ := time.Parse(time.RFC3339, at)
	if err != nil || json.Unmarshal([]byte(scheduledOutput), &scheduledPreview) != nil || scheduledPreview.ScheduledAt == nil || !scheduledPreview.ScheduledAt.Equal(expectedAt) {
		t.Fatalf("CLI scheduled preview failed: %v %s", err, scheduledOutput)
	}
	if output, err := run(deletion.Secret, "workspace", "deletion-cancel", "--workspace", workspace.String(), "--confirm"); err != nil {
		t.Fatalf("CLI cancel failed: %v %s", err, output)
	}
	canceledOutput, err := run(deletion.Secret, "workspace", "deletion-preview", "--workspace", workspace.String())
	scheduledPreview.ScheduledAt = nil
	if err != nil || json.Unmarshal([]byte(canceledOutput), &scheduledPreview) != nil || scheduledPreview.ScheduledAt != nil {
		t.Fatalf("CLI canceled preview failed: %v %s", err, canceledOutput)
	}
	if output, err := run(deletion.Secret, "workspace", "delete", "--workspace", workspace.String(), "--preview-token", preview(), "--confirm"); err != nil {
		t.Fatalf("CLI delete failed: %v %s", err, output)
	}
	if output, err := run(recovery.Secret, "workspace", "recoverable"); err != nil || !strings.Contains(output, workspace.String()) {
		t.Fatalf("CLI recoverable list failed: %v %s", err, output)
	}
	if output, err := run(recovery.Secret, "workspace", "restore", "--workspace", workspace.String(), "--confirm"); err != nil {
		t.Fatalf("CLI restore failed: %v %s", err, output)
	}
	if _, err := app.Identity.Authorize(ctx, root.UserID, workspace, identity.WorkspaceRead); err != nil {
		t.Fatalf("restored workspace is inaccessible: %v", err)
	}
	if output, err := run(deletion.Secret, "workspace", "deletion-preview", "--workspace", workspace.String()); err == nil {
		t.Fatalf("deleted workspace token revived on restoration: %s", output)
	}
	var managing identity.WorkspaceID
	if err := app.DB.QueryRow(`SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, child).Scan(&managing); err != nil || managing != root.WorkspaceID {
		t.Fatalf("promoted child manager = %s, %v", managing, err)
	}
}
