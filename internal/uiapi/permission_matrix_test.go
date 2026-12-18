package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scaffold"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

// requiredPermissionRoutes are the permission-sensitive private UI routes the
// source repository and generated scaffold apps must both register. The root
// and scaffold handlers are separate handlers, so a route added to one can be
// forgotten in the other; this matrix fails on either drift.
var requiredPermissionRoutes = []struct {
	scope  string
	method string
	path   string
}{
	{"review-cases", "GET", "/workspaces/{workspaceId}/review-cases"},
	{"review-cases", "POST", "/workspaces/{workspaceId}/review-cases"},
	{"review-cases", "GET", "/workspaces/{workspaceId}/review-cases/{caseId}"},
	{"review-cases", "POST", "/workspaces/{workspaceId}/review-cases/{caseId}/resolve"},
	{"workspace-export", "GET", "/workspaces/{workspaceId}/settings/export"},
	{"workspace-export", "GET", "/workspaces/{workspaceId}/settings/export/download"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/scheduling/{resourceId}/group-sessions"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/{resourceId}/group-sessions"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/capacity"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/roster"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/clients/{clientId}/courtesy"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/cancel"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance/corrections"},
	{"customer-group-sessions", "GET", "/customer/workspaces"},
	{"customer-group-sessions", "GET", "/workspaces/{workspaceId}/customer/bookings"},
	{"customer-group-sessions", "GET", "/workspaces/{workspaceId}/customer/courtesy"},
	{"customer-group-sessions", "POST", "/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations"},
	{"customer-group-sessions", "POST", "/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations/{reservationId}/cancel"},
}

var permissionRouteRequestPath = strings.NewReplacer(
	"{workspaceId}", "1",
	"{caseId}", "1",
	"{resourceId}", "1",
	"{bookingId}", "1",
	"{reservationId}", "1",
	"{clientId}", "1",
)

func permissionRouteHandler() http.Handler {
	return New(nil, "service-secret", "https://app.example",
		WithClientDetail((*appclients.Service)(nil)),
		WithWorkspaceExport((*portability.Service)(nil)),
		WithGroupScheduling((*bookings.Service)(nil)),
	)
}

func TestPermissionMatrixRoutesRegisteredInRootAndScaffold(t *testing.T) {
	t.Run("root", func(t *testing.T) {
		handler := permissionRouteHandler()
		for _, route := range requiredPermissionRoutes {
			t.Run(route.scope+"/"+route.method+" "+route.path, func(t *testing.T) {
				request := httptest.NewRequest(route.method, prefix+permissionRouteRequestPath.Replace(route.path), nil)
				request.Header.Set("Authorization", "Bearer service-secret")
				if route.method != http.MethodGet {
					request.Header.Set("Origin", "https://app.example")
				}
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, request)
				if rec.Code != http.StatusUnauthorized {
					t.Fatalf("%s %s = %d (%s); route is not registered", route.method, route.path, rec.Code, rec.Body.String())
				}
			})
		}
	})

	t.Run("scaffold", func(t *testing.T) {
		const module = "example.com/acme/ledger"
		destination := filepath.Join(t.TempDir(), "app")
		if err := scaffold.Generate(context.Background(), scaffold.Input{
			Destination:   destination,
			Name:          "Ledger",
			Module:        module,
			RepositoryURL: "https://github.com/acme/ledger",
			SecurityURL:   "https://github.com/acme/ledger/security/advisories/new",
			Maintainer:    "@acme/platform",
			SourceURL:     "https://github.com/dynamiscode/dynamis-code-apps-template",
			Version:       "0.1.0",
			Commit:        strings.Repeat("a", 40),
			Capabilities: []scaffold.CapabilityID{
				scaffold.CapabilityCore, scaffold.CapabilityIdentity, scaffold.CapabilityAgent,
				scaffold.CapabilityClients, scaffold.CapabilityCustomerGrants, scaffold.CapabilityCatalog,
				scaffold.CapabilityGroupSessions,
			},
		}); err != nil {
			t.Fatal(err)
		}

		var routes strings.Builder
		for _, route := range requiredPermissionRoutes {
			fmt.Fprintf(&routes, "\t{%q, %q, %q},\n", route.scope, route.method, route.path)
		}
		testSource := fmt.Sprintf(`package uiapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appclients %q
	%q
	bookings %q
)

func TestPermissionMatrixRoutesRegisteredInScaffold(t *testing.T) {
	handler := New(nil, "service-secret", "https://app.example",
		WithClientDetail((*appclients.Service)(nil)),
		WithWorkspaceExport((*portability.Service)(nil)),
		WithGroupScheduling((*bookings.Service)(nil)),
	)
	requestPath := strings.NewReplacer(
		"{workspaceId}", "1",
		"{caseId}", "1",
		"{resourceId}", "1",
		"{bookingId}", "1",
		"{reservationId}", "1",
		"{clientId}", "1",
	)
	for _, route := range []struct {
		scope, method, path string
	}{
%s	} {
		t.Run(route.scope+"/"+route.method+" "+route.path, func(t *testing.T) {
			request := httptest.NewRequest(route.method, prefix+requestPath.Replace(route.path), nil)
			request.Header.Set("Authorization", "Bearer service-secret")
			if route.method != http.MethodGet {
				request.Header.Set("Origin", "https://app.example")
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, request)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%%s %%s = %%d (%%s); route is not registered", route.method, route.path, rec.Code, rec.Body.String())
			}
		})
	}
}
`, module+"/internal/clients", module+"/internal/portability", module+"/internal/scheduling/catalog", routes.String())
		if err := os.WriteFile(filepath.Join(destination, "internal", "uiapi", "permission_matrix_test.go"), []byte(testSource), 0o600); err != nil {
			t.Fatal(err)
		}
		command := exec.Command("go", "test", "./internal/uiapi", "-run", "^TestPermissionMatrixRoutesRegisteredInScaffold$")
		command.Dir = destination
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("run generated permission matrix: %v\n%s", err, output)
		}
	})
}
