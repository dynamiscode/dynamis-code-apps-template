package usecases_test

import (
	"context"
	"errors"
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
	if !errors.Is(err, usecases.ErrUnknownPermission) {
		t.Fatalf("register unknown permission error = %v, want ErrUnknownPermission", err)
	}
	if !strings.Contains(err.Error(), `"records_unknown_v1"`) || !strings.Contains(err.Error(), `"records:read"`) {
		t.Fatalf("register error = %v, want it to name use case and permission", err)
	}
	if len(registry.All()) != 0 {
		t.Fatalf("unknown permission use case was registered: %#v", registry.All())
	}
	for _, definition := range registry.Permissions() {
		if definition.Permission == "records:read" {
			t.Fatalf("undeclared records:read entered Permissions(): %#v", definition)
		}
	}
	for _, entry := range registry.RoleCatalog() {
		if entry.Permission == "records:read" {
			t.Fatalf("undeclared records:read entered RoleCatalog(): %#v", entry)
		}
	}
}

func TestRegistryValidateRejectsUndeclaredDescriptorPermission(t *testing.T) {
	registry := usecases.NewRegistry()
	descriptor := declareTestDescriptor(t, "clients_read_v1", "clients:read")
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	// Simulate a descriptor bypassing Register's gate (post-registration
	// mutation): Validate must reject it and the catalogs must not
	// synthesize an entry for the undeclared permission.
	descriptor.Permissions = []identity.Permission{"ghost:read"}
	err := registry.Validate()
	var permissionErr *usecases.PermissionError
	if !errors.Is(err, usecases.ErrUnknownPermission) || !errors.As(err, &permissionErr) ||
		permissionErr.Code != usecases.PermissionCodeUnknownPermission ||
		!strings.Contains(err.Error(), `"clients_read_v1"`) || !strings.Contains(err.Error(), `"ghost:read"`) {
		t.Fatalf("validate error = %v, want unknown permission naming use case and permission", err)
	}
	catalog := registry.Permissions()
	if len(catalog) != len(identity.PermissionDeclarations()) {
		t.Fatalf("catalog entries = %d, want declared-only %d", len(catalog), len(identity.PermissionDeclarations()))
	}
	for _, definition := range catalog {
		if definition.Permission == "ghost:read" {
			t.Fatalf("undeclared ghost:read entered Permissions(): %#v", definition)
		}
	}
	for _, entry := range registry.RoleCatalog() {
		if entry.Permission == "ghost:read" {
			t.Fatalf("undeclared ghost:read entered RoleCatalog(): %#v", entry)
		}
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

func declareTestDescriptor(t *testing.T, id string, permission identity.Permission) *usecases.Descriptor {
	t.Helper()
	descriptor, err := usecases.Define[struct{}, string](
		catalogTestMeta(id, permission, usecases.RiskRead, usecases.ScopeWorkspace),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
			return usecases.Reply[string]{}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return descriptor
}

func TestDeclarePermissionValidatesFailClosed(t *testing.T) {
	cases := []struct {
		name        string
		declaration identity.PermissionDeclaration
		wantCode    string
	}{
		{"empty permission", identity.PermissionDeclaration{Group: "widgets", Action: "read"}, usecases.PermissionCodePermissionRequired},
		{"empty group", identity.PermissionDeclaration{Permission: "widgets:read", Action: "read"}, usecases.PermissionCodeGroupRequired},
		{"empty action", identity.PermissionDeclaration{Permission: "widgets:read", Group: "widgets"}, usecases.PermissionCodeActionRequired},
		{"group action mismatch", identity.PermissionDeclaration{Permission: "widgets:read", Group: "gadgets", Action: "read"}, usecases.PermissionCodeIdentityMismatch},
		{"unknown condition", identity.PermissionDeclaration{Permission: "widgets:read", Group: "widgets", Action: "read", RoleGrantable: true, SupportedConditions: []identity.RoleCondition{"bogus_condition"}}, usecases.PermissionCodeConditionUnsupported},
		{"empty condition", identity.PermissionDeclaration{Permission: "widgets:read", Group: "widgets", Action: "read", SupportedConditions: []identity.RoleCondition{""}}, usecases.PermissionCodeConditionEmpty},
		{"duplicate condition", identity.PermissionDeclaration{Permission: "widgets:read", Group: "widgets", Action: "read", SupportedConditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember, identity.RoleConditionCreatedByCurrentMember}}, usecases.PermissionCodeConditionDuplicate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry := usecases.NewRegistry()
			err := registry.DeclarePermission(tc.declaration)
			var permissionErr *usecases.PermissionError
			if !errors.Is(err, usecases.ErrInvalidPermissionDeclaration) || !errors.As(err, &permissionErr) || permissionErr.Code != tc.wantCode {
				t.Fatalf("DeclarePermission error = %v, want invalid declaration code %q", err, tc.wantCode)
			}
			for _, definition := range registry.Permissions() {
				if definition.Permission == tc.declaration.Permission && tc.declaration.Permission != "" {
					t.Fatalf("rejected declaration %q entered catalog: %#v", tc.declaration.Permission, definition)
				}
			}
		})
	}
}

func TestDeclarePermissionDuplicateAndConflictErrors(t *testing.T) {
	registry := usecases.NewRegistry()
	decl := identity.PermissionDeclaration{Permission: "widgets:read", Group: "widgets", Action: "read"}
	if err := registry.DeclarePermission(decl); err != nil {
		t.Fatal(err)
	}
	var declaredErr *usecases.PermissionError
	if err := registry.DeclarePermission(decl); !errors.Is(err, usecases.ErrDuplicatePermissionDeclaration) || !errors.As(err, &declaredErr) || declaredErr.Code != usecases.PermissionCodeDuplicateDeclaration {
		t.Fatalf("identical redeclare error = %v, want duplicate declaration", err)
	}
	conflicting := decl
	conflicting.RoleGrantable = true
	if err := registry.DeclarePermission(conflicting); !errors.Is(err, usecases.ErrConflictingPermissionDeclaration) || !errors.As(err, &declaredErr) || declaredErr.Code != usecases.PermissionCodeConflictDeclared {
		t.Fatalf("conflicting redeclare error = %v, want conflicting declaration", err)
	}
	// Conflict against the identity fallback must also fail.
	identityDecl, ok := identity.LookupPermission("clients:read")
	if !ok {
		t.Fatal("clients:read not declared by identity")
	}
	identityDecl.RoleGrantable = false
	if err := registry.DeclarePermission(identityDecl); !errors.Is(err, usecases.ErrConflictingPermissionDeclaration) || !errors.As(err, &declaredErr) || declaredErr.Code != usecases.PermissionCodeConflictIdentity {
		t.Fatalf("identity-conflicting declare error = %v, want conflicting identity declaration", err)
	}
}

func TestDeclarePermissionDedupesIdenticalIdentityDeclaration(t *testing.T) {
	registry := usecases.NewRegistry()
	if err := registry.Register(declareTestDescriptor(t, "clients_read_v1", "clients:read")); err != nil {
		t.Fatal(err)
	}
	decl, _ := identity.LookupPermission("clients:read")
	// Declare after the descriptor registered: identical identity metadata
	// dedupes (one catalog entry) and descriptor usage still attaches.
	if err := registry.DeclarePermission(decl); err != nil {
		t.Fatalf("declare identical identity permission after register: %v", err)
	}
	catalog := registry.Permissions()
	if len(catalog) != len(identity.PermissionDeclarations()) {
		t.Fatalf("catalog entries = %d, want identity count %d (no duplicate)", len(catalog), len(identity.PermissionDeclarations()))
	}
	count := 0
	var found usecases.PermissionDefinition
	for _, definition := range catalog {
		if definition.Permission == "clients:read" {
			count++
			found = definition
		}
	}
	if count != 1 {
		t.Fatalf("clients:read entries = %d, want 1", count)
	}
	if !reflect.DeepEqual(found.UseCases, []string{"clients_read_v1"}) {
		t.Fatalf("clients:read use cases after declare-after-register = %#v", found.UseCases)
	}
	// Once explicitly declared, a second identical declaration is a duplicate.
	if err := registry.DeclarePermission(decl); !errors.Is(err, usecases.ErrDuplicatePermissionDeclaration) {
		t.Fatalf("second explicit declare error = %v, want duplicate declaration", err)
	}
}

func TestDeclarePermissionSyntheticGrantableOptInAndDescriptorUsage(t *testing.T) {
	registry := usecases.NewRegistry()
	// Ordering rule: a descriptor using an undeclared synthetic permission
	// is rejected; declaring first makes it known.
	if err := registry.Register(declareTestDescriptor(t, "widgets_read_v1", "widgets:read")); !errors.Is(err, usecases.ErrUnknownPermission) {
		t.Fatalf("register before declare error = %v, want unknown permission", err)
	}
	if err := registry.DeclarePermission(identity.PermissionDeclaration{
		Permission: "widgets:read", Group: "widgets", Action: "read",
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.DeclarePermission(identity.PermissionDeclaration{
		Permission: "widgets:update", Group: "widgets", Action: "update", RoleGrantable: true,
		SupportedConditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember},
	}); err != nil {
		t.Fatal(err)
	}
	resolved, err := usecases.Define[struct{}, string](
		catalogTestMeta("widgets_update_v1", "widgets:update", usecases.RiskWrite, usecases.ScopeWorkspace),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
			return usecases.Reply[string]{}, nil
		},
		usecases.WithScopeResolver(func(_ context.Context, _ usecases.Execution, _ any) error { return nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(declareTestDescriptor(t, "widgets_read_v1", "widgets:read")); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(resolved); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}

	catalog := registry.Permissions()
	if !sort.SliceIsSorted(catalog, func(i, j int) bool { return catalog[i].Permission < catalog[j].Permission }) {
		t.Fatal("catalog with synthetic permissions is not sorted")
	}
	if !reflect.DeepEqual(catalog, registry.Permissions()) {
		t.Fatal("catalog with synthetic permissions is not deterministic")
	}
	if len(catalog) != len(identity.PermissionDeclarations())+2 {
		t.Fatalf("catalog entries = %d, want identity + 2 synthetic", len(catalog))
	}
	byPermission := make(map[identity.Permission]usecases.PermissionDefinition)
	for _, definition := range catalog {
		byPermission[definition.Permission] = definition
	}
	readDef := byPermission["widgets:read"]
	if readDef.Grantable {
		t.Fatal("widgets:read must default to non-grantable")
	}
	if !reflect.DeepEqual(readDef.UseCases, []string{"widgets_read_v1"}) || !reflect.DeepEqual(readDef.Scopes, []usecases.ScopeKind{usecases.ScopeWorkspace}) {
		t.Fatalf("widgets:read usage = %#v", readDef)
	}
	updateDef := byPermission["widgets:update"]
	if !updateDef.Grantable {
		t.Fatal("widgets:update must be grantable when explicitly opted in")
	}
	if !reflect.DeepEqual(updateDef.UseCases, []string{"widgets_update_v1"}) || !reflect.DeepEqual(updateDef.ScopeResolvers, []string{"widgets_update_v1"}) {
		t.Fatalf("widgets:update usage = %#v", updateDef)
	}
	if !reflect.DeepEqual(updateDef.SupportedConditions, []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}) {
		t.Fatalf("widgets:update conditions = %#v", updateDef.SupportedConditions)
	}

	roleCatalog := registry.RoleCatalog()
	for _, entry := range roleCatalog {
		if entry.Permission == "widgets:read" {
			t.Fatal("role catalog must exclude non-grantable widgets:read")
		}
	}
	last := roleCatalog[len(roleCatalog)-1]
	if last.Permission != "widgets:update" || last.Group != "widgets" || last.Action != "update" ||
		!reflect.DeepEqual(last.SupportedConditions, []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}) {
		t.Fatalf("role catalog last entry = %#v, want grantable synthetic widgets:update", last)
	}
	// Identity grantables keep their established prefix order.
	identityGrantable := identity.GrantablePermissionDeclarations()
	if len(roleCatalog) != len(identityGrantable)+1 {
		t.Fatalf("role catalog entries = %d, want identity grantable + 1", len(roleCatalog))
	}
	for i, entry := range identityGrantable {
		if roleCatalog[i].Permission != entry.Permission {
			t.Fatalf("role catalog[%d] = %q, want identity order %q", i, roleCatalog[i].Permission, entry.Permission)
		}
	}
}
