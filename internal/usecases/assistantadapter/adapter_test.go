package assistantadapter_test

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/assistantadapter"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type allowAll struct{}

func (allowAll) PlanResourceAccess(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, _ identity.Permission) (identity.ResourceAccessPlan, error) {
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

func TestAssistantAdapterExposesSafeDomainToolsOnceAndSkipsUnsupportedWrites(t *testing.T) {
	registry := usecases.NewRegistry()
	groups := []func() ([]*usecases.Descriptor, error){
		(&catalog.Service{}).UseCases,
		(&scheduling.Service{}).UseCases,
		(&webhooks.Service{}).UseCases,
	}
	for _, load := range groups {
		descriptors, err := load()
		if err != nil {
			t.Fatal(err)
		}
		for _, descriptor := range descriptors {
			if err := registry.Register(descriptor); err != nil {
				t.Fatalf("duplicate or invalid descriptor %q: %v", descriptor.ID, err)
			}
		}
	}
	unsupported, err := usecases.Define[struct{}, string](usecases.Meta{
		ID: "records_bulk_update", Version: "v1", Title: "Update records in bulk", Description: "Unsupported batch write.",
		Permissions: []identity.Permission{"clients:update"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAssistantDelegation},
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
	}, func(context.Context, usecases.Execution, struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(unsupported); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, allowAll{})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := assistantadapter.New(registry, kernel, usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	byName := map[string]workspacetools.Tool{}
	for _, tool := range adapter.Tools() {
		if seen[tool.Name] {
			t.Fatalf("duplicate assistant tool %q", tool.Name)
		}
		seen[tool.Name] = true
		if !tool.ReadOnly() && !tool.Writable() {
			t.Fatalf("assistant tool %q is neither read-only nor a supported approval-gated write", tool.Name)
		}
		if tool.Writable() && tool.Propose == nil {
			t.Fatalf("writable assistant tool %q has no proposal", tool.Name)
		}
		byName[tool.Name] = tool
	}
	for _, id := range []string{
		"catalog_list", "catalog_create", "catalog_delete",
		"scheduling_resources_list", "scheduling_resource_create",
		"webhooks_list", "webhook_delete", "webhook_deliveries_list",
	} {
		if !seen[id] {
			t.Fatalf("missing assistant tool %q", id)
		}
	}
	for _, id := range []string{"webhook_create", "webhook_secret_rotate", "records_bulk_update"} {
		if seen[id] {
			t.Fatalf("unsafe or unsupported tool %q was exposed to the assistant", id)
		}
	}
	if got := byName["catalog_delete"].Classify(); got.Class != workspacetools.ActionClassHighRisk || got.Category != workspacetools.ActionCategoryDestructive {
		t.Fatalf("catalog_delete classification = %+v", got)
	}
}

func TestAssistantAdapterToolCarriesAllDescriptorPermissions(t *testing.T) {
	registry := usecases.NewRegistry()
	descriptor, err := usecases.Define[struct{}, string](usecases.Meta{
		ID: "multi_permission_read", Version: "v1", Title: "Multi permission read", Description: "Requires two permissions.",
		Permissions: []identity.Permission{"clients:read", "clients:update"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAssistantDelegation},
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
	}, func(context.Context, usecases.Execution, struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, allowAll{})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := assistantadapter.New(registry, kernel, usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	tools := adapter.Tools()
	if len(tools) != 1 {
		t.Fatalf("tools = %d, want 1", len(tools))
	}
	got := tools[0].RequiredPermissions()
	want := []identity.Permission{"clients:read", "clients:update"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("RequiredPermissions = %v, want %v", got, want)
	}
	if tools[0].Permission != want[0] {
		t.Fatalf("Permission = %q, want primary %q", tools[0].Permission, want[0])
	}
}

func TestAssistantAdapterConvertsDescriptorAndRoutesExecution(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Name string `json:"name"`
	}
	descriptor, err := usecases.Define[input, string](usecases.Meta{
		ID: "records_update", Version: "v1", Title: "Update record", Description: "Update a record.",
		Permissions: []identity.Permission{"clients:update"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAssistantDelegation},
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		AuditAction: "records.record.updated", Recovery: "restore prior field value",
	}, func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[string], error) {
		return usecases.Reply[string]{Data: in.Name, Summary: "Updated", Reference: &usecases.Reference{Type: "record", ID: "42"}}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		in := value.(input)
		return workspacetools.Proposal{TargetType: "record", TargetKey: 42, TargetSummary: in.Name, Consequences: "Changes name"}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, allowAll{})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := assistantadapter.New(registry, kernel, usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	tools := adapter.Tools()
	if len(tools) != 1 || tools[0].Name != descriptor.ID || !tools[0].Writable() {
		t.Fatalf("unexpected tools: %#v", tools)
	}
	actor := identity.Principal{UserID: 7, WorkspaceID: 3, Role: identity.Admin}
	proposal, err := tools[0].Propose(context.Background(), actor, 3, json.RawMessage(`{"name":"Ada"}`))
	if err != nil || proposal.TargetKey != 42 {
		t.Fatalf("unexpected proposal: %#v %v", proposal, err)
	}
	result, err := tools[0].Execute(context.Background(), actor, 3, json.RawMessage(`{"name":"Ada"}`))
	if err != nil || result.Output != "Ada" || result.TargetType != "record" || result.TargetKey != 42 {
		t.Fatalf("unexpected result: %#v %v", result, err)
	}
}

func TestAssistantAdapterExposesBatchWithExactProposalOnce(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Name string `json:"name"`
	}
	meta := usecases.Meta{
		ID: "records_update", Version: "v1", Title: "Update record", Description: "Update a record.",
		Permissions: []identity.Permission{"clients:update"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAssistantDelegation},
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceAssistant},
	}
	parent, err := usecases.Define(meta, func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[string], error) {
		return usecases.Reply[string]{Data: in.Name, Summary: "Updated"}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		in := value.(input)
		return workspacetools.Proposal{TargetType: "record", TargetSummary: "record " + in.Name, Consequences: "Changes " + in.Name, PreconditionHash: "name:" + in.Name}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	batch, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{})
	if err != nil {
		t.Fatal(err)
	}
	unsupportedMeta := meta
	unsupportedMeta.ID = "records_delete"
	unsupported, err := usecases.Define(unsupportedMeta, func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[string], error) {
		return usecases.Reply[string]{Data: in.Name}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	unsupportedBatch, err := usecases.DefineBatchAction(unsupported, usecases.BatchActionSpec{})
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range []*usecases.Descriptor{parent, batch, unsupported, unsupportedBatch} {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, allowAll{})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := assistantadapter.New(registry, kernel, usecases.Exposure{})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	var batchTool *workspacetools.Tool
	tools := adapter.Tools()
	for i := range tools {
		counts[tools[i].Name]++
		if tools[i].Name == batch.ID {
			batchTool = &tools[i]
		}
	}
	if counts[batch.ID] != 1 || counts[parent.ID] != 1 {
		t.Fatalf("tool counts = %v", counts)
	}
	if counts[unsupportedBatch.ID] != 0 || counts[unsupported.ID] != 0 {
		t.Fatalf("unsupported writable tools were exposed: %v", counts)
	}
	if batchTool == nil || !batchTool.Writable() || batchTool.Propose == nil {
		t.Fatalf("batch tool = %#v", batchTool)
	}
	actor := identity.Principal{UserID: 7, WorkspaceID: 3, Role: identity.Admin}
	proposal, err := batchTool.Propose(context.Background(), actor, 3, json.RawMessage(`{"items":[{"name":"a"},{"name":"b"}]}`))
	if err != nil || proposal.TargetSummary != "record a; record b" || proposal.PreconditionHash == "" {
		t.Fatalf("batch proposal = %#v %v", proposal, err)
	}
}
