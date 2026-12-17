package identity

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Service) memberWorkspaceRoleIDs(ctx context.Context, queryer rowQueryer, workspaceID WorkspaceID, memberID MemberID) ([]WorkspaceRoleID, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT role_id FROM workspace_role_assignments
		WHERE workspace_id = ? AND member_id = ? ORDER BY role_id
	`), workspaceID, memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := []WorkspaceRoleID{}
	for rows.Next() {
		var roleID WorkspaceRoleID
		if err := rows.Scan(&roleID); err != nil {
			return nil, err
		}
		roles = append(roles, roleID)
	}
	return roles, rows.Err()
}

func (s *Service) workspaceMemberPermissions(ctx context.Context, queryer rowQueryer, workspaceID WorkspaceID, memberID MemberID, role Role) (map[Permission]bool, error) {
	if role == Owner || role == Admin {
		permissions := permissionsForRole(role)
		for _, entry := range s.roleCatalog() {
			permissions[entry.Permission] = true
		}
		return permissions, nil
	}
	if !validRole(role) {
		return nil, ErrForbidden
	}
	roleIDs, err := s.memberWorkspaceRoleIDs(ctx, queryer, workspaceID, memberID)
	if err != nil {
		return nil, err
	}
	permissions := make(map[Permission]bool)
	if len(roleIDs) == 0 {
		return permissions, nil
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, queryer, workspaceID)
	if err != nil {
		return nil, err
	}
	grants, err := effectiveWorkspaceRoleGrants(graph, roleIDs)
	if err != nil {
		return nil, err
	}
	for _, grant := range grants {
		if len(grant.Conditions) == 0 {
			permissions[grant.Permission] = true
		}
	}
	return permissions, nil
}

func (s *Service) ListMemberWorkspaceRoles(ctx context.Context, actor Principal, memberID MemberID) ([]WorkspaceRoleID, error) {
	if err := roleReadPermission(ctx, s, s.db, actor); err != nil {
		return nil, err
	}
	if _, err := s.AuthorizePrincipal(ctx, actor, actor.WorkspaceID, MembersRead); err != nil {
		return nil, err
	}
	var found MemberID
	if err := s.queryRow(ctx, s.db, `SELECT id FROM workspace_members WHERE workspace_id = ? AND id = ?`, actor.WorkspaceID, memberID).Scan(&found); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s.memberWorkspaceRoleIDs(ctx, s.db, actor.WorkspaceID, memberID)
}

func (s *Service) SetMemberWorkspaceRoles(ctx context.Context, actor Principal, memberID MemberID, roles []WorkspaceRoleID, audit AuditContext) (resultErr error) {
	concealedDenial := false
	defer func() {
		if concealedDenial || errors.Is(resultErr, ErrForbidden) {
			s.auditMembershipDenial(ctx, actor, "workspace_member", int64(memberID), "member.roles.change", audit)
		}
	}()
	seen := make(map[WorkspaceRoleID]bool, len(roles))
	for _, roleID := range roles {
		if roleID == "" || seen[roleID] {
			return ErrInvalidRole
		}
		seen[roleID] = true
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_revisions (workspace_id, revision) VALUES (?, 0) ON CONFLICT(workspace_id) DO NOTHING`, actor.WorkspaceID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE workspace_role_revisions SET revision = revision + 1 WHERE workspace_id = ?`, actor.WorkspaceID); err != nil {
		return err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, RolesAssign)
	if err != nil {
		return err
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	for _, roleID := range roles {
		if _, ok := graph[roleID]; !ok {
			return ErrInvalidRole
		}
	}
	admin := current.Role == Owner || current.Role == Admin
	restricted := !admin || current.TokenKind != "" || current.AuthMethod == "api_token" || current.AuthMethod == "scim_token"
	if restricted {
		grants, err := effectiveWorkspaceRoleGrants(graph, roles)
		if err != nil {
			return err
		}
		for _, grant := range grants {
			if !current.Permissions[grant.Permission] {
				return ErrForbidden
			}
		}
	}
	denyTarget := func(err error) error {
		concealedDenial = true
		if !current.Permissions[MembersRead] {
			return nil
		}
		return err
	}
	var targetUserID UserID
	var targetRole Role
	if err := s.queryRow(ctx, tx, `SELECT user_id, role FROM workspace_members WHERE workspace_id = ? AND id = ?`, actor.WorkspaceID, memberID).Scan(&targetUserID, &targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return denyTarget(ErrNotFound)
		}
		return err
	}
	oldRoles, err := s.memberWorkspaceRoleIDs(ctx, tx, actor.WorkspaceID, memberID)
	if err != nil {
		return err
	}
	if !admin && (targetRole == Owner || targetRole == Admin || targetUserID == current.UserID) {
		return denyTarget(ErrForbidden)
	}
	if restricted {
		grants, err := effectiveWorkspaceRoleGrants(graph, oldRoles)
		if err != nil {
			return err
		}
		for _, grant := range grants {
			if !current.Permissions[grant.Permission] {
				return denyTarget(ErrForbidden)
			}
		}
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = ?`, actor.WorkspaceID, memberID); err != nil {
		return err
	}
	for _, roleID := range roles {
		if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`, actor.WorkspaceID, memberID, roleID); err != nil {
			return err
		}
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "workspace.member.roles_changed", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "user", TargetKey: int64(targetUserID), Action: "member.roles.change",
		Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{"from": oldRoles, "to": roles}), CreatedAt: s.now().UTC(),
	}); err != nil {
		return err
	}
	return tx.Commit()
}
