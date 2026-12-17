// Package parity holds focused checks that the legacy HTTP/MCP surfaces and
// the use-case registry do not double-register owned routes or identifiers.
package parity

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appmodules/root"
	"example.com/dynamis-code/apps-template/internal/bootstrap"
	appcatalog "example.com/dynamis-code/apps-template/internal/catalog"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	httpcatalog "example.com/dynamis-code/apps-template/internal/httpapi/catalog"
	httpcatalogclients "example.com/dynamis-code/apps-template/internal/httpapi/catalog/clients"
	httpclients "example.com/dynamis-code/apps-template/internal/httpapi/clients"
	httpcore "example.com/dynamis-code/apps-template/internal/httpapi/core"
	httpfiles "example.com/dynamis-code/apps-template/internal/httpapi/files"
	httptransactions "example.com/dynamis-code/apps-template/internal/httpapi/transactions"
	"example.com/dynamis-code/apps-template/internal/identity"
	identityusecases "example.com/dynamis-code/apps-template/internal/identity/usecases"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/notifications"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	schedulingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	schedulingclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
	"example.com/dynamis-code/apps-template/internal/workspacesettings"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type allowAll struct{}

func (allowAll) PlanResourceAccess(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, _ identity.Permission) (identity.ResourceAccessPlan, error) {
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

// loadDescriptors returns every request-surface descriptor with zero-value
// services. Descriptor construction is pure metadata, so these routes match the
// routes composed by the real application without opening a database.
func loadDescriptors(t *testing.T) []*usecases.Descriptor {
	t.Helper()
	groups := []struct {
		name string
		load func() ([]*usecases.Descriptor, error)
	}{
		{"catalog", (&appcatalog.Service{}).UseCases},
		{"clients", (&appclients.Service{}).UseCases},
		{"engagements", (&engagement.Service{}).UseCases},
		{"additional engagements", (&engagement.Service{}).AdditionalUseCases},
		{"engagement actions", (&engagement.Service{}).ActionUseCases},
		{"files", (&appfiles.Service{}).UseCases},
		{"identity", func() ([]*usecases.Descriptor, error) { return identityusecases.UseCases(&identity.Service{}) }},
		{"account", func() ([]*usecases.Descriptor, error) { return identityusecases.AccountUseCases(&identity.Service{}) }},
		{"invitation tokens", func() ([]*usecases.Descriptor, error) {
			return identityusecases.InvitationTokenUseCases(&identity.Service{})
		}},
		{"intake", (&intake.Service{}).UseCases},
		{"list views", func() ([]*usecases.Descriptor, error) {
			return (&listviews.Service{}).UseCases(&listprefs.Service{}, nil)
		}},
		{"workspace lifecycle", func() ([]*usecases.Descriptor, error) {
			return managementinput.WorkspaceLifecycleUseCases(&identity.Service{})
		}},
		{"managed workspaces", func() ([]*usecases.Descriptor, error) {
			return managementinput.ManagedWorkspaceUseCases(&identity.Service{})
		}},
		{"managed connections", func() ([]*usecases.Descriptor, error) {
			return managementinput.ManagedConnectionUseCases(&workspaceemail.Service{})
		}},
		{"notifications", func() ([]*usecases.Descriptor, error) {
			return notifications.UseCases(&identity.Service{})
		}},
		{"portability", portability.NewService(nil, config.SQLite, &identity.Service{}, 1, 1, nil).UseCases},
		{"scheduling", (&scheduling.Service{}).UseCases},
		{"bookings", schedulingclients.NewService(nil, &identity.Service{}, schedulingcatalog.NewService(nil, &identity.Service{})).UseCases},
		{"transactions", (&transactions.Service{}).AssistantUseCases},
		{"webhooks", (&webhooks.Service{}).UseCases},
		{"workspace AI", (&workspaceai.Service{}).UseCases},
		{"workspace settings", workspacesettings.NewService(&identity.Service{}, &engagement.Service{}, &schedulingclients.Service{}).UseCases},
		{"workspace email", (&workspaceemail.Service{}).UseCases},
	}
	var descriptors []*usecases.Descriptor
	for _, group := range groups {
		loaded, err := group.load()
		if err != nil {
			t.Fatalf("%s: %v", group.name, err)
		}
		descriptors = append(descriptors, loaded...)
	}
	return descriptors
}

func loadRegistry(t *testing.T) *usecases.Registry {
	t.Helper()
	registry := usecases.NewRegistry()
	for _, descriptor := range loadDescriptors(t) {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %q: %v", descriptor.ID, err)
		}
	}
	return registry
}

func legacyRouter(t *testing.T) *httpapi.Router {
	t.Helper()
	router := httpapi.NewRouter(httpapi.Core{
		Identity: &identity.Service{},
		Config:   config.HTTP{RequestsPerMinute: 100, AuthRequestsPerMin: 20, MaxConcurrent: 10, RequestTimeout: time.Second},
	})
	registers := []func() error{
		func() error { return httpcore.Register(router, nil, nil, nil, nil, nil) },
		func() error { return httpfiles.Register(router, &appfiles.Service{}) },
		func() error {
			return httpclients.Register(router, httpclients.Services{
				Clients: &appclients.Service{}, Engagement: &engagement.Service{}, Intake: &intake.Service{},
			})
		},
		func() error {
			return httpcatalog.Register(router, &httpcatalog.Services{
				Catalog: &appcatalog.Service{}, Scheduling: &schedulingcatalog.Service{},
				ScheduleList: httpcatalog.ScheduleListFunc(func(context.Context, identity.Principal, identity.WorkspaceID, schedulingcatalog.ResourceID) ([]httpcatalog.ScheduleBooking, string, error) {
					return nil, "UTC", nil
				}),
			})
		},
		func() error { return httpcatalogclients.Register(router, &schedulingclients.Service{}) },
		func() error { return httptransactions.Register(router, &transactions.Service{}) },
	}
	for _, register := range registers {
		if err := register(); err != nil {
			t.Fatal(err)
		}
	}
	return router
}

// TestRegistryRoutesAndMCPIdentifiersAreUnique ensures no descriptor registers
// the same HTTP method/path or exposes the same MCP tool identifier twice.
func TestRegistryRoutesAndMCPIdentifiersAreUnique(t *testing.T) {
	registry := loadRegistry(t)
	routes := map[string]string{}
	for _, descriptor := range registry.All() {
		for _, binding := range descriptor.Routes() {
			key := fmt.Sprintf("%s %s %s", binding.Surface, strings.ToUpper(binding.Method), binding.Path)
			if existing, ok := routes[key]; ok {
				t.Fatalf("duplicate %s route for %q and %q", key, existing, descriptor.ID)
			}
			routes[key] = descriptor.ID
		}
	}
	mcpTools := map[string]string{}
	for _, descriptor := range registry.ForSurface(usecases.SurfaceMCP) {
		if existing, ok := mcpTools[descriptor.ID]; ok {
			t.Fatalf("duplicate MCP identifier %q for %q and %q", descriptor.ID, existing, descriptor.ID)
		}
		mcpTools[descriptor.ID] = descriptor.ID
	}
}

// TestLegacyPublicAPIHasNoOverlapWithRegistryRoutes mounts every registry API
// route on top of the legacy modules. MountUseCaseAPIRoutes rejects any legacy
// method+path still registered for a path now owned by a descriptor.
func TestLegacyPublicAPIHasNoOverlapWithRegistryRoutes(t *testing.T) {
	registry := loadRegistry(t)
	kernel, err := usecases.NewKernel(registry, allowAll{})
	if err != nil {
		t.Fatal(err)
	}
	if err := httpapi.MountUseCaseAPIRoutes(legacyRouter(t), registry, kernel, usecases.Exposure{}); err != nil {
		t.Fatalf("legacy and registry public API routes overlap: %v", err)
	}
}

// TestFileTransferRoutesAreRegistryOwned records multipart/binary file
// transport now owned by registry descriptors. The legacy files module
// excludes createFile, getFileContent, and uploadFileContent, so mounting
// each descriptor over the legacy router must not collide.
func TestFileTransferRoutesAreRegistryOwned(t *testing.T) {
	owned := []struct {
		name, descriptorID, method, path string
	}{
		{"multipart file create", "files_create_v1", http.MethodPost, "/api/v1/workspaces/{workspaceId}/files"},
		{"binary file download", "files_content_download_v1", http.MethodGet, "/api/v1/workspaces/{workspaceId}/files/{fileId}/content"},
		{"binary file upload", "files_upload_content_v1", http.MethodPut, "/api/v1/workspaces/{workspaceId}/files/{fileId}/content"},
	}
	full := loadRegistry(t)
	for _, tc := range owned {
		t.Run(tc.name, func(t *testing.T) {
			descriptor, ok := full.Get(tc.descriptorID)
			if !ok {
				t.Fatalf("registry descriptor %q not found", tc.descriptorID)
			}
			found := false
			for _, binding := range descriptor.Routes() {
				if binding.Surface == usecases.SurfaceAPI && strings.ToUpper(binding.Method) == tc.method && binding.Path == tc.path {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("descriptor %q has no API route %s %s", tc.descriptorID, tc.method, tc.path)
			}
			registry := usecases.NewRegistry()
			if err := registry.Register(descriptor); err != nil {
				t.Fatal(err)
			}
			kernel, err := usecases.NewKernel(registry, allowAll{})
			if err != nil {
				t.Fatal(err)
			}
			if err := httpapi.MountUseCaseAPIRoutes(legacyRouter(t), registry, kernel, usecases.Exposure{}); err != nil {
				t.Fatalf("registry route %s %s collides with legacy handler: %v", tc.method, tc.path, err)
			}
		})
	}
}

// TestRootComposedMCPIdentifiersAreUnique checks the composed server tool
// catalog so legacy MCP tools and registry-backed tools never expose the same
// identifier twice.
func TestRootComposedMCPIdentifiersAreUnique(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.Storage.LocalPath = t.TempDir()
	app, err := bootstrap.New(ctx, cfg.Config, root.Plan(cfg))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	owner, err := app.Identity.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "parity@example.com", Password: "long-enough-password", WorkspaceName: "Parity",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := app.Identity.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	token, err := app.Identity.CreateAPIToken(ctx, actor, "parity", []identity.Permission{identity.ResourcesRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Handler)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "parity", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: parityTransport{token: token.Secret}},
		DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	seen := map[string]int{}
	cursor := ""
	for {
		page, err := session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range page.Tools {
			seen[tool.Name]++
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(seen) == 0 {
		t.Fatal("composed MCP server exposed no tools")
	}
	for name, count := range seen {
		if count != 1 {
			t.Fatalf("MCP identifier %q registered %d times, want once", name, count)
		}
	}
}

type parityTransport struct{ token string }

func (transport parityTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+transport.token)
	return http.DefaultTransport.RoundTrip(clone)
}
