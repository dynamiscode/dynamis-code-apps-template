package httpapi_test

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appctl"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	httpclients "example.com/dynamis-code/apps-template/internal/httpapi/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestClientCapacityRESTAndCLI(t *testing.T) {
	handler, db, workspace, token := testHandler(t)
	testClientCapacityRESTAndCLI(t, handler, db, workspace, token)
}

func TestClientCapacityPostgresRESTAndCLI(t *testing.T) {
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
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	service := appclients.NewService(db, config.Postgres, auth, 50)
	router := httpapi.NewRouter(httpapi.Core{DB: db, Identity: auth, Config: cfg.HTTP})
	if err := httpclients.Register(router, httpclients.Services{
		Clients: service, Engagement: engagement.NewService(db, config.Postgres, auth),
		Intake: intake.NewService(db, config.Postgres, auth, service),
	}); err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth, usecases.WithIdempotencyStore(usecases.NewMemoryIdempotencyStore(nil), time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := httpapi.MountUseCaseAPIRoutes(router, registry, kernel, usecases.Exposure{}); err != nil {
		t.Fatal(err)
	}
	testClientCapacityRESTAndCLI(t, router.Handler(), db, owner.WorkspaceID.String(), token.Secret)
}

func testClientCapacityRESTAndCLI(t *testing.T, handler http.Handler, db *sql.DB, workspace, token string) {
	t.Helper()
	id := identity.ParseWorkspaceIDOrZero(workspace)
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES ($1, 0)`, id); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + workspace + "/clients"
	response := serveAuthorized(handler, http.MethodPost, path, `{"displayName":"Blocked"}`, token, nil)
	assertProblem(t, response, http.StatusConflict, "client-limit")
	if body := response.Body.String(); !strings.Contains(body, "client limit") || strings.Contains(body, "remaining") {
		t.Fatalf("unsafe or unhelpful feedback: %s", body)
	}
	if got := serveAuthorized(handler, http.MethodGet, path, "", token, nil); got.Code != http.StatusOK {
		t.Fatalf("read while limited: %d", got.Code)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	env := func(key string) string {
		switch key {
		case "APPCTL_BASE_URL":
			return server.URL
		case "APPCTL_TOKEN":
			return token
		}
		return ""
	}
	var stdout, stderr bytes.Buffer
	if code := appctl.Run([]string{"clients", "create", "--workspace", workspace, "--display-name", "Blocked"}, env, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "client limit") {
		t.Fatalf("CLI rejection: code=%d stderr=%s", code, stderr.String())
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET client_limit = NULL WHERE workspace_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if got := serveAuthorized(handler, http.MethodPost, path, `{"displayName":"Allowed"}`, token, nil); got.Code != http.StatusCreated {
		t.Fatalf("create after removal: %d %s", got.Code, got.Body.String())
	}
}
