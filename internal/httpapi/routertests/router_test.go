package routertests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func testRouter() *httpapi.Router {
	return httpapi.NewRouter(httpapi.Core{Config: config.HTTP{RequestsPerMinute: 100, AuthRequestsPerMin: 20, MaxConcurrent: 10, RequestTimeout: time.Second}})
}

func TestRouterRegistersOnlyModulesAndRejectsDuplicateOperationIDs(t *testing.T) {
	const first = `{"openapi":"3.1.0","info":{"title":"test","version":"1"},"paths":{"/health/live":{"get":{"operationId":"health"}}}}`
	const second = `{"openapi":"3.1.0","info":{"title":"test","version":"1"},"paths":{"/other":{"get":{"operationId":"health"}}}}`
	router := testRouter()
	health := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if err := router.Register(json.RawMessage(first), map[string]http.HandlerFunc{"health": health}); err != nil {
		t.Fatal(err)
	}
	if err := router.Register(json.RawMessage(second), map[string]http.HandlerFunc{"health": health}); err == nil {
		t.Fatal("duplicate operation ID accepted")
	}
	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("health route status = %d", response.Code)
	}
	openapi, err := router.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(openapi, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Paths) != 1 || document.Paths["/health/live"] == nil {
		t.Fatalf("registered paths = %v", document.Paths)
	}
}

func TestRouterRegisterExceptKeepsOpenAPIButSkipsLegacyHandler(t *testing.T) {
	const spec = `{"openapi":"3.1.0","info":{"title":"test","version":"1"},"paths":{"/api/v1/kept":{"get":{"operationId":"kept"}},"/api/v1/migrated":{"get":{"operationId":"migrated"}}}}`
	router := testRouter()
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if err := router.RegisterExcept(json.RawMessage(spec), map[string]http.HandlerFunc{"kept": handler}, map[string]bool{"migrated": true}); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/migrated", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("excluded operation status = %d, want %d", response.Code, http.StatusNotFound)
	}
	openapi, err := router.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(openapi), `"/api/v1/migrated"`) || !strings.Contains(string(openapi), `"/api/v1/kept"`) {
		t.Fatalf("openapi dropped a migrated path: %s", openapi)
	}
	if err := router.RegisterExcept(json.RawMessage(`{"openapi":"3.1.0","info":{"title":"test","version":"1"},"paths":{"/api/v1/missing":{"get":{"operationId":"missing"}}}}`), nil, nil); err == nil {
		t.Fatal("missing handler accepted")
	}
}

func TestRouterHandlesNonOpenAPIRoutesWithoutPublishingThem(t *testing.T) {
	router := testRouter()
	mcp := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	if err := router.Handle("GET /mcp", mcp); err != nil {
		t.Fatal(err)
	}
	if err := router.Handle("GET /mcp", mcp); err == nil {
		t.Fatal("duplicate non-OpenAPI route accepted")
	}

	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("MCP route status = %d", response.Code)
	}

	openapi, err := router.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(openapi, &document); err != nil {
		t.Fatal(err)
	}
	if _, exists := document.Paths["/mcp"]; exists {
		t.Fatalf("non-OpenAPI path published: %v", document.Paths)
	}
}

func TestRouterRootFallbackServesOnlyUnmatchedPaths(t *testing.T) {
	const spec = `{"openapi":"3.1.0","info":{"title":"test","version":"1"},"paths":{"/api/health":{"get":{"operationId":"health"}}}}`
	router := testRouter()
	if err := router.Register(json.RawMessage(spec), map[string]http.HandlerFunc{
		"health": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
	}); err != nil {
		t.Fatal(err)
	}
	if err := router.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})); err != nil {
		t.Fatal(err)
	}

	handler := router.Handler()
	apiResponse := httptest.NewRecorder()
	handler.ServeHTTP(apiResponse, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if apiResponse.Code != http.StatusNoContent {
		t.Fatalf("API route status = %d, want %d", apiResponse.Code, http.StatusNoContent)
	}
	fallbackResponse := httptest.NewRecorder()
	handler.ServeHTTP(fallbackResponse, httptest.NewRequest(http.MethodGet, "/ui", nil))
	if fallbackResponse.Code != http.StatusOK {
		t.Fatalf("fallback status = %d, want %d", fallbackResponse.Code, http.StatusOK)
	}
}
