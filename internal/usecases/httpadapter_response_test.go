package usecases_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func TestHTTPAdapterResponseTransformHeadersAndNoContent(t *testing.T) {
	registry := usecases.NewRegistry()
	for _, binding := range []usecases.RouteBinding{
		{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/demo",
			ResponseHeaders: map[string]string{"Cache-Control": "no-store"},
		},
		{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost, Path: "/api/v1/demo-remove",
			SuccessStatus: http.StatusNoContent,
		},
	} {
		binding := binding
		descriptor, err := usecases.Define[struct{}, map[string]string](testMeta("demo_"+strings.ReplaceAll(binding.Path, "/", "_")+"_v1"),
			func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[map[string]string], error) {
				return usecases.Reply[map[string]string]{Data: map[string]string{"value": "raw"}, Summary: "ok"}, nil
			},
			usecases.WithRoute(binding),
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	actor := actorFixture()
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfaceAPI, usecases.Exposure{},
		func(_ *http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{Actor: actor.principal, WorkspaceID: actor.workspace, PrincipalKind: actor.kind}, nil
		},
		httpadapter.WithResponseTransform(func(response usecases.Response) any { return response.Data }),
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil))
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("transformed response = %d, headers %v", response.Code, response.Header())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || payload["value"] != "raw" || payload["data"] != nil {
		t.Fatalf("transformed payload = %s, %v", response.Body.String(), err)
	}
	removed := httptest.NewRecorder()
	mux.ServeHTTP(removed, httptest.NewRequest(http.MethodPost, "/api/v1/demo-remove", nil))
	if removed.Code != http.StatusNoContent || removed.Body.Len() != 0 || removed.Header().Get("Content-Type") != "" {
		t.Fatalf("no-content response = %d, headers %v, body %q", removed.Code, removed.Header(), removed.Body.String())
	}
}

type adapterHeaderData struct {
	ID      string `json:"id"`
	status  int
	headers map[string]string
}

func (d adapterHeaderData) HTTPStatusCode() int { return d.status }

func (d adapterHeaderData) HTTPHeaders() map[string]string { return d.headers }

func TestHTTPAdapterDynamicHeadersAndStatusOverride(t *testing.T) {
	registry := usecases.NewRegistry()
	descriptor, err := usecases.Define[struct{}, adapterHeaderData](testMeta("dynamic_headers_v1"),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[adapterHeaderData], error) {
			return usecases.Reply[adapterHeaderData]{Data: adapterHeaderData{
				ID: "r1", headers: map[string]string{"ETag": `"v1"`, "Location": "/api/v1/dynamic/r1", "Cache-Control": "private, no-store"},
			}}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/dynamic",
			ResponseHeaders: map[string]string{"Cache-Control": "no-store", "X-Static": "kept"},
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := usecases.Define[struct{}, adapterHeaderData](testMeta("dynamic_headers_hidden_v1"),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[adapterHeaderData], error) {
			return usecases.Reply[adapterHeaderData]{Data: adapterHeaderData{ID: "", status: http.StatusNoContent}}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/dynamic-hidden",
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []*usecases.Descriptor{descriptor, hidden} {
		if err := registry.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	actor := actorFixture()
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfaceAPI, usecases.Exposure{},
		func(_ *http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{Actor: actor.principal, WorkspaceID: actor.workspace, PrincipalKind: actor.kind}, nil
		},
		httpadapter.WithResponseTransform(func(response usecases.Response) any { return response.Data }),
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/dynamic", nil))
	if response.Code != http.StatusOK || response.Header().Get("ETag") != `"v1"` ||
		response.Header().Get("Location") != "/api/v1/dynamic/r1" ||
		response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("X-Static") != "kept" {
		t.Fatalf("dynamic response = %d headers %v body %s", response.Code, response.Header(), response.Body.String())
	}
	noContent := httptest.NewRecorder()
	mux.ServeHTTP(noContent, httptest.NewRequest(http.MethodGet, "/api/v1/dynamic-hidden", nil))
	if noContent.Code != http.StatusNoContent || noContent.Body.Len() != 0 || noContent.Header().Get("Content-Type") != "" {
		t.Fatalf("dynamic no-content = %d headers %v body %q", noContent.Code, noContent.Header(), noContent.Body.String())
	}
}
