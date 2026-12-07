package identity

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
)

// SetSCIMDefaultRole configures the role assigned to newly provisioned users.
// An empty role clears the configuration.
func (s *Service) SetSCIMDefaultRole(ctx context.Context, actor Principal, roleID WorkspaceRoleID, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockInvitationRoles(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, SCIMManage)
	if err != nil {
		return err
	}
	if roleID != "" {
		if _, err := s.invitationRoleAccess(ctx, tx, current, Member, []WorkspaceRoleID{roleID}); err != nil {
			return err
		}
	}
	var value any
	if roleID != "" {
		value = string(roleID)
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO scim_workspace_settings (workspace_id, default_role_id) VALUES (?, ?) ON CONFLICT(workspace_id) DO UPDATE SET default_role_id = excluded.default_role_id`, actor.WorkspaceID, value); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "scim.default_role.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace", TargetKey: int64(actor.WorkspaceID), Action: "scim.default_role.update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"role_id": roleID}), CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}

// GetSCIMDefaultRole returns the configured role, if it still exists.
func (s *Service) GetSCIMDefaultRole(ctx context.Context, actor Principal) (WorkspaceRoleID, error) {
	if s.require(ctx, actor, SCIMManage) != nil {
		return "", ErrForbidden
	}
	var roleID WorkspaceRoleID
	err := s.queryRow(ctx, s.db, `SELECT r.id FROM scim_workspace_settings s JOIN workspace_roles r ON r.workspace_id = s.workspace_id AND r.id = s.default_role_id WHERE s.workspace_id = ?`, actor.WorkspaceID).Scan(&roleID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return roleID, err
}

func (s *Service) ListSCIMDefaultRoles(ctx context.Context, actor Principal) ([]WorkspaceRole, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, SCIMManage)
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

func (s *Service) createSCIMUser(ctx context.Context, actor Principal, input SCIMUserInput, audit AuditContext) (SCIMUser, error) {
	email, err := normalizeSCIMEmail(input.UserName, input.Email)
	if err != nil || strings.TrimSpace(input.DisplayName) != "" {
		return SCIMUser{}, ErrSCIMInvalid
	}
	externalID := strings.TrimSpace(input.ExternalID)
	if externalID == "." || externalID == ".." {
		return SCIMUser{}, ErrSCIMInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return SCIMUser{}, err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return SCIMUser{}, err
	}
	if err := s.lockInvitationRoles(ctx, tx, actor.WorkspaceID); err != nil {
		return SCIMUser{}, err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, SCIMManage)
	if err != nil {
		return SCIMUser{}, err
	}
	var roleID WorkspaceRoleID
	if err := s.queryRow(ctx, tx, `SELECT default_role_id FROM scim_workspace_settings WHERE workspace_id = ? AND default_role_id IS NOT NULL`, actor.WorkspaceID).Scan(&roleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SCIMUser{}, ErrForbidden
		}
		return SCIMUser{}, err
	}
	if _, err := s.invitationRoleAccess(ctx, tx, current, Member, []WorkspaceRoleID{roleID}); err != nil {
		if errors.Is(err, ErrInvalidRole) {
			return SCIMUser{}, ErrForbidden
		}
		return SCIMUser{}, err
	}
	var existing UserID
	err = s.queryRow(ctx, tx, `SELECT id FROM users WHERE lower(email) = ?`, email).Scan(&existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return SCIMUser{}, err
	}
	if err == nil {
		user, getErr := s.getSCIMUserTx(ctx, tx, actor.WorkspaceID, existing)
		if getErr == nil && (externalID == "" || externalID == user.ExternalID) {
			return user, tx.Commit()
		}
		if getErr != nil && !errors.Is(getErr, ErrSCIMNotFound) {
			return SCIMUser{}, getErr
		}
		return SCIMUser{}, ErrSCIMConflict
	}
	if externalID != "" {
		var exists int
		err := s.queryRow(ctx, tx, `SELECT 1 FROM scim_users WHERE workspace_id = ? AND external_id = ?`, actor.WorkspaceID, externalID).Scan(&exists)
		if err == nil {
			return SCIMUser{}, ErrSCIMConflict
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return SCIMUser{}, err
		}
	}
	if err := s.admitManagedWorkspaceGrowth(ctx, tx, actor.WorkspaceID, 0, 1); err != nil {
		if errors.Is(err, ErrManagedWorkspaceCapacityUncertain) {
			_ = tx.Rollback()
			return SCIMUser{}, s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		return SCIMUser{}, err
	}
	now := s.now().UTC()
	var userID UserID
	if err := s.queryRow(ctx, tx, `INSERT INTO users (email, password_hash, created_at) VALUES (?, NULL, ?) RETURNING id`, email, timestamp(now)).Scan(&userID); err != nil {
		return SCIMUser{}, err
	}
	if externalID == "" {
		externalID = userID.String()
	}
	var memberID MemberID
	if err := s.queryRow(ctx, tx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, actor.WorkspaceID, userID, Member, timestamp(now)).Scan(&memberID); err != nil {
		return SCIMUser{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`, actor.WorkspaceID, memberID, roleID); err != nil {
		return SCIMUser{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO scim_users (workspace_id, external_id, user_id, role, active, version, created_at, updated_at) VALUES (?, ?, ?, ?, TRUE, 1, ?, ?)`, actor.WorkspaceID, externalID, userID, Member, timestamp(now), timestamp(now)); err != nil {
		return SCIMUser{}, err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "scim.user.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "user", TargetKey: int64(userID), Action: "scim.user.create", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"role_id": roleID}), CreatedAt: now}); err != nil {
		return SCIMUser{}, err
	}
	user, err := s.getSCIMUserTx(ctx, tx, actor.WorkspaceID, userID)
	if err != nil {
		return SCIMUser{}, err
	}
	if err := tx.Commit(); err != nil {
		return SCIMUser{}, err
	}
	return user, nil
}
