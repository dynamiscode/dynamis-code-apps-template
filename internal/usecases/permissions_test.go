package usecases_test

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func catalogTestMeta(id string, permission identity.Permission, risk usecases.Risk, scope usecases.ScopeKind) usecases.Meta {
	return usecases.Meta{
		ID: id, Title: "Catalog test " + id, Description: "Catalog test use case " + id,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: usecases.OrdinaryAction(), Scope: scope,
	}
}

func TestRegistryRejectsUnknownPermission(t *testing.T) {
	registry := usecases.NewRegistry()
	descriptor, err := usecases.Define[struct{}, string](
		catalogTestMeta("records_unknown_v1", "records:read", usecases.RiskRead, usecases.ScopeWorkspace),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
			return usecases.Reply[string]{}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	err = registry.Register(descriptor)
	if err == nil || !strings.Contains(err.Error(), "unknown permission") {
		t.Fatalf("register unknown permission error = %v, want unknown permission", err)
	}
	if len(registry.All()) != 0 {
		t.Fatalf("unknown permission use case was registered: %#v", registry.All())
	}
}

func TestRegistryPermissionCatalogIsCompleteDeterministicAndCarriesScopeMetadata(t *testing.T) {
	registry := usecases.NewRegistry()
	resolved, err := usecases.Define[struct{}, string](
		catalogTestMeta("clients_read_v1", "clients:read", usecases.RiskRead, usecases.ScopeWorkspace),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
			return usecases.Reply[string]{}, nil
		},
		usecases.WithScopeResolver(func(_ context.Context, _ usecases.Execution, _ any) error { return nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := usecases.Define[struct{}, string](
		catalogTestMeta("clients_read_again_v1", "clients:read", usecases.RiskRead, usecases.ScopeWorkspace),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
			return usecases.Reply[string]{}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	write, err := usecases.Define[struct{}, string](
		catalogTestMeta("clients_update_v1", "clients:update", usecases.RiskWrite, usecases.ScopeWorkspace),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
			return usecases.Reply[string]{}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range []*usecases.Descriptor{resolved, plain, write} {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}

	catalog := registry.Permissions()
	if !sort.SliceIsSorted(catalog, func(i, j int) bool { return catalog[i].Permission < catalog[j].Permission }) {
		t.Fatal("permission catalog is not sorted by permission key")
	}
	if len(catalog) != len(identity.PermissionDeclarations()) {
		t.Fatalf("catalog entries = %d, want every declared permission (%d)", len(catalog), len(identity.PermissionDeclarations()))
	}
	second := registry.Permissions()
	if !reflect.DeepEqual(catalog, second) {
		t.Fatal("permission catalog order or metadata changed between calls")
	}

	byPermission := make(map[identity.Permission]usecases.PermissionDefinition, len(catalog))
	for _, definition := range catalog {
		byPermission[definition.Permission] = definition
	}
	clientsRead, ok := byPermission["clients:read"]
	if !ok {
		t.Fatal("catalog omits clients:read")
	}
	if clientsRead.Group != "clients" || clientsRead.Action != "read" {
		t.Fatalf("clients:read group/action = %q/%q", clientsRead.Group, clientsRead.Action)
	}
	if !reflect.DeepEqual(clientsRead.SupportedConditions, []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}) {
		t.Fatalf("clients:read conditions = %#v", clientsRead.SupportedConditions)
	}
	wantUseCases := []string{"clients_read_again_v1", "clients_read_v1"}
	if !reflect.DeepEqual(clientsRead.UseCases, wantUseCases) {
		t.Fatalf("clients:read use cases = %#v, want %#v", clientsRead.UseCases, wantUseCases)
	}
	if !reflect.DeepEqual(clientsRead.Scopes, []usecases.ScopeKind{usecases.ScopeWorkspace}) {
		t.Fatalf("clients:read scopes = %#v", clientsRead.Scopes)
	}
	if !reflect.DeepEqual(clientsRead.ScopeResolvers, []string{"clients_read_v1"}) {
		t.Fatalf("clients:read scope resolvers = %#v", clientsRead.ScopeResolvers)
	}
	if clientsRead.Description == "" {
		t.Fatal("clients:read description is empty")
	}

	clientsUpdate := byPermission["clients:update"]
	if !reflect.DeepEqual(clientsUpdate.UseCases, []string{"clients_update_v1"}) {
		t.Fatalf("clients:update use cases = %#v", clientsUpdate.UseCases)
	}
	if len(clientsUpdate.ScopeResolvers) != 0 {
		t.Fatalf("clients:update scope resolvers = %#v, want none", clientsUpdate.ScopeResolvers)
	}
	legacy, ok := byPermission["roles:read"]
	if !ok || len(legacy.UseCases) != 0 || legacy.Description == "" {
		t.Fatalf("declared permission roles:read = %#v, want catalogued without use cases", legacy)
	}

	roleCatalog := registry.RoleCatalog()
	declarations := identity.GrantablePermissionDeclarations()
	if len(roleCatalog) != len(declarations) {
		t.Fatalf("role catalog entries = %d, want %d", len(roleCatalog), len(declarations))
	}
	for index, declaration := range declarations {
		if roleCatalog[index].Permission != declaration.Permission || roleCatalog[index].Group != declaration.Group || roleCatalog[index].Action != declaration.Action {
			t.Fatalf("role catalog[%d] = %#v, want %#v", index, roleCatalog[index], declaration)
		}
		if !reflect.DeepEqual(roleCatalog[index].SupportedConditions, declaration.SupportedConditions) {
			t.Fatalf("role catalog[%d] conditions = %#v, want %#v", index, roleCatalog[index].SupportedConditions, declaration.SupportedConditions)
		}
	}
}

func TestRegistryAcceptsNonGrantableDeclaredPermission(t *testing.T) {
	registry := usecases.NewRegistry()
	descriptor, err := usecases.Define[struct{}, string](
		catalogTestMeta("workspace_delete_v1", identity.WorkspaceDelete, usecases.RiskWrite, usecases.ScopeWorkspace),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
			return usecases.Reply[string]{}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatalf("register declared non-grantable permission: %v", err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("validate declared non-grantable permission: %v", err)
	}
	byPermission := make(map[identity.Permission]usecases.PermissionDefinition)
	for _, definition := range registry.Permissions() {
		byPermission[definition.Permission] = definition
	}
	definition, ok := byPermission[identity.WorkspaceDelete]
	if !ok {
		t.Fatal("catalog omits workspace:delete")
	}
	if definition.Grantable {
		t.Fatal("workspace:delete must not be marked grantable")
	}
	if !reflect.DeepEqual(definition.UseCases, []string{"workspace_delete_v1"}) || definition.Description == "" {
		t.Fatalf("workspace:delete metadata = %#v", definition)
	}
	for _, entry := range registry.RoleCatalog() {
		if entry.Permission == identity.WorkspaceDelete {
			t.Fatal("role catalog must not offer workspace:delete")
		}
	}
}
