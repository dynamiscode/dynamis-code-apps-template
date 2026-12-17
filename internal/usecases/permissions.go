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

// Permissions returns the authoritative permission catalog: every declared
// workspace permission with metadata from the registered use cases, sorted by
// permission key for deterministic output.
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
	scopes := make(map[identity.Permission]map[ScopeKind]bool)
	resolvers := make(map[identity.Permission][]string)
	for _, descriptor := range r.All() {
		for _, permission := range descriptor.Permissions {
			definition, ok := byPermission[permission]
			if !ok {
				group, action := splitPermission(permission)
				definition = &PermissionDefinition{
					Permission: permission, Group: group, Action: action,
					UseCases: []string{},
				}
				byPermission[permission] = definition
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
	for _, declaration := range declarations {
		definition, ok := byPermission[declaration.Permission]
		if !ok || !definition.Grantable {
			continue
		}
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

func splitPermission(permission identity.Permission) (string, string) {
	group, action, ok := strings.Cut(string(permission), ":")
	if !ok {
		return string(permission), ""
	}
	return group, action
}
