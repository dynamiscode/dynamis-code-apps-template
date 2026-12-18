package identity

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// ResourceAccessPlan represents OR alternatives, each containing AND conditions.
// Callers compiling SQL must map conditions to fixed expressions and bind UserID.
type ResourceAccessPlan struct {
	UserID UserID
	Grants [][]RoleCondition
}

type ResourceAttributes struct {
	CreatedBy  UserID
	AssignedTo UserID
}

func (p ResourceAccessPlan) Allows(attributes ResourceAttributes) bool {
	if p.UserID == 0 {
		return false
	}
	for _, grant := range p.Grants {
		matches := true
		for _, condition := range grant {
			switch condition {
			case RoleConditionCreatedByCurrentMember:
				matches = attributes.CreatedBy != 0 && attributes.CreatedBy == p.UserID
			case RoleConditionAssignedToCurrentMember:
				matches = attributes.AssignedTo != 0 && attributes.AssignedTo == p.UserID
			default:
				matches = false
			}
			if !matches {
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func (s *Service) PlanResourceAccess(ctx context.Context, actor Principal, workspaceID WorkspaceID, permission Permission) (ResourceAccessPlan, error) {
	return s.planResourceAccess(ctx, s.db, actor, workspaceID, permission)
}

func (s *Service) PlanResourceAccessInTx(ctx context.Context, tx *sql.Tx, actor Principal, workspaceID WorkspaceID, permission Permission) (ResourceAccessPlan, error) {
	return s.planResourceAccess(ctx, tx, actor, workspaceID, permission)
}

// PlanOwnerRecoveryAccessInTx is only for owner export and permanent deletion.
// It retains current membership, permission, and token scope checks.
func (s *Service) PlanOwnerRecoveryAccessInTx(ctx context.Context, tx *sql.Tx, actor Principal, workspaceID WorkspaceID, permission Permission) (ResourceAccessPlan, error) {
	return s.planOwnerRecoveryAccess(ctx, tx, actor, workspaceID, permission)
}

func (s *Service) PlanOwnerRecoveryAccess(ctx context.Context, actor Principal, workspaceID WorkspaceID, permission Permission) (ResourceAccessPlan, error) {
	return s.planOwnerRecoveryAccess(ctx, s.db, actor, workspaceID, permission)
}

func (s *Service) planOwnerRecoveryAccess(ctx context.Context, q rowQueryer, actor Principal, workspaceID WorkspaceID, permission Permission) (ResourceAccessPlan, error) {
	if !strings.HasSuffix(string(permission), ":read") && !strings.HasSuffix(string(permission), ":delete") {
		return ResourceAccessPlan{}, ErrForbidden
	}
	return s.resourceAccess(ctx, q, actor, workspaceID, permission, true)
}

func (s *Service) planResourceAccess(ctx context.Context, q rowQueryer, actor Principal, workspaceID WorkspaceID, permission Permission) (ResourceAccessPlan, error) {
	return s.resourceAccess(ctx, q, actor, workspaceID, permission, false)
}

func (s *Service) resourceAccess(ctx context.Context, q rowQueryer, actor Principal, workspaceID WorkspaceID, permission Permission, ownerRecovery bool) (ResourceAccessPlan, error) {
	if actor.WorkspaceID != workspaceID || actor.UserID == 0 || permission == "" {
		return ResourceAccessPlan{}, ErrForbidden
	}
	allowed, err := s.checkCredentialAccess(ctx, q, actor, permission)
	if err != nil {
		return ResourceAccessPlan{}, err
	}
	if !allowed {
		return ResourceAccessPlan{}, ErrForbidden
	}
	if feature := featureForPermission(permission); feature != "" && !ownerRecovery {
		allowed, err := s.featureAvailable(ctx, q, workspaceID, feature)
		if err != nil {
			return ResourceAccessPlan{}, err
		}
		if !allowed {
			return ResourceAccessPlan{}, ErrForbidden
		}
	}
	var memberID MemberID
	var role Role
	if err := s.queryRow(ctx, q, `SELECT m.id, m.role FROM workspace_members m WHERE m.workspace_id = ? AND m.user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = m.workspace_id)`, workspaceID, actor.UserID).Scan(&memberID, &role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ResourceAccessPlan{}, ErrForbidden
		}
		return ResourceAccessPlan{}, err
	}
	if ownerRecovery && role != Owner {
		return ResourceAccessPlan{}, ErrForbidden
	}
	plan := ResourceAccessPlan{UserID: actor.UserID}
	if role == Owner || role == Admin {
		permissions, err := s.workspaceMemberPermissions(ctx, q, workspaceID, memberID, role)
		if err != nil {
			return ResourceAccessPlan{}, err
		}
		if permissions[permission] {
			plan.Grants = append(plan.Grants, nil)
		}
	} else if validRole(role) {
		ids, err := s.memberWorkspaceRoleIDs(ctx, q, workspaceID, memberID)
		if err != nil {
			return ResourceAccessPlan{}, err
		}
		if len(ids) > 0 {
			graph, err := s.loadWorkspaceRoleGraph(ctx, q, workspaceID)
			if err != nil {
				return ResourceAccessPlan{}, err
			}
			grants, err := effectiveWorkspaceRoleGrants(graph, ids)
			if err != nil {
				return ResourceAccessPlan{}, err
			}
			catalog := s.roleCatalog()
			for _, grant := range grants {
				if grant.Permission == permission && supportedGrantConditions(grant, catalog) {
					plan.Grants = append(plan.Grants, grant.Conditions)
				}
			}
		}
	}
	if len(plan.Grants) == 0 {
		return ResourceAccessPlan{}, ErrForbidden
	}
	return plan, nil
}

func supportedGrantConditions(grant RoleGrant, catalog []RoleCatalogEntry) bool {
	for _, entry := range catalog {
		if entry.Permission != grant.Permission {
			continue
		}
		for _, condition := range grant.Conditions {
			found := false
			for _, supported := range entry.SupportedConditions {
				if condition == supported {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	return len(grant.Conditions) == 0
}

func (s *Service) credentialAllows(ctx context.Context, q rowQueryer, actor Principal, permission Permission) bool {
	allowed, _ := s.checkCredentialAccess(ctx, q, actor, permission)
	return allowed
}

func (s *Service) checkCredentialAccess(ctx context.Context, q rowQueryer, actor Principal, permission Permission) (bool, error) {
	var encoded string
	var expires, revoked sql.NullString
	var err error
	switch actor.TokenKind {
	case "":
		if actor.AuthMethod == "api_token" || actor.AuthMethod == "mcp_oauth" || actor.AuthMethod == "scim_token" {
			return false, nil
		}
		if actor.sessionID != "" {
			err = s.queryRow(ctx, q, `SELECT expires_at, revoked_at FROM sessions WHERE id = ? AND user_id = ?`, actor.sessionID, actor.UserID).Scan(&expires, &revoked)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return false, nil
				}
				return false, err
			}
			if revoked.Valid || isExpired(s.now().UTC(), expires) {
				return false, nil
			}
		}
		return true, nil
	case string(id.TypeToken):
		err = s.queryRow(ctx, q, `SELECT scopes, expires_at, revoked_at FROM api_tokens WHERE id = ? AND user_id = ? AND workspace_id = ?`, actor.TokenKey, actor.UserID, actor.WorkspaceID).Scan(&encoded, &expires, &revoked)
	case string(id.TypeOAuthGrant):
		var sessionExpires, sessionRevoked, tokenExpires, tokenRevoked sql.NullString
		err = s.queryRow(ctx, q, `SELECT g.scopes, g.revoked_at, s.expires_at, s.revoked_at, t.expires_at, t.revoked_at FROM oauth_grants g JOIN sessions s ON s.id = g.session_id JOIN oauth_tokens t ON t.grant_id = g.id WHERE g.id = ? AND g.user_id = ? AND g.workspace_id = ? AND t.id = ? AND t.kind = 'access'`, actor.TokenKey, actor.UserID, actor.WorkspaceID, actor.oauthTokenID).Scan(&encoded, &revoked, &sessionExpires, &sessionRevoked, &tokenExpires, &tokenRevoked)
		if err == nil && (sessionRevoked.Valid || tokenRevoked.Valid || isExpired(s.now().UTC(), sessionExpires) || isExpired(s.now().UTC(), tokenExpires)) {
			return false, nil
		}
	case string(id.TypeSCIMToken):
		err = s.queryRow(ctx, q, `SELECT scopes, revoked_at FROM scim_tokens WHERE id = ? AND created_by_user_id = ? AND workspace_id = ?`, actor.TokenKey, actor.UserID, actor.WorkspaceID).Scan(&encoded, &revoked)
	default:
		return actor.Permissions[permission], nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if revoked.Valid || isExpired(s.now().UTC(), expires) || !actor.credentialScopes[permission] {
		return false, nil
	}
	for _, scope := range decodeScopes(encoded) {
		if scope == permission {
			return true, nil
		}
	}
	return false, nil
}
