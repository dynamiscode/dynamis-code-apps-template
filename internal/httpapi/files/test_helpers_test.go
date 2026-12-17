package files

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func testHandler(t *testing.T) (http.Handler, *sql.DB, string, string) {
	return testHandlerWithStorage(t, nil)
}

func testHandlerWithStorage(t *testing.T, storage func(*config.Storage)) (http.Handler, *sql.DB, string, string) {
	return testHandlerWithBodyLimit(t, storage, "1024")
}

func testHandlerWithBodyLimit(t *testing.T, storage func(*config.Storage), bodyLimit string) (http.Handler, *sql.DB, string, string) {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(key string) (string, bool) {
		if key == "HTTP_MAX_BODY_BYTES" {
			return bodyLimit, true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	cfg.Storage.LocalPath = t.TempDir()
	if storage != nil {
		storage(&cfg.Storage)
	}
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, principal, "test", []identity.Permission{"files:read", "files:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	objectStore, err := appfiles.NewStore(ctx, cfg.Storage, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	service := appfiles.NewService(db, cfg.Database.Driver, auth, objectStore,
		cfg.Storage.MaxObjectBytes, cfg.Storage.MaxWorkspaceBytes, cfg.Storage.SignedURLTTL, cfg.Storage.S3Prefix)
	router := httpapi.NewRouter(httpapi.Core{DB: db, Identity: auth, Config: cfg.HTTP, Logger: slog.Default()})
	router.SetFileHandling(cfg.Storage.MaxObjectBytes, "")
	if err := Register(router, service); err != nil {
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
	return router.Handler(), db, owner.WorkspaceID.String(), token.Secret
}

func serveAuthorized(handler http.Handler, method, target, body, token string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertProblem(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if response.Code != status || response.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("problem response = %d %s, %s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	var value struct {
		Status    int    `json:"status"`
		Code      string `json:"code"`
		RequestID string `json:"requestId"`
		Type      string `json:"type"`
		Instance  string `json:"instance"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	if value.Status != status || value.Code != code || value.RequestID == "" || value.Type == "" || value.Instance == "" {
		t.Fatalf("problem = %+v", value)
	}
}
