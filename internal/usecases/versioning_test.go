package usecases_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func TestRegistryVersionsUseCasesSeparatelyAndServesLatestToLatestOnlySurfaces(t *testing.T) {
	registry := usecases.NewRegistry()
	versions := map[string]string{}
	for _, version := range []string{"v1", "v2"} {
		meta := testMeta("records_read")
		meta.Version = version
		descriptor, err := usecases.Define[struct{}, string](meta,
			func(_ context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
				return usecases.Reply[string]{Data: versions[ex.Descriptor.Version], Summary: "ok"}, nil
			},
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/records",
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		versions[version] = version
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}

	latest, ok := registry.Get("records_read")
	if !ok || latest.Version != "v2" {
		t.Fatalf("latest = %#v, ok = %v", latest, ok)
	}
	if old, ok := registry.GetVersion("records_read", "v1"); !ok || old.Version != "v1" {
		t.Fatalf("v1 = %#v, ok = %v", old, ok)
	}
	for _, descriptor := range registry.All() {
		wantPath := "/api/" + descriptor.Version + "/records"
		if routes := descriptor.Routes(); len(routes) != 1 || routes[0].Path != wantPath {
			t.Fatalf("%s routes = %#v, want path %q", descriptor.Version, routes, wantPath)
		}
	}
	if got := len(registry.LatestForSurface(usecases.SurfaceMCP)); got != 1 {
		t.Fatalf("latest MCP descriptors = %d, want 1", got)
	}
	if got := registry.LatestForSurface(usecases.SurfaceMCP)[0]; got.Version != "v2" {
		t.Fatalf("latest MCP version = %q, want v2", got.Version)
	}

	authorizer := &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}}
	kernel, err := usecases.NewKernel(registry, authorizer)
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfaceAPI, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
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
	for _, version := range []string{"v1", "v2"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/"+version+"/records", nil))
		if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != `"`+version+`"` {
			t.Fatalf("%s response = %d %s", version, response.Code, response.Body.String())
		}
	}
}

func TestRegistryRejectsVersionedIDAndMissingVersion(t *testing.T) {
	for _, testCase := range []struct {
		name string
		meta usecases.Meta
	}{
		{name: "version in id", meta: usecases.Meta{
			ID: "records_read_v1", Version: "v1", Title: "Read", Description: "Read records.",
			Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: usecases.UserPrincipalKinds(), Risk: usecases.RiskRead,
		}},
		{name: "missing version", meta: usecases.Meta{
			ID: "records_read", Title: "Read", Description: "Read records.",
			Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: usecases.UserPrincipalKinds(), Risk: usecases.RiskRead,
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			descriptor, err := usecases.Define[struct{}, string](testCase.meta, func(context.Context, usecases.Execution, struct{}) (usecases.Reply[string], error) {
				return usecases.Reply[string]{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := usecases.NewRegistry().Register(descriptor); err == nil {
				t.Fatal("expected registry registration to fail")
			}
		})
	}
}
