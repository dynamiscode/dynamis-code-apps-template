package listviews

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listcolumns"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type fakeClientFields struct {
	fields []clients.Field
	err    error
}

func (f fakeClientFields) ListFields(context.Context, identity.Principal, identity.WorkspaceID, clients.ListFieldsInput) ([]clients.Field, error) {
	return f.fields, f.err
}

func TestColumnDefaultsCoverNewListsAndReports(t *testing.T) {
	ctx := context.Background()
	service, actor, workspace := newTestService(t)
	fieldKey := clients.FieldID(42).String()
	defaults, err := service.ColumnDefaults(ctx, actor, workspace, ListClients, fakeClientFields{fields: []clients.Field{{ID: 42, Label: "Source"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !defaults["displayName"] || !defaults["email"] {
		t.Fatalf("clients defaults = %v", defaults)
	}
	if visible, ok := defaults[fieldKey]; !ok || visible {
		t.Fatalf("custom field default = %v, %v; want hidden", visible, ok)
	}
	for _, listKey := range []string{ListItems, "finance.accounts", "finance.account_movements", "settings.audit", "settings.webhook_deliveries", "ai.models", "ai.provider_privacy"} {
		got, err := service.ColumnDefaults(ctx, actor, workspace, listKey, nil)
		if err != nil || len(got) == 0 {
			t.Fatalf("%s defaults = %v, %v", listKey, got, err)
		}
		spec, _ := listcolumns.Resolve(listKey)
		if !got[spec.Columns[0].Key] {
			t.Fatalf("%s first fixed column %q not visible in %v", listKey, spec.Columns[0].Key, got)
		}
	}
	reportDefaults, err := service.ColumnDefaults(ctx, actor, workspace, "finance.reports.payments", nil)
	if err != nil || !reportDefaults["amount"] || !reportDefaults["sourceId"] {
		t.Fatalf("report defaults = %v, %v", reportDefaults, err)
	}
	if _, err := service.ColumnDefaults(ctx, actor, workspace, "finance.reports.missing", nil); err == nil {
		t.Fatal("unknown report defaults accepted")
	}
}

func TestColumnPreferencesWorkForDynamicClientsReportsAndReset(t *testing.T) {
	ctx := context.Background()
	service, actor, workspace := newTestService(t)
	owner, err := service.auth.Authorize(ctx, actor.UserID, workspace, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	fieldKey := clients.FieldID(42).String()
	preferences := listprefs.NewService(service.db, service.driver, service.auth)
	registry, kernel := listViewUseCaseKernelWithFields(t, service, fakeClientFields{fields: []clients.Field{{ID: 42, Label: "Source"}}})

	columns, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": ListClients, "visible": map[string]bool{fieldKey: true, "email": false},
		"order": []string{"email", fieldKey},
	})
	if err != nil {
		t.Fatal(err)
	}
	var result listViewsView
	raw, _ := json.Marshal(columns.Data)
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if !result.Visible[fieldKey] || result.Visible["email"] {
		t.Fatalf("dynamic client columns = %v", result.Visible)
	}
	if len(result.Order) != 2 || result.Order[0] != "email" || result.Order[1] != fieldKey {
		t.Fatalf("client order = %v", result.Order)
	}
	if _, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": ListClients, "visible": map[string]bool{"stale-column": true},
	}); err == nil {
		t.Fatal("stale column accepted")
	}
	if _, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": ListClients, "visible": map[string]bool{"displayName": false},
	}); err == nil {
		t.Fatal("fixed column hidden")
	}
	if _, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": "finance.reports.payments", "visible": map[string]bool{"amount": false},
	}); err != nil {
		t.Fatal(err)
	}
	reportColumns, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": "finance.reports.payments", "visible": map[string]bool{}, "reset": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(reportColumns.Data)
	result = listViewsView{}
	if err := json.Unmarshal(raw, &result); err != nil || !result.Visible["amount"] {
		t.Fatalf("reset report columns = %+v, %v", result, err)
	}
	// Reset for a regular list restores defaults and clears order.
	if err := preferences.SetOrder(ctx, owner, workspace, ListMembers, []string{"role"}, mustDefaults(t, ListMembers)); err != nil {
		t.Fatal(err)
	}
	reset, err := listViewExecute(t, kernel, owner, workspace, "list_view_columns_set", map[string]any{
		"listKey": ListMembers, "visible": map[string]bool{}, "reset": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(reset.Data)
	result = listViewsView{}
	if err := json.Unmarshal(raw, &result); err != nil || len(result.Order) != 0 || !result.Visible["role"] {
		t.Fatalf("reset member columns = %+v, %v", result, err)
	}
	_ = registry
}

func listViewUseCaseKernelWithFields(t *testing.T, service *Service, fields ClientFieldLister) (*usecases.Registry, *usecases.Kernel) {
	t.Helper()
	preferences := listprefs.NewService(service.db, service.driver, service.auth)
	registry := usecases.NewRegistry()
	descriptors, err := service.UseCases(preferences, fields)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, service.auth)
	if err != nil {
		t.Fatal(err)
	}
	return registry, kernel
}

func mustDefaults(t *testing.T, listKey string) map[string]bool {
	t.Helper()
	spec, ok := listcolumns.Resolve(listKey)
	if !ok {
		t.Fatalf("no spec for %s", listKey)
	}
	return spec.Defaults()
}
