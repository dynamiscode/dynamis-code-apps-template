package identity

import (
	"context"
	"errors"
	"strings"
)

type WorkspaceRoleID string
type RoleCondition string

const (
	RoleConditionCreatedByCurrentMember  RoleCondition = "created_by_current_member"
	RoleConditionAssignedToCurrentMember RoleCondition = "assigned_to_current_member"

	RolesRead   Permission = "roles:read"
	RolesCreate Permission = "roles:create"
	RolesUpdate Permission = "roles:update"
	RolesDelete Permission = "roles:delete"
	RolesAssign Permission = "roles:assign"
)

var (
	ErrInvalidRole  = errors.New("workspace role is invalid")
	ErrRoleConflict = errors.New("workspace role preview is stale")
)

type RoleGrant struct {
	Permission Permission
	Conditions []RoleCondition
}
type WorkspaceRoleDraft struct {
	Name      string
	ParentIDs []WorkspaceRoleID
	Grants    []RoleGrant
}
type WorkspaceRole struct {
	ID      WorkspaceRoleID
	Version int64
	WorkspaceRoleDraft
}
type RoleCatalogEntry struct {
	Permission          Permission
	Group               string
	Action              string
	SupportedConditions []RoleCondition
}
type RoleChangeKind string

const (
	RoleChangeCreate RoleChangeKind = "create"
	RoleChangeUpdate RoleChangeKind = "update"
	RoleChangeDelete RoleChangeKind = "delete"
)

type RoleChange struct {
	Kind            RoleChangeKind
	RoleID          WorkspaceRoleID
	ExpectedVersion int64
	Draft           WorkspaceRoleDraft
}
type RoleImpactMember struct {
	ID                    MemberID
	Email                 string
	Gains                 []Permission
	Losses                []Permission
	Uncertain             bool
	BecomesRoleless       bool
	BecomesPermissionless bool
}
type RoleImpactRole struct {
	ID        WorkspaceRoleID
	Name      string
	Gains     []Permission
	Losses    []Permission
	Uncertain bool
}
type RoleImpactQuery struct {
	Search string
	Page   int
	Limit  int
}
type RoleImpact struct {
	PreviewToken   string
	Members        []RoleImpactMember
	DependentRoles []RoleImpactRole
	MemberCount    int
	RoleCount      int
	Uncertain      bool
}

func roleCatalog() []RoleCatalogEntry {
	groups := []struct {
		name, actions string
		conditions    []RoleCondition
	}{
		{"workspace", "read update", nil},
		{"members", "read create delete", nil},
		{"invitations", "read create resend delete", nil},
		{"roles", "read create update delete assign", nil},
		{"audit", "read", nil},
		{"exports", "create", nil},
		{"member_tokens", "manage_others", nil},
		{"provisioning", "manage", nil},
		{"clients", "read create update archive restore delete", []RoleCondition{RoleConditionCreatedByCurrentMember}},
		{"client_fields", "read create archive restore delete", nil},
		{"engagements", "read create update delete", []RoleCondition{RoleConditionAssignedToCurrentMember}},
		{"engagement_stages", "read create update archive", nil},
		{"catalog_entries", "read create update archive restore delete", nil},
		{"prices", "read create update delete", nil},
		{"currencies", "read update", nil},
		{"scheduling_resources", "read create update", nil},
		{"working_hours", "read update", nil},
		{"bookings", "read create update", nil},
		{"transactions", "read create update void", []RoleCondition{RoleConditionCreatedByCurrentMember}},
		{"transaction_totals", "read", nil},
		{"payment_methods", "read create update", nil},
		{"expense_categories", "read create update archive", nil},
		{"files", "read create", nil},
		{"public_intake", "manage", nil},
		{"webhooks", "read create delete rotate", nil},
		{"workspace_email", "read update", nil},
		{"shared_views", "read create update delete", nil},
		{"ai", "read configure", nil},
	}
	var result []RoleCatalogEntry
	for _, group := range groups {
		for _, action := range strings.Fields(group.actions) {
			result = append(result, RoleCatalogEntry{Permission: Permission(group.name + ":" + action), Group: group.name, Action: action, SupportedConditions: group.conditions})
		}
	}
	return result
}

// KnownPermission reports whether the identity permission catalog defines a
// concrete permission. Use-case registration validates against this catalog so
// typos and undeclared scopes fail startup.
func KnownPermission(permission Permission) bool {
	for _, entry := range roleCatalog() {
		if entry.Permission == permission {
			return true
		}
	}
	return false
}

func (s *Service) ListWorkspaceRoleCatalog(ctx context.Context, actor Principal) ([]RoleCatalogEntry, error) {
	for _, permission := range []Permission{RolesRead, RolesCreate, RolesUpdate, RolesDelete, RolesAssign} {
		if _, err := s.AuthorizePrincipal(ctx, actor, actor.WorkspaceID, permission); err == nil {
			return roleCatalog(), nil
		}
	}
	return nil, ErrForbidden
}
