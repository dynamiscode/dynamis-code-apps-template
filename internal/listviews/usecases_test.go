package listviews

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func listViewUseCaseKernel(t *testing.T, service *Service) (*usecases.Registry, *usecases.Kernel) {
	t.Helper()
	preferences := listprefs.NewService(service.db, service.driver, service.auth)
	registry := usecases.NewRegistry()
	descriptors, err := service.UseCases(preferences, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
		if !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s must be assistant-visible", descriptor.ID)
		}
	}
	kernel, err := usecases.NewKernel(registry, service.auth)
	if err != nil {
		t.Fatal(err)
	}
	return registry, kernel
}

func listViewExecute(t *testing.T, kernel *usecases.Kernel, actor identity.Principal, workspace identity.WorkspaceID, id string, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: raw, RequestID: "req-listviews",
	})
}

func TestListViewUseCasesCRUDColumnsDefaultAndApply(t *testing.T) {
	ctx := context.Background()
	service, actor, workspace := newTestService(t)
	owner, err := service.auth.Authorize(ctx, actor.UserID, workspace, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	registry, kernel := listViewUseCaseKernel(t, service)
	if len(registry.All()) != 7 {
		t.Fatalf("registered use cases = %d, want 7", len(registry.All()))
	}
	for _, descriptor := range registry.All() {
		if descriptor.Writable() && descriptor.Propose() == nil {
			t.Fatalf("write use case %q has no proposal", descriptor.ID)
		}
	}
	createDescriptor, _ := registry.Get("list_view_create")
	if createDescriptor.Risk != usecases.RiskWrite || createDescriptor.Permissions[0] != identity.WorkspaceUpdate {
		t.Fatalf("create descriptor = %#v", createDescriptor)
	}

	created, err := listViewExecute(t, kernel, owner, workspace, "list_view_create", map[string]any{
		"listKey": ListMembers, "name": "Big deals", "query": "role=admin&q=ignored&sort=email",
	})
	if err != nil {
		t.Fatal(err)
	}
	var list listViewsView
	raw, _ := json.Marshal(created.Data)
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Views) != 1 || list.Views[0].Name != "Big deals" || list.Views[0].Query != "role=admin" || created.Reference == nil || created.Reference.Type != "list_view" {
		t.Fatalf("created list = %+v ref=%#v", list, created.Reference)
	}
	viewID := list.Views[0].ID
	if created.Reference.ID == "" {
		t.Fatal("create reference id is empty")
	}

	listed, err := listViewExecute(t, kernel, owner, workspace, "list_views_list", map[string]any{"listKey": ListMembers})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(listed.Data)
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Views) != 1 || !list.CanShare || len(list.Visible) == 0 || len(list.Order) != 0 {
		t.Fatalf("listed views = %+v", list)
	}

	applied, err := listViewExecute(t, kernel, owner, workspace, "list_view_apply", map[string]any{"listKey": ListMembers, "viewId": viewID})
	if err != nil {
		t.Fatal(err)
	}
	var state savedViewStateView
	raw, _ = json.Marshal(applied.Data)
	if err := json.Unmarshal(raw, &state); err != nil || state.ID != viewID || state.Name != "Big deals" || state.Query != "role=admin" {
		t.Fatalf("applied state = %+v err=%v", state, err)
	}

	updated, err := listViewExecute(t, kernel, owner, workspace, "list_view_update", map[string]any{
		"listKey": ListMembers, "viewId": viewID, "name": "Renamed", "query": "role=viewer&page=2",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(updated.Data)
	if err := json.Unmarshal(raw, &list); err != nil || len(list.Views) != 1 || list.Views[0].Name != "Renamed" || list.Views[0].Query != "role=viewer" {
		t.Fatalf("updated list = %+v err=%v", list, err)
	}

	columns, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": ListMembers, "visible": map[string]bool{"id": true}, "order": []string{"role", "email", "id", "created_at"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var columnView listViewColumnsView
	raw, _ = json.Marshal(columns.Data)
	if err := json.Unmarshal(raw, &columnView); err != nil || !columnView.Visible["id"] || !columnView.Visible["role"] || len(columnView.Order) != 4 || columnView.Order[0] != "role" {
		t.Fatalf("column view = %+v err=%v", columnView, err)
	}
	if _, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": ListMembers, "visible": map[string]bool{"unknown": true},
	}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("unknown column error = %v", err)
	}

	resetInput, err := json.Marshal(map[string]any{
		"listKey": ListMembers, "visible": map[string]bool{}, "order": []string{}, "reset": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	resetRequest := usecases.Request{
		UseCase: "list_view_columns_set", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: owner, WorkspaceID: workspace,
		Input: resetInput, RequestID: "req-listviews",
	}
	proposed, err := kernel.Propose(ctx, resetRequest)
	if err != nil {
		t.Fatal(err)
	}
	resetProposal, ok := proposed.(workspacetools.Proposal)
	if !ok {
		t.Fatalf("proposal = %T, want workspacetools.Proposal", proposed)
	}
	var proposalArgs struct {
		Reset bool `json:"reset"`
	}
	if err := json.Unmarshal(resetProposal.Arguments, &proposalArgs); err != nil || !proposalArgs.Reset {
		t.Fatalf("proposal arguments = %s (%v), want reset true", resetProposal.Arguments, err)
	}
	if !strings.Contains(resetProposal.TargetSummary, "Reset") || !strings.Contains(resetProposal.Consequences, "default") {
		t.Fatalf("reset proposal summary/consequences = %q / %q", resetProposal.TargetSummary, resetProposal.Consequences)
	}
	resetRequest.Input = resetProposal.Arguments
	executed, err := kernel.Execute(ctx, resetRequest)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(executed.Data)
	columnView = listViewColumnsView{}
	if err := json.Unmarshal(raw, &columnView); err != nil || len(columnView.Order) != 0 || columnView.Visible["id"] {
		t.Fatalf("proposal reset columns = %+v, %v", columnView, err)
	}

	defaulted, err := listViewExecute(t, kernel, owner, workspace, "list_view_default_set", map[string]any{"listKey": ListMembers, "viewId": viewID})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(defaulted.Data)
	if err := json.Unmarshal(raw, &list); err != nil || list.DefaultViewID != viewID {
		t.Fatalf("default list = %+v err=%v", list, err)
	}
	cleared, err := listViewExecute(t, kernel, owner, workspace, "list_view_default_set", map[string]any{"listKey": ListMembers})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(cleared.Data)
	if err := json.Unmarshal(raw, &list); err != nil || list.DefaultViewID != 0 {
		t.Fatalf("cleared default list = %+v err=%v", list, err)
	}

	proposal, err := kernel.Propose(ctx, usecases.Request{
		UseCase: "list_view_default_set", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: owner, WorkspaceID: workspace,
		Input: json.RawMessage(`{"listKey":"members","viewId":` + jsonNumber(viewID) + `}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	proposalJSON, _ := json.Marshal(proposal)
	for _, field := range []string{"PreconditionHash", "PreconditionSummary", "Consequences", "Arguments"} {
		if !strings.Contains(string(proposalJSON), field) {
			t.Fatalf("default proposal missing %s: %s", field, proposalJSON)
		}
	}

	deleted, err := listViewExecute(t, kernel, owner, workspace, "list_view_delete", map[string]any{"listKey": ListMembers, "viewId": viewID})
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Reference == nil || deleted.Reference.Type != "list_view" {
		t.Fatalf("delete reference = %#v", deleted.Reference)
	}
	final, err := listViewExecute(t, kernel, owner, workspace, "list_views_list", map[string]any{"listKey": ListMembers})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(final.Data)
	if err := json.Unmarshal(raw, &list); err != nil || len(list.Views) != 0 {
		t.Fatalf("final list = %+v err=%v", list, err)
	}

	readOnly, err := service.auth.CreateAPIToken(ctx, owner, "viewer", []identity.Permission{"resources:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	readOnlyPrincipal, err := service.auth.AuthenticateAPIToken(ctx, readOnly.Secret, "resources:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := listViewExecute(t, kernel, readOnlyPrincipal, workspace, "list_view_create", map[string]any{
		"listKey": ListMembers, "name": "Denied",
	}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("read-only create error = %v", err)
	}
}

func jsonNumber(value int64) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}
