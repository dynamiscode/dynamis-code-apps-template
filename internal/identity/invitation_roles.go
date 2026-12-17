package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
)

// invitationRoleSnapshot binds the offer to the complete inherited access graph.
func invitationRoleSnapshot(graph map[WorkspaceRoleID]WorkspaceRole, roles []WorkspaceRoleID) (string, error) {
	type access struct {
		Parents []WorkspaceRoleID
		Grants  []RoleGrant
	}
	visited := make(map[WorkspaceRoleID]access)
	var visit func(WorkspaceRoleID) error
	visit = func(id WorkspaceRoleID) error {
		if _, ok := visited[id]; ok {
			return nil
		}
		role, ok := graph[id]
		if !ok {
			return ErrInvalidRole
		}
		visited[id] = access{role.ParentIDs, role.Grants}
		for _, parent := range role.ParentIDs {
			if err := visit(parent); err != nil {
				return err
			}
		}
		return nil
	}
	if _, err := effectiveWorkspaceRoleGrants(graph, roles); err != nil {
		return "", err
	}
	for _, id := range roles {
		if err := visit(id); err != nil {
			return "", err
		}
	}
	return roleHash(visited)
}

func (s *Service) invitationRoleAccess(ctx context.Context, tx *sql.Tx, actor Principal, role Role, roles []WorkspaceRoleID) (string, error) {
	graph, err := s.loadWorkspaceRoleGraph(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return "", err
	}
	return s.invitationRoleAccessInGraph(ctx, tx, actor, role, roles, graph)
}

func (s *Service) invitationRoleAccessInGraph(ctx context.Context, tx *sql.Tx, actor Principal, role Role, roles []WorkspaceRoleID, graph map[WorkspaceRoleID]WorkspaceRole) (string, error) {
	if role != Admin && role != Member && role != Viewer {
		return "", ErrForbidden
	}
	if role == Admin && actor.Role != Owner {
		return "", ErrForbidden
	}
	if role != Admin && len(roles) == 0 {
		return "", ErrForbidden
	}
	seen := make(map[WorkspaceRoleID]bool, len(roles))
	for _, id := range roles {
		if id == "" || seen[id] {
			return "", ErrInvalidRole
		}
		seen[id] = true
	}
	snapshot, err := invitationRoleSnapshot(graph, roles)
	if err != nil {
		return "", err
	}
	if (actor.Role == Owner || actor.Role == Admin) && actor.TokenKind == "" && actor.TokenKey == 0 && actor.AuthMethod != "api_token" && actor.AuthMethod != "scim_token" {
		return snapshot, nil
	}
	if role == Admin {
		for permission, allowed := range permissionsForRole(Admin) {
			if allowed && !actor.Permissions[permission] {
				return "", ErrForbidden
			}
		}
		for _, entry := range s.roleCatalog() {
			if !actor.Permissions[entry.Permission] {
				return "", ErrForbidden
			}
		}
	}
	grants, err := effectiveWorkspaceRoleGrants(graph, roles)
	if err != nil {
		return "", err
	}
	var authority []RoleGrant
	if actor.Role == Owner || actor.Role == Admin {
		for permission, allowed := range actor.Permissions {
			if allowed {
				authority = append(authority, RoleGrant{Permission: permission})
			}
		}
	} else {
		var memberID MemberID
		if err := s.queryRow(ctx, tx, `SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID).Scan(&memberID); err != nil {
			return "", ErrForbidden
		}
		ids, err := s.memberWorkspaceRoleIDs(ctx, tx, actor.WorkspaceID, memberID)
		if err != nil {
			return "", err
		}
		own, err := effectiveWorkspaceRoleGrants(graph, ids)
		if err != nil {
			return "", err
		}
		for _, grant := range own {
			if actor.Permissions[grant.Permission] {
				authority = append(authority, grant)
			}
		}
	}
	if !roleGrantsCovered(grants, authority) {
		return "", ErrForbidden
	}
	return snapshot, nil
}

func (s *Service) lockInvitationRoles(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID) error {
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_revisions (workspace_id, revision) VALUES (?, 0) ON CONFLICT(workspace_id) DO NOTHING`, workspaceID); err != nil {
		return err
	}
	_, err := s.exec(ctx, tx, `UPDATE workspace_role_revisions SET revision = revision + 1 WHERE workspace_id = ?`, workspaceID)
	return err
}

func (s *Service) invitationOffer(ctx context.Context, tx *sql.Tx, invitationID InvitationID) ([]WorkspaceRoleID, string, UserID, Permission, error) {
	var raw, snapshot string
	var inviter UserID
	var issuerPermission Permission
	if err := s.queryRow(ctx, tx, `SELECT role_ids, role_snapshot, invited_by_user_id, issuer_permission FROM invitations WHERE id = ?`, invitationID).Scan(&raw, &snapshot, &inviter, &issuerPermission); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", 0, "", ErrInvalidInvitation
		}
		return nil, "", 0, "", err
	}
	if issuerPermission != "invitations:create" && issuerPermission != "invitations:resend" {
		return nil, "", 0, "", ErrInvalidInvitation
	}
	var roles []WorkspaceRoleID
	if json.Unmarshal([]byte(raw), &roles) != nil {
		return nil, "", 0, "", ErrInvalidInvitation
	}
	return roles, snapshot, inviter, issuerPermission, nil
}

// ListInvitationRoles lists roles the current invitation manager may offer.
func (s *Service) ListInvitationRoles(ctx context.Context, actor Principal) ([]WorkspaceRole, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "invitations:create")
	if err != nil {
		return nil, err
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	roles := make([]WorkspaceRole, 0, len(graph))
	for _, role := range graph {
		if _, err := s.invitationRoleAccessInGraph(ctx, tx, current, Member, []WorkspaceRoleID{role.ID}, graph); err == nil {
			roles = append(roles, role)
		} else if !errors.Is(err, ErrForbidden) {
			return nil, err
		}
	}
	sort.Slice(roles, func(i, j int) bool {
		if roles[i].Name == roles[j].Name {
			return roles[i].ID < roles[j].ID
		}
		return roles[i].Name < roles[j].Name
	})
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return roles, nil
}
