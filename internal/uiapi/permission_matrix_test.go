package uiapi

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scaffold"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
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
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/move-review"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/move"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance/corrections"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/clients/{clientId}/follow-ups"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/clients/{clientId}/follow-ups"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/clients/{clientId}/follow-ups/{followUpId}/cancel"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/settings/client-followups"},
	{"group-sessions", "PATCH", "/workspaces/{workspaceId}/settings/client-followups"},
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
	"{followUpId}", "1",
)

func permissionRouteHandler() http.Handler {
	return New(nil, "service-secret", "https://app.example",
		WithClientDetail((*appclients.Service)(nil)),
		WithWorkspaceExport((*portability.Service)(nil)),
		WithGroupScheduling((*bookings.Service)(nil)),
		WithFollowUps((*catalogclients.Service)(nil)),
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
		destination := filepath.Join(t.TempDir(), "app")
		if err := scaffold.Generate(context.Background(), scaffold.Input{
			Destination:   destination,
			Name:          "Ledger",
			Module:        "example.com/acme/ledger",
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

		registered := generatedHandlerPatterns(t, filepath.Join(destination, "internal", "uiapi"))
		for _, route := range requiredPermissionRoutes {
			pattern := route.method + " " + route.path
			if !registered[pattern] {
				t.Errorf("%s is not registered by the generated scaffold handler", pattern)
			}
		}
	})
}

func generatedHandlerPatterns(t *testing.T, directory string) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(directory, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	patterns := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "HandleFunc" || len(call.Args) < 1 {
				return true
			}
			if pattern, ok := routePatternLiteral(call.Args[0]); ok {
				patterns[pattern] = true
			}
			return true
		})
	}
	return patterns
}

func routePatternLiteral(expr ast.Expr) (string, bool) {
	var builder strings.Builder
	var walk func(ast.Expr) bool
	walk = func(node ast.Expr) bool {
		switch value := node.(type) {
		case *ast.BasicLit:
			if value.Kind != token.STRING {
				return false
			}
			text, err := strconv.Unquote(value.Value)
			if err != nil {
				return false
			}
			builder.WriteString(text)
			return true
		case *ast.BinaryExpr:
			return value.Op == token.ADD && walk(value.X) && walk(value.Y)
		case *ast.ParenExpr:
			return walk(value.X)
		case *ast.Ident, *ast.SelectorExpr:
			return true
		default:
			return false
		}
	}
	if !walk(expr) {
		return "", false
	}
	return builder.String(), true
}
