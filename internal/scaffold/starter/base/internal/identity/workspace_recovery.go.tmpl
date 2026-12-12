package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrWorkspaceRecoveryUnavailable = errors.New("workspace recovery is unavailable")

type RecoverableWorkspace struct {
	WorkspaceID       WorkspaceID
	WorkspaceName     string
	ManagerID         WorkspaceID
	ManagerName       string
	RecoveryDeadline  time.Time
	UnavailableReason string
}

func (s *Service) authorizeWorkspaceRecovery(ctx context.Context, q rowQueryer, actor Principal, permission Permission) error {
	if actor.UserID == 0 {
		return ErrForbidden
	}
	if actor.TokenKind == "" {
		if actor.sessionID == "" || !s.credentialAllows(ctx, q, actor, permission) {
			return ErrForbidden
		}
		return nil
	}
	if _, err := s.authorizePrincipal(ctx, q, actor, actor.WorkspaceID, permission); err != nil {
		return ErrForbidden
	}
	return nil
}

func (s *Service) recoverableWorkspace(ctx context.Context, q rowQueryer, actor Principal, workspace WorkspaceID) (RecoverableWorkspace, error) {
	var result RecoverableWorkspace
	var manager sql.NullInt64
	var deadline string
	var cleanup, managerCleanup, managerDeleted sql.NullString
	err := s.queryRow(ctx, q, `SELECT w.id, w.name, d.original_manager_id, COALESCE(m.name, ''), d.recovery_deadline, d.cleanup_started_at, md.deleted_at, md.cleanup_started_at
		FROM managed_workspace_deletions d JOIN managed_workspace_deletion_owners o ON o.workspace_id = d.workspace_id
		JOIN workspaces w ON w.id = d.workspace_id LEFT JOIN workspaces m ON m.id = d.original_manager_id
		LEFT JOIN managed_workspace_deletions md ON md.workspace_id = d.original_manager_id
		WHERE d.workspace_id = ? AND o.user_id = ?`, workspace, actor.UserID).Scan(&result.WorkspaceID, &result.WorkspaceName, &manager, &result.ManagerName, &deadline, &cleanup, &managerDeleted, &managerCleanup)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrNotFound
	}
	if err != nil {
		return result, err
	}
	if manager.Valid {
		result.ManagerID = WorkspaceID(manager.Int64)
	}
	result.RecoveryDeadline, err = parseTimestamp(deadline)
	if err != nil {
		return result, err
	}
	switch {
	case cleanup.Valid:
		result.UnavailableReason = "cleanup_started"
	case !s.now().UTC().Before(result.RecoveryDeadline):
		result.UnavailableReason = "expired"
	case !manager.Valid || result.ManagerName == "" || managerCleanup.Valid:
		result.UnavailableReason = "manager_removed"
	case managerDeleted.Valid:
		result.UnavailableReason = "manager_unavailable"
	}
	return result, nil
}

func (s *Service) ListRecoverableWorkspaces(ctx context.Context, actor Principal) ([]RecoverableWorkspace, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.authorizeWorkspaceRecovery(ctx, tx, actor, WorkspaceRead); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT workspace_id FROM managed_workspace_deletion_owners WHERE user_id = ? ORDER BY workspace_id`), actor.UserID)
	if err != nil {
		return nil, err
	}
	var ids []WorkspaceID
	for rows.Next() {
		var id WorkspaceID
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
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var workspaces []RecoverableWorkspace
	for _, id := range ids {
		workspace, err := s.recoverableWorkspace(ctx, tx, actor, id)
		if err != nil {
			return nil, err
		}
		workspaces = append(workspaces, workspace)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return workspaces, nil
}

func (s *Service) RestoreWorkspace(ctx context.Context, actor Principal, workspace WorkspaceID, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return err
	}
	if err := s.authorizeWorkspaceRecovery(ctx, tx, actor, WorkspaceUpdate); err != nil {
		return err
	}
	var creator sql.NullInt64
	if err := s.queryRow(ctx, tx, `SELECT creator_user_id FROM workspace_creator_attributions WHERE workspace_id = ?`, workspace).Scan(&creator); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if creator.Valid {
		if _, err := s.exec(ctx, tx, `UPDATE users SET email = email WHERE id = ?`, creator.Int64); err != nil {
			return err
		}
	}
	view, err := s.recoverableWorkspace(ctx, tx, actor, workspace)
	if err != nil {
		return err
	}
	if view.UnavailableReason != "" {
		return ErrWorkspaceRecoveryUnavailable
	}
	var encoded string
	if err := s.queryRow(ctx, tx, `SELECT original_grants FROM managed_workspace_deletions WHERE workspace_id = ?`, workspace).Scan(&encoded); err != nil {
		return err
	}
	grants, err := decodeManagementGrants(encoded)
	if err != nil {
		return err
	}
	allowed, err := s.managementDelegation(ctx, tx, view.ManagerID)
	if err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET managing_workspace_id = ?, grants = ?, grants_revision = grants_revision + 1 WHERE workspace_id = ?`, view.ManagerID, encodeManagementGrants(grants.intersect(allowed)), workspace); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_deletions WHERE workspace_id = ?`, workspace); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE files SET updated_at = ? WHERE workspace_id = ? AND status = 'pending' AND writer_fenced = 1`, timestamp(s.now().UTC()), workspace); err != nil {
		return err
	}
	needsFallbackCheck, err := s.RemoveUnauthorizedManagedEmailInTx(ctx, tx)
	if err != nil {
		return err
	}
	if needsFallbackCheck {
		rows, err := tx.QueryContext(ctx, s.bind(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`), view.ManagerID, Owner)
		if err != nil {
			return err
		}
		var owners []UserID
		for rows.Next() {
			var owner UserID
			if err := rows.Scan(&owner); err != nil {
				rows.Close()
				return err
			}
			owners = append(owners, owner)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, owner := range owners {
			s.managedEmailFallbackNoticeInTx(ctx, tx, owner, view.ManagerID, true)
		}
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.restored", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "workspace", TargetKey: int64(workspace), Action: "workspace.restore", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) WarnExpiringWorkspaceRecoveries(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return err
	}
	now := s.now().UTC()
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT d.workspace_id, o.user_id FROM managed_workspace_deletions d JOIN managed_workspace_deletion_owners o ON o.workspace_id = d.workspace_id WHERE d.cleanup_started_at IS NULL AND d.expiry_warned_at IS NULL AND d.recovery_deadline > ? AND d.recovery_deadline <= ? ORDER BY d.workspace_id, o.user_id`), timestamp(now), timestamp(now.Add(7*24*time.Hour)))
	if err != nil {
		return err
	}
	type recipient struct {
		workspace WorkspaceID
		user      UserID
	}
	var recipients []recipient
	for rows.Next() {
		var r recipient
		if err := rows.Scan(&r.workspace, &r.user); err != nil {
			rows.Close()
			return err
		}
		recipients = append(recipients, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, r := range recipients {
		_, err := s.CreateNotificationInTx(ctx, tx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: r.user, NotificationType: "workspace_recovery", Title: "Workspace recovery expires soon", Body: "A deleted workspace is approaching its recovery deadline. Open workspace recovery to review it."}, AuditContext{})
		if err != nil {
			return err
		}
	}
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_deletions SET expiry_warned_at = ? WHERE cleanup_started_at IS NULL AND expiry_warned_at IS NULL AND recovery_deadline > ? AND recovery_deadline <= ?`, timestamp(now), timestamp(now), timestamp(now.Add(7*24*time.Hour))); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) BeginExpiredWorkspaceCleanup(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return err
	}
	now := timestamp(s.now().UTC())
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_deletions SET cleanup_started_at = ? WHERE cleanup_started_at IS NULL AND recovery_deadline <= ?`, now, now); err != nil {
		return err
	}
	return tx.Commit()
}
