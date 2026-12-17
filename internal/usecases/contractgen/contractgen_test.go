package contractgen_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/contractgen"
)

type clientsListInput struct {
	Query string `json:"query,omitempty"`
}

type clientsListOutput struct {
	Items []string `json:"items"`
}

type clientsUpdateInput struct {
	DisplayName string `json:"displayName"`
}

type clientsUpdateOutput struct {
	ClientID    string `json:"clientId"`
	DisplayName string `json:"displayName"`
}

type clientsLookupInput struct {
	IDs []string `json:"ids"`
}

type clientsLookupOutput struct {
	Found int `json:"found"`
}

type reportInput struct{}

type reportOutput struct {
	Rows int `json:"rows"`
}

func fixtureDescriptors(t *testing.T) []*usecases.Descriptor {
	t.Helper()
	allSurfaces := usecases.AllSurfaces()

	list, err := usecases.Define[clientsListInput, clientsListOutput](usecases.Meta{
		ID: "clients_list_v1", Version: "v1", Title: "List clients", Description: "List authorized workspace clients.",
		Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: allSurfaces, DefaultSurfaces: allSurfaces,
	}, func(_ context.Context, _ usecases.Execution, _ clientsListInput) (usecases.Reply[clientsListOutput], error) {
		return usecases.Reply[clientsListOutput]{Data: clientsListOutput{Items: []string{}}}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: "GET", Path: "/api/v1/workspaces/{workspaceId}/clients"}),
		usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfacePrivateUI, Method: "GET", Path: "/_internal/ui/v1/workspaces/{workspaceId}/clients"}),
	)
	if err != nil {
		t.Fatal(err)
	}

	update, err := usecases.Define[clientsUpdateInput, clientsUpdateOutput](usecases.Meta{
		ID: "clients_update_v1", Version: "v1", Title: "Update client", Description: "Update one authorized workspace client.",
		Permissions: []identity.Permission{"clients:update"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.HighRiskAction(usecases.ActionCategoryFinancial),
		AuditAction: "client.update", Recovery: "Restore the prior client fields.",
		Idempotent: true, RequiresKey: true, NonDelegable: true,
		SupportedSurfaces: allSurfaces, DefaultSurfaces: allSurfaces,
	}, func(_ context.Context, _ usecases.Execution, input clientsUpdateInput) (usecases.Reply[clientsUpdateOutput], error) {
		return usecases.Reply[clientsUpdateOutput]{Data: clientsUpdateOutput{ClientID: "c1", DisplayName: input.DisplayName}}, nil
	},
		usecases.WithPropose(func(_ context.Context, _ usecases.Execution, _ any) (any, error) {
			return map[string]string{"target": "client"}, nil
		}),
		usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: "PATCH", Path: "/api/v1/workspaces/{workspaceId}/clients/{clientId}"}),
		usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfacePrivateUI, Method: "PATCH", Path: "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}"}),
	)
	if err != nil {
		t.Fatal(err)
	}

	bulk, err := usecases.DefineBatch[clientsUpdateInput, clientsUpdateOutput](usecases.Meta{
		ID: "clients_bulk_archive_v1", Version: "v1", Title: "Archive clients in bulk",
		Description: "Archive up to 100 authorized workspace clients in one bounded batch.",
		Permissions: []identity.Permission{"clients:update"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		AuditAction: "client.bulk_archive", Idempotent: true,
		Batch:             &usecases.BatchSpec{Action: "clients_update_v1", MaxItems: 100, Mode: usecases.BatchModePartial, Deduplicate: true},
		SupportedSurfaces: allSurfaces, DefaultSurfaces: allSurfaces,
	}, func(_ context.Context, _ usecases.Execution, _ usecases.BatchInput[clientsUpdateInput]) (usecases.BatchReply[clientsUpdateOutput], error) {
		return usecases.BatchReply[clientsUpdateOutput]{Mode: usecases.BatchModePartial}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: "POST", Path: "/api/v1/workspaces/{workspaceId}/clients/bulk-archive"}),
		usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfacePrivateUI, Method: "POST", Path: "/_internal/ui/v1/workspaces/{workspaceId}/clients/bulk-archive"}),
	)
	if err != nil {
		t.Fatal(err)
	}

	lookup, err := usecases.Define[clientsLookupInput, clientsLookupOutput](usecases.Meta{
		ID: "mcp_only_lookup_v1", Version: "v1", Title: "Look up clients", Description: "Look up client IDs through MCP.",
		Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceMCP},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceMCP},
	}, func(_ context.Context, _ usecases.Execution, _ clientsLookupInput) (usecases.Reply[clientsLookupOutput], error) {
		return usecases.Reply[clientsLookupOutput]{Data: clientsLookupOutput{Found: 0}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	note, err := usecases.DefineRaw(usecases.Meta{
		ID: "assistant_note_v1", Version: "v1", Title: "Append client note",
		Description:    "Append one note to an authorized workspace client.",
		Permissions:    []identity.Permission{"clients:update", "audit:read"},
		PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk:           usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		AuditAction: "client.note", Recovery: "Delete the appended note.",
		ExceptionCandidate: true, NonDelegable: true,
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
	}, json.RawMessage(`{
		"type": "object",
		"properties": {
			"clientId": {"type": "string"},
			"note": {"type": "string"}
		},
		"required": ["clientId", "note"],
		"additionalProperties": false
	}`), nil, func(_ context.Context, _ usecases.Execution, _ json.RawMessage) (usecases.Response, error) {
		return usecases.Response{Summary: "Appended note."}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, _ any) (any, error) {
		return map[string]string{"target": "client"}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}

	report, err := usecases.Define[reportInput, reportOutput](usecases.Meta{
		ID: "api_only_report_v1", Version: "v1", Title: "Workspace report", Description: "Read workspace totals through the public API only by default.",
		Permissions: []identity.Permission{"workspace:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: allSurfaces,
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI},
	}, func(_ context.Context, _ usecases.Execution, _ reportInput) (usecases.Reply[reportOutput], error) {
		return usecases.Reply[reportOutput]{Data: reportOutput{Rows: 0}}, nil
	}, usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: "GET", Path: "/api/v1/workspaces/{workspaceId}/reports"}))
	if err != nil {
		t.Fatal(err)
	}

	return []*usecases.Descriptor{list, update, bulk, lookup, note, report}
}

func fixtureRegistry(t *testing.T, reverse bool) *usecases.Registry {
	t.Helper()
	descriptors := fixtureDescriptors(t)
	if reverse {
		for i, j := 0, len(descriptors)-1; i < j; i, j = i+1, j-1 {
			descriptors[i], descriptors[j] = descriptors[j], descriptors[i]
		}
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	return registry
}

func TestGeneratedContractsMatchSnapshots(t *testing.T) {
	registry := fixtureRegistry(t, false)
	artifacts, err := contractgen.GenerateArtifacts(registry, usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("UPDATE_CONTRACT_SNAPSHOTS") == "1" {
		for _, file := range artifacts.Files() {
			path := filepath.Join("testdata", file.Name)
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, file.Content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, file := range artifacts.Files() {
		want, err := os.ReadFile(filepath.Join("testdata", file.Name))
		if errors.Is(err, os.ErrNotExist) {
			t.Fatalf("snapshot %s is missing; run UPDATE_CONTRACT_SNAPSHOTS=1 go test ./internal/usecases/contractgen -run TestGeneratedContractsMatchSnapshots", file.Name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if string(want) != string(file.Content) {
			t.Errorf("%s drifted from generated contract\n%s", file.Name, firstDifference(string(want), string(file.Content)))
		}
	}
}

func TestGenerationIsDeterministicAcrossRegistrationOrder(t *testing.T) {
	inOrder, err := contractgen.GenerateArtifacts(fixtureRegistry(t, false), usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := contractgen.GenerateArtifacts(fixtureRegistry(t, false), usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	reversed, err := contractgen.GenerateArtifacts(fixtureRegistry(t, true), usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	for index, file := range inOrder.Files() {
		if string(file.Content) != string(second.Files()[index].Content) {
			t.Fatalf("%s changed between identical generations", file.Name)
		}
		if string(file.Content) != string(reversed.Files()[index].Content) {
			t.Fatalf("%s changed when descriptors registered in reverse order", file.Name)
		}
	}
}

func TestGenerationFiltersByExposureAndSurfacePolicy(t *testing.T) {
	registry := fixtureRegistry(t, false)
	exposure := usecases.Exposure{
		DisabledUseCases: []string{"clients_bulk_archive_v1"},
		UseCases: map[string]usecases.ExposureRule{
			"clients_update_v1": {Deny: []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant}},
		},
	}
	contracts, err := contractgen.Generate(registry, exposure)
	if err != nil {
		t.Fatal(err)
	}
	if hasRoute(contracts.PublicAPI.Routes, "clients_bulk_archive_v1") || !hasRoute(contracts.PublicAPI.Routes, "clients_update_v1") {
		t.Fatalf("unexpected public API exposure: %#v", contracts.PublicAPI.Routes)
	}
	if hasRoute(contracts.PrivateUI.Routes, "clients_bulk_archive_v1") || !hasRoute(contracts.PrivateUI.Routes, "clients_update_v1") {
		t.Fatalf("unexpected private UI exposure: %#v", contracts.PrivateUI.Routes)
	}
	if hasMCPTool(contracts.MCP.Tools, "clients_update_v1") || hasMCPTool(contracts.MCP.Tools, "clients_bulk_archive_v1") || !hasMCPTool(contracts.MCP.Tools, "clients_list_v1") {
		t.Fatalf("unexpected MCP exposure: %#v", contracts.MCP.Tools)
	}
	if hasAssistantTool(contracts.Assistant.Tools, "clients_update_v1") || hasAssistantTool(contracts.Assistant.Tools, "clients_bulk_archive_v1") || !hasAssistantTool(contracts.Assistant.Tools, "assistant_note_v1") {
		t.Fatalf("unexpected assistant exposure: %#v", contracts.Assistant.Tools)
	}

	allowExposure := usecases.Exposure{UseCases: map[string]usecases.ExposureRule{
		"api_only_report_v1": {Allow: []usecases.Surface{usecases.SurfaceMCP}},
	}}
	allowed, err := contractgen.Generate(registry, allowExposure)
	if err != nil {
		t.Fatal(err)
	}
	if !hasMCPTool(allowed.MCP.Tools, "api_only_report_v1") {
		t.Fatal("exposure allow should add supported MCP surface")
	}
	if hasRoute(allowed.PrivateUI.Routes, "api_only_report_v1") {
		t.Fatal("exposure allow for MCP must not expose private UI")
	}
}

func TestValidationAcceptsFixtureRegistry(t *testing.T) {
	if err := contractgen.ValidateSurfaceMetadata(fixtureRegistry(t, false), usecases.Exposure{}); err != nil {
		t.Fatal(err)
	}
}

func TestValidationRejectsSurfaceMetadataViolations(t *testing.T) {
	baseMeta := func(id string, surfaces []usecases.Surface, kinds []usecases.PrincipalKind) usecases.Meta {
		return usecases.Meta{
			ID: id, Title: "Invalid contract", Description: "Exercises surface validation.",
			Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: kinds,
			Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
			SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
		}
	}
	define := func(t *testing.T, meta usecases.Meta, options ...usecases.Option) *usecases.Descriptor {
		t.Helper()
		descriptor, err := usecases.Define[struct{}, struct{}](meta, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[struct{}], error) {
			return usecases.Reply[struct{}]{}, nil
		}, options...)
		if err != nil {
			t.Fatal(err)
		}
		return descriptor
	}
	register := func(t *testing.T, descriptor *usecases.Descriptor) *usecases.Registry {
		t.Helper()
		registry := fixtureRegistry(t, false)
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
		return registry
	}

	cases := []struct {
		name string
		run  func(t *testing.T) (*usecases.Registry, usecases.Exposure)
		want string
	}{
		{
			name: "route prefix must match surface",
			run: func(t *testing.T) (*usecases.Registry, usecases.Exposure) {
				descriptor := define(t, baseMeta("bad_prefix_v1", []usecases.Surface{usecases.SurfaceAPI}, usecases.UserPrincipalKinds()),
					usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: "GET", Path: "/_internal/ui/v1/wrong"}))
				return register(t, descriptor), usecases.Exposure{}
			},
			want: "must use prefix",
		},
		{
			name: "route must target HTTP surface",
			run: func(t *testing.T) (*usecases.Registry, usecases.Exposure) {
				descriptor := define(t, baseMeta("bad_surface_route_v1", []usecases.Surface{usecases.SurfaceMCP}, usecases.UserPrincipalKinds()),
					usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceMCP, Method: "GET", Path: "/mcp/wrong"}))
				return register(t, descriptor), usecases.Exposure{}
			},
			want: "non-HTTP surface",
		},
		{
			name: "route needs a principal kind its surface authenticates",
			run: func(t *testing.T) (*usecases.Registry, usecases.Exposure) {
				descriptor := define(t, baseMeta("bad_api_principal_v1", []usecases.Surface{usecases.SurfaceAPI}, []usecases.PrincipalKind{usecases.PrincipalUser}),
					usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: "GET", Path: "/api/v1/bad"}))
				return register(t, descriptor), usecases.Exposure{}
			},
			want: "does not allow a principal kind",
		},
		{
			name: "exposed surface needs supported principal kind",
			run: func(t *testing.T) (*usecases.Registry, usecases.Exposure) {
				descriptor := define(t, baseMeta("bad_assistant_principal_v1", []usecases.Surface{usecases.SurfaceAssistant}, []usecases.PrincipalKind{usecases.PrincipalUser}))
				return register(t, descriptor), usecases.Exposure{}
			},
			want: "does not allow a principal kind",
		},
		{
			name: "exposure references unknown use case",
			run: func(t *testing.T) (*usecases.Registry, usecases.Exposure) {
				return fixtureRegistry(t, false), usecases.Exposure{DisabledUseCases: []string{"missing_v1"}}
			},
			want: "unknown use case",
		},
		{
			name: "batch target must exist",
			run: func(t *testing.T) (*usecases.Registry, usecases.Exposure) {
				meta := baseMeta("bad_batch_v1", []usecases.Surface{usecases.SurfaceAssistant}, usecases.UserPrincipalKinds())
				meta.Risk = usecases.RiskWrite
				meta.Classification = usecases.OrdinaryAction()
				meta.Batch = &usecases.BatchSpec{Action: "missing_action_v1", MaxItems: 10, Mode: usecases.BatchModePartial}
				descriptor, err := usecases.DefineBatch[struct{}, struct{}](meta, func(_ context.Context, _ usecases.Execution, _ usecases.BatchInput[struct{}]) (usecases.BatchReply[struct{}], error) {
					return usecases.BatchReply[struct{}]{}, nil
				})
				if err != nil {
					t.Fatal(err)
				}
				return register(t, descriptor), usecases.Exposure{}
			},
			want: "references unknown action",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry, exposure := tc.run(t)
			err := contractgen.ValidateSurfaceMetadata(registry, exposure)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestWriteArtifactsWritesStableFiles(t *testing.T) {
	registry := fixtureRegistry(t, false)
	dir := t.TempDir()
	if err := contractgen.WriteArtifacts(registry, usecases.Exposure{}, dir); err != nil {
		t.Fatal(err)
	}
	artifacts, err := contractgen.GenerateArtifacts(registry, usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range artifacts.Files() {
		raw, err := os.ReadFile(filepath.Join(dir, file.Name))
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != string(file.Content) {
			t.Fatalf("%s content differs from generated artifact", file.Name)
		}
	}
}

func hasRoute(routes []contractgen.RouteContract, id string) bool {
	for _, route := range routes {
		if route.UseCase == id {
			return true
		}
	}
	return false
}

func hasMCPTool(tools []contractgen.MCPToolDefinition, id string) bool {
	for _, tool := range tools {
		if tool.Name == id {
			return true
		}
	}
	return false
}

func hasAssistantTool(tools []contractgen.AssistantToolDefinition, id string) bool {
	for _, tool := range tools {
		if tool.Name == id {
			return true
		}
	}
	return false
}

func firstDifference(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	limit := len(wantLines)
	if len(gotLines) < limit {
		limit = len(gotLines)
	}
	for index := range limit {
		if wantLines[index] != gotLines[index] {
			return "line " + strconv.Itoa(index+1) + ":\n- " + wantLines[index] + "\n+ " + gotLines[index]
		}
	}
	if len(wantLines) != len(gotLines) {
		return "line count differs: snapshot " + strconv.Itoa(len(wantLines)) + ", generated " + strconv.Itoa(len(gotLines))
	}
	return "content differs"
}
