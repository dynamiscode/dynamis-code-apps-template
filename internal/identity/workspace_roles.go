package identity

import (
	"context"
	"errors"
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

// ValidRoleCondition reports whether condition is a role condition identity
// knows how to plan. This is the single source for the supported condition
// set; other packages (e.g. usecases declaration validation) call it
// instead of enumerating the constants themselves.
func ValidRoleCondition(condition RoleCondition) bool {
	switch condition {
	case RoleConditionCreatedByCurrentMember, RoleConditionAssignedToCurrentMember:
		return true
	default:
		return false
	}
}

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

// roleCatalog returns the default declared permission catalog. Runtime role
// operations use Service.roleCatalog so a composed registry catalog applies.
func roleCatalog() []RoleCatalogEntry {
	return GrantablePermissionDeclarations()
}

// KnownPermission reports whether the identity permission catalog defines a
// concrete permission. Use-case registration validates against this catalog so
// typos and undeclared scopes fail startup.
func KnownPermission(permission Permission) bool {
	_, ok := LookupPermission(permission)
	return ok
}

// roleCatalog returns the catalog installed by SetPermissionCatalog when
// present. When no catalog is installed (non-composed or test use without
// a registry catalog) it falls back to GrantablePermissionDeclarations().
func (s *Service) roleCatalog() []RoleCatalogEntry {
	if s != nil {
		s.permissionCatalogMu.RLock()
		entries := s.permissionCatalog
		s.permissionCatalogMu.RUnlock()
		if len(entries) > 0 {
			return cloneRoleCatalog(entries)
		}
	}
	return GrantablePermissionDeclarations()
}

// SetPermissionCatalog installs the registry-derived permission catalog used by
// role options and role grant validation. Call during composition before
// serving requests.
func (s *Service) SetPermissionCatalog(entries []RoleCatalogEntry) {
	if s == nil {
		return
	}
	s.permissionCatalogMu.Lock()
	s.permissionCatalog = cloneRoleCatalog(entries)
	s.permissionCatalogMu.Unlock()
}

func (s *Service) ListWorkspaceRoleCatalog(ctx context.Context, actor Principal) ([]RoleCatalogEntry, error) {
	for _, permission := range []Permission{RolesRead, RolesCreate, RolesUpdate, RolesDelete, RolesAssign} {
		if _, err := s.AuthorizePrincipal(ctx, actor, actor.WorkspaceID, permission); err == nil {
			return s.roleCatalog(), nil
		}
	}
	return nil, ErrForbidden
}
