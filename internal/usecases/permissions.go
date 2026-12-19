package usecases

import (
	"fmt"
	"sort"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// PermissionDefinition describes one workspace permission in the authoritative
// catalog. Declared permissions come from identity.PermissionDeclarations; the
// registry attaches the use cases, scopes, and scope-resolver metadata that
// require the permission.
type PermissionDefinition struct {
	Permission          identity.Permission      `json:"permission"`
	Group               string                   `json:"group"`
	Action              string                   `json:"action"`
	Description         string                   `json:"description"`
	SupportedConditions []identity.RoleCondition `json:"supportedConditions,omitempty"`
	Grantable           bool                     `json:"grantable"`
	UseCases            []string                 `json:"useCases"`
	Scopes              []ScopeKind              `json:"scopes,omitempty"`
	ScopeResolvers      []string                 `json:"scopeResolvers,omitempty"`
}

// DeclarePermission registers one explicit permission declaration, stored
// separately from descriptor usage and from the identity declaration table.
//
// Validation is fail-closed: permission, group, and action must be non-empty
// and the permission must equal "group:action"; every supported condition
// must be a known identity.RoleCondition (no empty or duplicate entries).
// A declaration is non-grantable unless RoleGrantable is explicitly true;
// grantable is never inferred from descriptor strings or usage.
//
// Ordering: declare a permission before registering a descriptor that uses
// it, unless identity.PermissionDeclarations() already declares it. Register
// rejects unknown permissions, so for a synthetic permission the declaration
// must come first. For an identity permission, declaring after descriptors
// are registered is allowed when the declaration is identical to the
// identity declaration (dedupe, no silent duplicate in the catalog);
// usage still attaches, because Permissions() derives use cases, scopes,
// and resolvers from the registered descriptors at call time.
//
// A second DeclarePermission for the same permission is an error, as is a
// declaration whose metadata conflicts with the identity declaration.
func (r *Registry) DeclarePermission(declaration identity.PermissionDeclaration) error {
	if err := validatePermissionDeclaration(declaration); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.declared == nil {
		r.declared = make(map[identity.Permission]identity.PermissionDeclaration)
	}
	if existing, ok := r.declared[declaration.Permission]; ok {
		if samePermissionDeclaration(existing, declaration) {
			return newPermissionError(ErrDuplicatePermissionDeclaration, PermissionCodeDuplicateDeclaration,
				fmt.Sprintf("duplicate permission declaration %q", declaration.Permission))
		}
		return newPermissionError(ErrConflictingPermissionDeclaration, PermissionCodeConflictDeclared,
			fmt.Sprintf("conflicting permission declaration %q: already declared with different metadata", declaration.Permission))
	}
	if fallback, ok := identity.LookupPermission(declaration.Permission); ok && !samePermissionDeclaration(fallback, declaration) {
		return newPermissionError(ErrConflictingPermissionDeclaration, PermissionCodeConflictIdentity,
			fmt.Sprintf("conflicting permission declaration %q: metadata differs from identity declaration", declaration.Permission))
	}
	declaration.SupportedConditions = append([]identity.RoleCondition(nil), declaration.SupportedConditions...)
	r.declared[declaration.Permission] = declaration
	r.declaredOrder = append(r.declaredOrder, declaration.Permission)
	return nil
}

func validatePermissionDeclaration(declaration identity.PermissionDeclaration) error {
	if strings.TrimSpace(string(declaration.Permission)) == "" {
		return newPermissionError(ErrInvalidPermissionDeclaration, PermissionCodePermissionRequired,
			"permission declaration requires a permission")
	}
	if strings.TrimSpace(declaration.Group) == "" {
		return newPermissionError(ErrInvalidPermissionDeclaration, PermissionCodeGroupRequired,
			fmt.Sprintf("permission declaration %q requires a group", declaration.Permission))
	}
	if strings.TrimSpace(declaration.Action) == "" {
		return newPermissionError(ErrInvalidPermissionDeclaration, PermissionCodeActionRequired,
			fmt.Sprintf("permission declaration %q requires an action", declaration.Permission))
	}
	if want := identity.Permission(declaration.Group + ":" + declaration.Action); declaration.Permission != want {
		return newPermissionError(ErrInvalidPermissionDeclaration, PermissionCodeIdentityMismatch,
			fmt.Sprintf("permission declaration %q must equal group:action %q", declaration.Permission, want))
	}
	seen := make(map[identity.RoleCondition]bool, len(declaration.SupportedConditions))
	for _, condition := range declaration.SupportedConditions {
		if strings.TrimSpace(string(condition)) == "" {
			return newPermissionError(ErrInvalidPermissionDeclaration, PermissionCodeConditionEmpty,
				fmt.Sprintf("permission declaration %q has an empty supported condition", declaration.Permission))
		}
		if !identity.ValidRoleCondition(condition) {
			return newPermissionError(ErrInvalidPermissionDeclaration, PermissionCodeConditionUnsupported,
				fmt.Sprintf("permission declaration %q has unsupported condition %q", declaration.Permission, condition))
		}
		if seen[condition] {
			return newPermissionError(ErrInvalidPermissionDeclaration, PermissionCodeConditionDuplicate,
				fmt.Sprintf("permission declaration %q duplicates supported condition %q", declaration.Permission, condition))
		}
		seen[condition] = true
	}
	return nil
}

func samePermissionDeclaration(a, b identity.PermissionDeclaration) bool {
	if a.Permission != b.Permission || a.Group != b.Group || a.Action != b.Action || a.RoleGrantable != b.RoleGrantable {
		return false
	}
	if len(a.SupportedConditions) != len(b.SupportedConditions) {
		return false
	}
	counts := make(map[identity.RoleCondition]int, len(a.SupportedConditions))
	for _, condition := range a.SupportedConditions {
		counts[condition]++
	}
	for _, condition := range b.SupportedConditions {
		counts[condition]--
		if counts[condition] < 0 {
			return false
		}
	}
	return true
}

// knownPermission reports whether permission is declared by identity or
// through DeclarePermission. Descriptor-inferred entries are not known.
func (r *Registry) knownPermission(permission identity.Permission) bool {
	if _, ok := identity.LookupPermission(permission); ok {
		return true
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.declared[permission]
	return ok
}

func (r *Registry) declaredSnapshot() ([]identity.PermissionDeclaration, []identity.Permission) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	order := append([]identity.Permission(nil), r.declaredOrder...)
	declarations := make([]identity.PermissionDeclaration, 0, len(order))
	for _, permission := range order {
		declaration := r.declared[permission]
		declaration.SupportedConditions = append([]identity.RoleCondition(nil), declaration.SupportedConditions...)
		declarations = append(declarations, declaration)
	}
	return declarations, order
}

// Permissions returns the authoritative permission catalog: every declared
// workspace permission (identity declarations plus explicit DeclarePermission
// registrations) with metadata from the registered use cases, sorted by
// permission key for deterministic output. Descriptor usage never creates a
// catalog entry: Register/Validate reject undeclared permissions, and an
// undeclared permission on a descriptor is skipped here rather than
// synthesized or made grantable.
func (r *Registry) Permissions() []PermissionDefinition {
	declarations := identity.PermissionDeclarations()
	byPermission := make(map[identity.Permission]*PermissionDefinition, len(declarations))
	for _, declaration := range declarations {
		byPermission[declaration.Permission] = &PermissionDefinition{
			Permission:          declaration.Permission,
			Group:               declaration.Group,
			Action:              declaration.Action,
			SupportedConditions: append([]identity.RoleCondition(nil), declaration.SupportedConditions...),
			Grantable:           declaration.RoleGrantable,
			UseCases:            []string{},
		}
	}
	// Explicit declarations overlay the identity seeding: identical entries
	// replace (never duplicate) the seeded row, synthetic entries add one.
	explicit, _ := r.declaredSnapshot()
	for _, declaration := range explicit {
		byPermission[declaration.Permission] = &PermissionDefinition{
			Permission:          declaration.Permission,
			Group:               declaration.Group,
			Action:              declaration.Action,
			SupportedConditions: append([]identity.RoleCondition(nil), declaration.SupportedConditions...),
			Grantable:           declaration.RoleGrantable,
			UseCases:            []string{},
		}
	}
	scopes := make(map[identity.Permission]map[ScopeKind]bool)
	resolvers := make(map[identity.Permission][]string)
	for _, descriptor := range r.All() {
		for _, permission := range descriptor.Permissions {
			definition, ok := byPermission[permission]
			if !ok {
				// Fail closed: undeclared descriptor permissions never
				// invent a catalog entry (no group/action inference).
				continue
			}
			definition.UseCases = append(definition.UseCases, descriptor.ID)
			if scopes[permission] == nil {
				scopes[permission] = make(map[ScopeKind]bool)
			}
			scopes[permission][descriptor.Scope] = true
			if descriptor.ScopeResolver() != nil {
				resolvers[permission] = append(resolvers[permission], descriptor.ID)
			}
		}
	}
	result := make([]PermissionDefinition, 0, len(byPermission))
	for permission, definition := range byPermission {
		sort.Strings(definition.UseCases)
		sort.Strings(resolvers[permission])
		definition.ScopeResolvers = resolvers[permission]
		for scope := range scopes[permission] {
			definition.Scopes = append(definition.Scopes, scope)
		}
		sort.Slice(definition.Scopes, func(i, j int) bool { return definition.Scopes[i] < definition.Scopes[j] })
		definition.Description = permissionDescription(*definition)
		result = append(result, *definition)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Permission < result[j].Permission })
	return result
}

// RoleCatalog returns the role-editor options derived from the registry
// catalog in declaration order. This is the catalog composed role validation
// and role-editor APIs use instead of a separate hardcoded list.
func (r *Registry) RoleCatalog() []identity.RoleCatalogEntry {
	definitions := r.Permissions()
	byPermission := make(map[identity.Permission]PermissionDefinition, len(definitions))
	for _, definition := range definitions {
		byPermission[definition.Permission] = definition
	}
	declarations := identity.GrantablePermissionDeclarations()
	result := make([]identity.RoleCatalogEntry, 0, len(declarations))
	included := make(map[identity.Permission]bool, len(declarations))
	for _, declaration := range declarations {
		definition, ok := byPermission[declaration.Permission]
		if !ok || !definition.Grantable {
			continue
		}
		included[definition.Permission] = true
		result = append(result, identity.RoleCatalogEntry{
			Permission:          definition.Permission,
			Group:               definition.Group,
			Action:              definition.Action,
			SupportedConditions: append([]identity.RoleCondition(nil), definition.SupportedConditions...),
		})
	}
	// Grantable synthetic declarations follow in DeclarePermission order.
	// Only explicit declarations are offered; descriptor usage never makes
	// a permission grantable.
	explicit, order := r.declaredSnapshot()
	byExplicit := make(map[identity.Permission]identity.PermissionDeclaration, len(explicit))
	for _, declaration := range explicit {
		byExplicit[declaration.Permission] = declaration
	}
	for _, permission := range order {
		declaration := byExplicit[permission]
		if included[permission] || !declaration.RoleGrantable {
			continue
		}
		definition, ok := byPermission[permission]
		if !ok || !definition.Grantable {
			continue
		}
		included[permission] = true
		result = append(result, identity.RoleCatalogEntry{
			Permission:          definition.Permission,
			Group:               definition.Group,
			Action:              definition.Action,
			SupportedConditions: append([]identity.RoleCondition(nil), definition.SupportedConditions...),
		})
	}
	return result
}

func permissionDescription(definition PermissionDefinition) string {
	if len(definition.UseCases) > 0 {
		return fmt.Sprintf("Allows registered use cases: %s.", strings.Join(definition.UseCases, ", "))
	}
	if definition.Group != "" && definition.Action != "" {
		return fmt.Sprintf("Declared %s %s permission; no registered use case requires it.", definition.Group, definition.Action)
	}
	return fmt.Sprintf("Declared permission %q; no registered use case requires it.", definition.Permission)
}
