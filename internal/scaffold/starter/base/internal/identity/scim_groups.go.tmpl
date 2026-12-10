package identity

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

func (s *Service) reactivateSCIMUser(ctx context.Context, tx *sql.Tx, actor Principal, userID UserID, now time.Time) error {
	var roleID WorkspaceRoleID
	if err := s.queryRow(ctx, tx, `SELECT default_role_id FROM scim_workspace_settings WHERE workspace_id = ? AND default_role_id IS NOT NULL`, actor.WorkspaceID).Scan(&roleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}
		return err
	}
	if _, err := s.invitationRoleAccess(ctx, tx, actor, Member, []WorkspaceRoleID{roleID}); err != nil {
		if errors.Is(err, ErrInvalidRole) {
			return ErrForbidden
		}
		return err
	}
	if err := s.admitManagedWorkspaceGrowth(ctx, tx, actor.WorkspaceID, 0, 1); err != nil {
		return err
	}
	var memberID MemberID
	if err := s.queryRow(ctx, tx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, actor.WorkspaceID, userID, Member, timestamp(now)).Scan(&memberID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`, actor.WorkspaceID, memberID, roleID); err != nil {
		return err
	}
	_, err := s.exec(ctx, tx, `UPDATE scim_users SET role = ? WHERE workspace_id = ? AND user_id = ?`, Member, actor.WorkspaceID, userID)
	return err
}

func (s *Service) listSCIMRoleGroups(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID) ([]SCIMGroup, error) {
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT id FROM workspace_roles WHERE workspace_id = ? ORDER BY id`), workspaceID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	groups := make([]SCIMGroup, 0, len(ids)+1)
	for _, id := range append([]string{string(Admin)}, ids...) {
		group, err := s.getSCIMRoleGroup(ctx, tx, workspaceID, id)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

func (s *Service) getSCIMRoleGroup(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID, groupID string) (SCIMGroup, error) {
	group := SCIMGroup{ID: groupID, Members: []string{}}
	var rows *sql.Rows
	var err error
	if groupID == string(Admin) {
		group.DisplayName, group.Role = string(Admin), Admin
		err = s.queryRow(ctx, tx, `SELECT version FROM scim_groups WHERE workspace_id = ? AND role = ?`, workspaceID, Admin).Scan(&group.Version)
		if err == nil {
			rows, err = tx.QueryContext(ctx, s.bind(`SELECT s.user_id FROM scim_users s JOIN workspace_members m ON m.workspace_id = s.workspace_id AND m.user_id = s.user_id WHERE s.workspace_id = ? AND s.active = TRUE AND m.role = ? ORDER BY s.user_id`), workspaceID, Admin)
		}
	} else {
		err = s.queryRow(ctx, tx, `SELECT r.name, COALESCE(v.revision, 0) + 1 FROM workspace_roles r LEFT JOIN workspace_role_revisions v ON v.workspace_id = r.workspace_id WHERE r.workspace_id = ? AND r.id = ?`, workspaceID, groupID).Scan(&group.DisplayName, &group.Version)
		if err == nil {
			rows, err = tx.QueryContext(ctx, s.bind(`SELECT s.user_id FROM scim_users s JOIN workspace_members m ON m.workspace_id = s.workspace_id AND m.user_id = s.user_id JOIN workspace_role_assignments a ON a.workspace_id = m.workspace_id AND a.member_id = m.id WHERE s.workspace_id = ? AND s.active = TRUE AND a.role_id = ? ORDER BY s.user_id`), workspaceID, groupID)
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return SCIMGroup{}, ErrSCIMNotFound
	}
	if err != nil {
		return SCIMGroup{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var userID UserID
		if err := rows.Scan(&userID); err != nil {
			return SCIMGroup{}, err
		}
		group.Members = append(group.Members, userID.String())
	}
	return group, rows.Err()
}

func (s *Service) patchSCIMRoleGroup(ctx context.Context, actor Principal, groupID string, operations []SCIMGroupOperation, version int64, audit AuditContext) (SCIMGroup, error) {
	if version < 1 || len(operations) == 0 {
		return SCIMGroup{}, ErrSCIMInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return SCIMGroup{}, err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return SCIMGroup{}, err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, SCIMManage)
	if err != nil {
		return SCIMGroup{}, err
	}
	group, err := s.getSCIMRoleGroup(ctx, tx, actor.WorkspaceID, groupID)
	if err != nil {
		return SCIMGroup{}, err
	}
	adminGroup := groupID == string(Admin)
	currentVersion := group.Version
	if !adminGroup {
		// The ownership lock has already advanced the shared role revision.
		currentVersion--
	}
	if currentVersion != version {
		return SCIMGroup{}, ErrSCIMPrecondition
	}
	if adminGroup {
		if current.Role != Owner {
			return SCIMGroup{}, ErrForbidden
		}
		if _, err := s.invitationRoleAccess(ctx, tx, current, Admin, nil); err != nil {
			return SCIMGroup{}, err
		}
	} else if _, err := s.invitationRoleAccess(ctx, tx, current, Member, []WorkspaceRoleID{WorkspaceRoleID(groupID)}); err != nil {
		return SCIMGroup{}, err
	}
	now := s.now().UTC()
	changed := false
	for _, operation := range operations {
		op := strings.ToLower(strings.TrimSpace(operation.Operation))
		if (op != "add" && op != "remove") || len(operation.Members) == 0 {
			return SCIMGroup{}, ErrSCIMInvalid
		}
		for _, resourceID := range operation.Members {
			userID, err := parseSCIMUserID(resourceID)
			if err != nil {
				return SCIMGroup{}, err
			}
			var memberID MemberID
			var targetRole Role
			err = s.queryRow(ctx, tx, `SELECT m.id, m.role FROM scim_users u JOIN workspace_members m ON m.workspace_id = u.workspace_id AND m.user_id = u.user_id WHERE u.workspace_id = ? AND u.user_id = ? AND u.active = TRUE`, actor.WorkspaceID, userID).Scan(&memberID, &targetRole)
			if errors.Is(err, sql.ErrNoRows) {
				return SCIMGroup{}, ErrSCIMNotFound
			}
			if err != nil {
				return SCIMGroup{}, err
			}
			if targetRole == Owner {
				return SCIMGroup{}, ErrLastOwner
			}
			if targetRole == Admin && current.Role != Owner {
				return SCIMGroup{}, ErrForbidden
			}
			if current.Role != Owner && current.Role != Admin && userID == current.UserID {
				return SCIMGroup{}, ErrForbidden
			}
			roles, err := s.memberWorkspaceRoleIDs(ctx, tx, actor.WorkspaceID, memberID)
			if err != nil {
				return SCIMGroup{}, err
			}
			if len(roles) != 0 {
				if _, err := s.invitationRoleAccess(ctx, tx, current, Member, roles); err != nil {
					return SCIMGroup{}, err
				}
			}
			var result sql.Result
			if adminGroup {
				newRole := Member
				if op == "add" {
					newRole = Admin
				}
				if (op == "add" && targetRole == Admin) || (op == "remove" && targetRole != Admin) {
					continue
				}
				result, err = s.exec(ctx, tx, `UPDATE workspace_members SET role = ?, management_role_revision = management_role_revision + 1 WHERE workspace_id = ? AND id = ?`, newRole, actor.WorkspaceID, memberID)
				if err == nil {
					_, err = s.exec(ctx, tx, `UPDATE scim_users SET role = ? WHERE workspace_id = ? AND user_id = ?`, newRole, actor.WorkspaceID, userID)
				}
			} else if op == "add" {
				result, err = s.exec(ctx, tx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?) ON CONFLICT(workspace_id, member_id, role_id) DO NOTHING`, actor.WorkspaceID, memberID, groupID)
			} else {
				result, err = s.exec(ctx, tx, `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = ? AND role_id = ?`, actor.WorkspaceID, memberID, groupID)
			}
			if err != nil {
				return SCIMGroup{}, err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return SCIMGroup{}, err
			}
			if count == 0 {
				continue
			}
			changed = true
			if _, err := s.exec(ctx, tx, `UPDATE scim_users SET version = version + 1, updated_at = ? WHERE workspace_id = ? AND user_id = ?`, timestamp(now), actor.WorkspaceID, userID); err != nil {
				return SCIMGroup{}, err
			}
			event := "scim.group.member.added"
			if op == "remove" {
				event = "scim.group.member.removed"
			}
			if err := s.audit(ctx, tx, AuditEvent{EventType: event, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "user", TargetKey: int64(userID), Action: "scim.group.member." + op, Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"group_id": groupID}), CreatedAt: now}); err != nil {
				return SCIMGroup{}, err
			}
		}
	}
	if changed && adminGroup {
		if err := s.bumpSCIMGroupVersions(ctx, tx, actor.WorkspaceID, Admin); err != nil {
			return SCIMGroup{}, err
		}
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "scim.group.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "scim_group", Action: "scim.group.update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"group_id": groupID}), CreatedAt: now}); err != nil {
		return SCIMGroup{}, err
	}
	updated, err := s.getSCIMRoleGroup(ctx, tx, actor.WorkspaceID, groupID)
	if err != nil {
		return SCIMGroup{}, err
	}
	if err := tx.Commit(); err != nil {
		return SCIMGroup{}, err
	}
	return updated, nil
}
