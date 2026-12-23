package identity

import (
	"context"
	"database/sql"
	"errors"
)

// PlanResourceAccesses resolves several permission plans for one actor and
// workspace while sharing the credential, feature, membership and role-graph
// reads. Permissions denied for the actor are omitted from the result, the
// same way PlanResourceAccess returns ErrForbidden for them.
func (s *Service) PlanResourceAccesses(
	ctx context.Context,
	actor Principal,
	workspaceID WorkspaceID,
	permissions []Permission,
) (map[Permission]ResourceAccessPlan, error) {
	return s.planResourceAccesses(ctx, s.db, actor, workspaceID, permissions)
}

// PlanResourceAccessesInTx resolves several permission plans inside the
// caller's transaction, sharing the credential, feature, membership and
// role-graph reads with the same semantics as PlanResourceAccesses.
func (s *Service) PlanResourceAccessesInTx(
	ctx context.Context,
	tx *sql.Tx,
	actor Principal,
	workspaceID WorkspaceID,
	permissions []Permission,
) (map[Permission]ResourceAccessPlan, error) {
	return s.planResourceAccesses(ctx, tx, actor, workspaceID, permissions)
}

func (s *Service) planResourceAccesses(
	ctx context.Context,
	q rowQueryer,
	actor Principal,
	workspaceID WorkspaceID,
	permissions []Permission,
) (map[Permission]ResourceAccessPlan, error) {
	plans := make(map[Permission]ResourceAccessPlan, len(permissions))
	if actor.WorkspaceID != workspaceID || actor.UserID == 0 {
		return plans, nil
	}
	requested := make([]Permission, 0, len(permissions))
	seen := make(map[Permission]bool, len(permissions))
	for _, permission := range permissions {
		if permission == "" || seen[permission] {
			continue
		}
		seen[permission] = true
		requested = append(requested, permission)
	}
	if len(requested) == 0 {
		return plans, nil
	}
	allowed := make(map[Permission]bool, len(requested))
	var sessionAllowed *bool
	featureAllowed := make(map[string]bool)
	for _, permission := range requested {
		var ok bool
		var err error
		if actor.TokenKind == "" {
			if sessionAllowed == nil {
				allowedValue, credentialErr := s.checkCredentialAccess(ctx, q, actor, permission)
				if credentialErr != nil {
					return plans, credentialErr
				}
				sessionAllowed = &allowedValue
			}
			ok = *sessionAllowed
		} else {
			ok, err = s.checkCredentialAccess(ctx, q, actor, permission)
			if err != nil {
				return plans, err
			}
		}
		if !ok {
			continue
		}
		if feature := featureForPermission(permission); feature != "" {
			available, known := featureAllowed[feature]
			if !known {
				available, err = s.featureAvailable(ctx, q, workspaceID, feature)
				if err != nil {
					return plans, err
				}
				featureAllowed[feature] = available
			}
			if !available {
				continue
			}
		}
		allowed[permission] = true
	}
	if len(allowed) == 0 {
		return plans, nil
	}
	var memberID MemberID
	var role Role
	err := s.queryRow(ctx, q, `
		SELECT m.id, m.role FROM workspace_members m
		WHERE m.workspace_id = ? AND m.user_id = ?
		AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = m.workspace_id)
	`, workspaceID, actor.UserID).Scan(&memberID, &role)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return plans, nil
		}
		return plans, err
	}
	if role == Owner || role == Admin {
		granted, err := s.workspaceMemberPermissions(ctx, q, workspaceID, memberID, role)
		if err != nil {
			return plans, err
		}
		for permission := range allowed {
			if granted[permission] {
				plans[permission] = ResourceAccessPlan{UserID: actor.UserID, Grants: [][]RoleCondition{nil}}
			}
		}
		return plans, nil
	}
	if !validRole(role) {
		return plans, nil
	}
	roleIDs, err := s.memberWorkspaceRoleIDs(ctx, q, workspaceID, memberID)
	if err != nil {
		return plans, err
	}
	if len(roleIDs) == 0 {
		return plans, nil
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, q, workspaceID)
	if err != nil {
		return plans, err
	}
	grants, err := effectiveWorkspaceRoleGrants(graph, roleIDs)
	if err != nil {
		return plans, err
	}
	catalog := s.roleCatalog()
	for _, grant := range grants {
		if !allowed[grant.Permission] || !supportedGrantConditions(grant, catalog) {
			continue
		}
		plan := plans[grant.Permission]
		plan.UserID = actor.UserID
		plan.Grants = append(plan.Grants, grant.Conditions)
		plans[grant.Permission] = plan
	}
	return plans, nil
}
