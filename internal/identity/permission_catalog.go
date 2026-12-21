package identity

import "strings"

// PermissionDeclaration is one declared workspace permission. RoleGrantable
// permissions are offered by the workspace role editor and may be granted to
// custom roles; non-grantable permissions remain valid for registry use-case
// validation and owner/admin/service policy only.
type PermissionDeclaration struct {
	Permission          Permission
	Group               string
	Action              string
	SupportedConditions []RoleCondition
	RoleGrantable       bool
}

// PermissionDeclarations is the identity half of the permission
// declaration table (this table plus explicit Registry.DeclarePermission
// registrations in usecases): the role editor grantable options, role
// grant validation, resource condition metadata, and use-case registry
// validation all read it. Order is stable so catalogs stay deterministic.
func PermissionDeclarations() []PermissionDeclaration {
	groups := []struct {
		name, actions string
		conditions    []RoleCondition
		grantable     bool
	}{
		{"workspace", "read update", nil, true},
		{"members", "read create delete", nil, true},
		{"invitations", "read create resend delete", nil, true},
		{"roles", "read create update delete assign", nil, true},
		{"audit", "read", nil, true},
		{"exports", "create", nil, true},
		{"member_tokens", "manage_others", nil, true},
		{"provisioning", "manage", nil, true},
		{"clients", "read create update archive restore delete", []RoleCondition{RoleConditionCreatedByCurrentMember}, true},
		{"onboarding", "read update", []RoleCondition{RoleConditionCreatedByCurrentMember}, true},
		{"communication_preferences", "read create", []RoleCondition{RoleConditionCreatedByCurrentMember}, true},
		{"client_followups", "read create cancel", []RoleCondition{RoleConditionCreatedByCurrentMember}, true},
		{"client_email_verification", "manage", []RoleCondition{RoleConditionCreatedByCurrentMember}, true},
		{"customer_grants", "manage", []RoleCondition{RoleConditionCreatedByCurrentMember}, true},
		{"client_fields", "read create archive restore delete", nil, true},
		{"review_cases", "read create resolve", []RoleCondition{RoleConditionAssignedToCurrentMember}, true},
		{"engagements", "read create update delete", []RoleCondition{RoleConditionAssignedToCurrentMember}, true},
		{"engagement_stages", "read create update archive", nil, true},
		{"catalog_entries", "read create update archive restore delete", nil, true},
		{"prices", "read create update delete", nil, true},
		{"currencies", "read update", nil, true},
		{"scheduling_resources", "read create update", nil, true},
		{"working_hours", "read update", nil, true},
		{"bookings", "read create update", nil, true},
		{"transactions", "read create update void", []RoleCondition{RoleConditionCreatedByCurrentMember}, true},
		{"finance_accounts", "read create update", nil, true},
		{"payables", "read create update", nil, true},
		{"inventory", "read create update", nil, true},
		{"suppliers", "read create update", nil, true},
		{"transaction_totals", "read", nil, true},
		{"payment_methods", "read create update", nil, true},
		{"expense_categories", "read create update archive", nil, true},
		{"files", "read create", nil, true},
		{"public_intake", "manage", nil, true},
		{"webhooks", "read create delete rotate", nil, true},
		{"workspace_email", "read update", nil, true},
		{"shared_views", "read create update delete", nil, true},
		{"ai", "read configure", nil, true},
		// Owner/admin and service policy permissions that are valid use-case
		// permissions but are not grantable through custom workspace roles.
		{"workspace", "delete export", nil, false},
		{"ownership", "transfer", nil, false},
		{"members", "manage", nil, false},
		{"invitations", "manage", nil, false},
		{"webhooks", "manage", nil, false},
		{"resources", "read write", nil, false},
	}
	var result []PermissionDeclaration
	for _, group := range groups {
		for _, action := range strings.Fields(group.actions) {
			result = append(result, PermissionDeclaration{
				Permission:          Permission(group.name + ":" + action),
				Group:               group.name,
				Action:              action,
				SupportedConditions: append([]RoleCondition(nil), group.conditions...),
				RoleGrantable:       group.grantable,
			})
		}
	}
	return result
}

// LookupPermission reports whether a permission is declared and returns its
// catalog metadata.
func LookupPermission(permission Permission) (PermissionDeclaration, bool) {
	for _, declaration := range PermissionDeclarations() {
		if declaration.Permission == permission {
			return declaration, true
		}
	}
	return PermissionDeclaration{}, false
}

// GrantablePermissionDeclarations returns the role-grantable workspace
// permission options in declaration order.
func GrantablePermissionDeclarations() []RoleCatalogEntry {
	declarations := PermissionDeclarations()
	result := make([]RoleCatalogEntry, 0, len(declarations))
	for _, declaration := range declarations {
		if !declaration.RoleGrantable {
			continue
		}
		result = append(result, RoleCatalogEntry{
			Permission:          declaration.Permission,
			Group:               declaration.Group,
			Action:              declaration.Action,
			SupportedConditions: append([]RoleCondition(nil), declaration.SupportedConditions...),
		})
	}
	return result
}

func cloneRoleCatalog(entries []RoleCatalogEntry) []RoleCatalogEntry {
	result := make([]RoleCatalogEntry, len(entries))
	for index, entry := range entries {
		result[index] = RoleCatalogEntry{
			Permission:          entry.Permission,
			Group:               entry.Group,
			Action:              entry.Action,
			SupportedConditions: append([]RoleCondition(nil), entry.SupportedConditions...),
		}
	}
	return result
}
