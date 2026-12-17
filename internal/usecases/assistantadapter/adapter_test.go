package assistantadapter_test

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/assistantadapter"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type allowAll struct{}

func (allowAll) PlanResourceAccess(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, _ identity.Permission) (identity.ResourceAccessPlan, error) {
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

func TestAssistantAdapterConvertsDescriptorAndRoutesExecution(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Name string `json:"name"`
	}
	descriptor, err := usecases.Define[input, string](usecases.Meta{
		ID: "records_update_v1", Title: "Update record", Description: "Update a record.",
		Permissions: []identity.Permission{"records:write"}, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAssistantDelegation},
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
