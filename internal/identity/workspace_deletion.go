package identity

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var (
	ErrWorkspaceDeletionRoot    = errors.New("an unmanaged workspace cannot be deleted")
	ErrWorkspaceDeletionChanged = errors.New("workspace deletion consequences changed")
)

type WorkspaceDeletionPreview struct {
	WorkspaceID      WorkspaceID
	WorkspaceName    string
	ManagerID        WorkspaceID
	ManagerName      string
	DirectChildren   []WorkspaceSummary
	RecoveryDeadline time.Time
	ScheduledAt      *time.Time
	ConsequenceToken string
	AffectedControls []string
	ControlDetails   []WorkspaceDeletionControl
}

type deletionChild struct {
	WorkspaceSummary
	Grants  string
	Deleted bool
}

type deletionSnapshot struct {
	Actor             UserID
	ActorMemberID     MemberID
	ActorRoleRevision int64
	WorkspaceID       WorkspaceID
	WorkspaceName     string
	ManagerID         WorkspaceID
	ManagerName       string
	Grants            string
	Allowed           ManagementGrants
	Children          []deletionChild
	Controls          []deletionControlState
	Connections       []deletionConnectionState
	SourceSettings    []deletionConnectionState
	ControlRevisions  []deletionControlRevision
}

func (s *Service) deletionOwner(ctx context.Context, tx *sql.Tx, actor Principal) error {
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, WorkspaceDelete)
	if err != nil {
		return err
	}
	if current.Role != Owner {
		return ErrForbidden
	}
	return nil
}

func (s *Service) deletionLock(ctx context.Context, tx *sql.Tx, workspace WorkspaceID) error {
	if err := s.lockOwnershipWorkspace(ctx, tx, workspace); err != nil {
		return err
	}
	return s.lockManagedGrantGraph(ctx, tx)
}

func (s *Service) deletionSnapshot(ctx context.Context, tx *sql.Tx, actor Principal) (deletionSnapshot, error) {
	v := deletionSnapshot{Actor: actor.UserID, WorkspaceID: actor.WorkspaceID}
	if err := s.queryRow(ctx, tx, `SELECT id, management_role_revision FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID).Scan(&v.ActorMemberID, &v.ActorRoleRevision); err != nil {
		return v, err
	}
	if err := s.queryRow(ctx, tx, `SELECT name FROM workspaces WHERE id = ?`, actor.WorkspaceID).Scan(&v.WorkspaceName); err != nil {
		return v, err
	}
	err := s.queryRow(ctx, tx, `SELECT r.managing_workspace_id, w.name, r.grants FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.managing_workspace_id WHERE r.workspace_id = ?`, actor.WorkspaceID).Scan(&v.ManagerID, &v.ManagerName, &v.Grants)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return v, err
	}
	if v.ManagerID != 0 {
		parentGrants, err := decodeManagementGrants(v.Grants)
		if err != nil {
			return v, err
		}
		allowed, err := s.managementDelegation(ctx, tx, v.ManagerID)
		if err != nil {
			return v, err
		}
		parentGrants = parentGrants.intersect(allowed)
		v.Allowed = ManagementGrants{
			Limits:      ManagementRight{parentGrants.Limits.Exercise && parentGrants.Limits.Delegate, parentGrants.Limits.Exercise && parentGrants.Limits.Delegate},
			Features:    ManagementRight{parentGrants.Features.Exercise && parentGrants.Features.Delegate, parentGrants.Features.Exercise && parentGrants.Features.Delegate},
			Connections: ManagementRight{parentGrants.Connections.Exercise && parentGrants.Connections.Delegate, parentGrants.Connections.Exercise && parentGrants.Connections.Delegate},
		}
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT w.id, w.name, w.locale, r.grants, CASE WHEN d.workspace_id IS NULL THEN 0 ELSE 1 END FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.workspace_id LEFT JOIN managed_workspace_deletions d ON d.workspace_id = w.id WHERE r.managing_workspace_id = ? ORDER BY w.id`), actor.WorkspaceID)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var child deletionChild
		var deleted int
		if err := rows.Scan(&child.ID, &child.Name, &child.Locale, &child.Grants, &deleted); err != nil {
			return v, err
		}
		child.Deleted = deleted != 0
		v.Children = append(v.Children, child)
	}
	if err := rows.Err(); err != nil {
		return v, err
	}
	if err := rows.Close(); err != nil {
		return v, err
	}
	if v.ManagerID == 0 {
		return v, ErrWorkspaceDeletionRoot
	}
	if err := s.deletionConsequences(ctx, tx, actor, &v); err != nil {
		return v, err
	}
	return v, nil
}

func deletionToken(snapshot deletionSnapshot) string {
	data, _ := json.Marshal(snapshot)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Service) PreviewWorkspaceDeletion(ctx context.Context, actor Principal) (WorkspaceDeletionPreview, error) {
	var preview WorkspaceDeletionPreview
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return preview, err
	}
	defer tx.Rollback()
	if err = s.deletionLock(ctx, tx, actor.WorkspaceID); err != nil {
		return preview, err
	}
	if err = s.deletionOwner(ctx, tx, actor); err != nil {
		return preview, err
	}
	snapshot, err := s.deletionSnapshot(ctx, tx, actor)
	if err != nil {
		return preview, err
	}
	preview.WorkspaceID, preview.WorkspaceName, preview.ManagerID, preview.ManagerName = snapshot.WorkspaceID, snapshot.WorkspaceName, snapshot.ManagerID, snapshot.ManagerName
	preview.RecoveryDeadline = s.now().UTC().Add(30 * 24 * time.Hour)
	preview.ConsequenceToken, err = s.createDeletionReview(ctx, tx, actor, snapshot)
	if err != nil {
		return preview, err
	}
	for _, child := range snapshot.Children {
		if !child.Deleted {
			preview.DirectChildren = append(preview.DirectChildren, child.WorkspaceSummary)
		}
	}
	preview.ControlDetails = visibleDeletionControls(snapshot)
	for _, kind := range []string{"limits", "features", "connections", "authority"} {
		for _, control := range preview.ControlDetails {
			if control.Kind == kind {
				preview.AffectedControls = append(preview.AffectedControls, kind)
				break
			}
		}
	}
	var scheduled string
	err = s.queryRow(ctx, tx, `SELECT scheduled_at FROM managed_workspace_deletion_schedules WHERE workspace_id = ?`, actor.WorkspaceID).Scan(&scheduled)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return preview, err
	}
	if err == nil {
		at, err := parseTimestamp(scheduled)
		if err != nil {
			return preview, err
		}
		preview.ScheduledAt = &at
	}
	if err := tx.Commit(); err != nil {
		return preview, err
	}
	return preview, nil
}

func (s *Service) ScheduleWorkspaceDeletion(ctx context.Context, actor Principal, at time.Time, consequenceToken string, audit AuditContext) error {
	if !at.After(s.now().UTC()) {
		return ErrInvalidProfile
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.deletionLock(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	if err = s.deletionOwner(ctx, tx, actor); err != nil {
		return err
	}
	snapshot, err := s.deletionSnapshot(ctx, tx, actor)
	if err != nil {
		return err
	}
	if err := s.checkDeletionReview(ctx, tx, actor, consequenceToken, snapshot); err != nil {
		return err
	}
	if _, err = s.exec(ctx, tx, `INSERT INTO managed_workspace_deletion_schedules (workspace_id, requested_by_user_id, scheduled_at) VALUES (?, ?, ?) ON CONFLICT(workspace_id) DO UPDATE SET requested_by_user_id = excluded.requested_by_user_id, scheduled_at = excluded.scheduled_at, failure_notified_at = NULL`, actor.WorkspaceID, actor.UserID, timestamp(at)); err != nil {
		return err
	}
	if err = s.deletionAudit(ctx, tx, actor, "workspace.deletion_scheduled", audit); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) CancelWorkspaceDeletion(ctx context.Context, actor Principal, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.deletionLock(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	if err = s.deletionOwner(ctx, tx, actor); err != nil {
		return err
	}
	if _, err = s.exec(ctx, tx, `DELETE FROM managed_workspace_deletion_schedules WHERE workspace_id = ?`, actor.WorkspaceID); err != nil {
		return err
	}
	if err = s.deletionAudit(ctx, tx, actor, "workspace.deletion_canceled", audit); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) DeleteWorkspace(ctx context.Context, actor Principal, consequenceToken string, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.deletionLock(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	if err = s.deletionOwner(ctx, tx, actor); err != nil {
		return err
	}
	snapshot, err := s.deletionSnapshot(ctx, tx, actor)
	if err != nil {
		return err
	}
	if err := s.checkDeletionReview(ctx, tx, actor, consequenceToken, snapshot); err != nil {
		return err
	}
	if err = s.deleteWorkspaceInTx(ctx, tx, actor, snapshot, audit); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.workspaceDeletedEffect != nil {
		s.workspaceDeletedEffect(ctx, actor.WorkspaceID)
	}
	return nil
}

func (s *Service) deletionAudit(ctx context.Context, tx *sql.Tx, actor Principal, action string, audit AuditContext) error {
	return s.audit(ctx, tx, AuditEvent{EventType: action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace", TargetKey: int64(actor.WorkspaceID), Action: action, Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: s.now().UTC()})
}

func (s *Service) deleteWorkspaceInTx(ctx context.Context, tx *sql.Tx, actor Principal, snapshot deletionSnapshot, audit AuditContext) error {
	now := s.now().UTC()
	if s.workspaceDeleted != nil {
		if err := s.workspaceDeleted(ctx, tx, actor.WorkspaceID, now); err != nil {
			return err
		}
	}
	var creator sql.NullInt64
	err := s.queryRow(ctx, tx, `SELECT creator_user_id FROM workspace_creator_attributions WHERE workspace_id = ?`, actor.WorkspaceID).Scan(&creator)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if creator.Valid {
		if _, err := s.exec(ctx, tx, `UPDATE users SET email = email WHERE id = ?`, creator.Int64); err != nil {
			return err
		}
	}
	var manager, grants any
	if snapshot.ManagerID != 0 {
		manager, grants = snapshot.ManagerID, snapshot.Grants
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, original_grants, deleted_at, recovery_deadline) VALUES (?, ?, ?, ?, ?)`, actor.WorkspaceID, manager, grants, timestamp(now), timestamp(now.Add(30*24*time.Hour))); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_deletion_owners (workspace_id, user_id) SELECT workspace_id, user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`, actor.WorkspaceID, Owner); err != nil {
		return err
	}
	ownerNotice := "The workspace is available for recovery for 30 days. Its controls and connections are unavailable during recovery."
	if len(snapshot.Children) > 0 {
		ownerNotice += " Direct children were moved to the managing workspace."
	}
	if err := s.deletionNotifyOwners(ctx, tx, actor.WorkspaceID, true, "Workspace deleted", ownerNotice); err != nil {
		return err
	}
	for _, child := range snapshot.Children {
		if snapshot.ManagerID == 0 {
			continue
		}
		old, err := decodeManagementGrants(child.Grants)
		if err != nil {
			return err
		}
		next := old.intersect(snapshot.Allowed)
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET managing_workspace_id = ?, grants = ?, grants_revision = grants_revision + 1 WHERE workspace_id = ?`, snapshot.ManagerID, encodeManagementGrants(next), child.ID); err != nil {
			return err
		}
		if !child.Deleted {
			body := fmt.Sprintf("Your workspace is now managed by %s. Management authority: limits: %s; features: %s; connections: %s.", snapshot.ManagerName, deletionRight(next.Limits), deletionRight(next.Features), deletionRight(next.Connections))
			var limitsRemoved, featuresRemoved, featuresTransferred, connectionsRemoved bool
			for _, control := range snapshot.Controls {
				if control.Target != child.ID {
					continue
				}
				limitsRemoved = limitsRemoved || control.Kind == "limits" && control.Effect == "removed"
				featuresRemoved = featuresRemoved || control.Kind == "features" && control.Effect == "removed"
				featuresTransferred = featuresTransferred || control.Kind == "features" && control.Effect == "transferred"
			}
			for _, connection := range snapshot.Connections {
				connectionsRemoved = connectionsRemoved || connection.Target == child.ID && connection.Removed
			}
			if limitsRemoved {
				body += " Limits imposed by the deleted workspace were removed."
			}
			if featuresRemoved {
				body += " Feature restrictions imposed by the deleted workspace were removed."
			}
			if featuresTransferred {
				body += " Existing feature restrictions transferred to the new manager."
			}
			if connectionsRemoved {
				body += " Unauthorized managed connections were removed; review the effective email sender."
			}
			body += " Review your workspace management settings."
			if err := s.deletionNotifyOwners(ctx, tx, child.ID, false, "Management relationship changed", body); err != nil {
				return err
			}
		}
	}
	queries := []string{
		`UPDATE managed_workspace_invitations SET revoked_at = ?, secret_hash = NULL WHERE managing_workspace_id = ? AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL`,
		`UPDATE api_tokens SET revoked_at = ? WHERE workspace_id = ? AND revoked_at IS NULL`,
		`UPDATE scim_tokens SET revoked_at = ? WHERE workspace_id = ? AND revoked_at IS NULL`,
		`UPDATE oauth_tokens SET revoked_at = ? WHERE grant_id IN (SELECT id FROM oauth_grants WHERE workspace_id = ?) AND revoked_at IS NULL`,
		`UPDATE oauth_grants SET revoked_at = ? WHERE workspace_id = ? AND revoked_at IS NULL`,
	}
	for _, query := range queries {
		if _, err := s.exec(ctx, tx, query, timestamp(now), actor.WorkspaceID); err != nil {
			return err
		}
	}
	for _, query := range []string{
		`DELETE FROM management_preset_invitation_offers WHERE invitation_id IN (SELECT id FROM managed_workspace_invitations WHERE managing_workspace_id = ?)`,
		`DELETE FROM management_preset_invitation_reviews WHERE managing_workspace_id = ?`,
		`DELETE FROM managed_workspace_invitation_handoffs WHERE invitation_id IN (SELECT id FROM managed_workspace_invitations WHERE managing_workspace_id = ?)`,
		`DELETE FROM managed_workspace_invitation_verifications WHERE invitation_id IN (SELECT id FROM managed_workspace_invitations WHERE managing_workspace_id = ?)`,
		`DELETE FROM managed_workspace_deletion_schedules WHERE workspace_id = ?`,
	} {
		if _, err := s.exec(ctx, tx, query, actor.WorkspaceID); err != nil {
			return err
		}
	}
	if _, err := s.exec(ctx, tx, `UPDATE files SET writer_fenced = 1 WHERE workspace_id = ? AND status = 'pending'`, actor.WorkspaceID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE public_intake_links SET token_hash = NULL, encrypted_token = NULL, token_key_version = NULL WHERE workspace_id = ?`, actor.WorkspaceID); err != nil {
		return err
	}
	needsCheck, err := s.RemoveUnauthorizedManagedEmailInTx(ctx, tx)
	if err != nil {
		return err
	}
	if needsCheck {
		s.deletionFallbackNotice(ctx, tx, snapshot.ManagerID)
	}
	return s.deletionAudit(ctx, tx, actor, "workspace.deleted", audit)
}

func (s *Service) deletionFallbackNotice(ctx context.Context, tx *sql.Tx, manager WorkspaceID) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT deletion_fallback_notice`); err != nil {
		return
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`), manager, Owner)
	var owners []UserID
	if err == nil {
		for rows.Next() {
			var owner UserID
			if err = rows.Scan(&owner); err != nil {
				break
			}
			owners = append(owners, owner)
		}
		if err == nil {
			err = rows.Err()
		}
		if closeErr := rows.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		_, _ = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT deletion_fallback_notice`)
	} else {
		for _, owner := range owners {
			s.managedEmailFallbackNoticeInTx(ctx, tx, owner, manager, true)
		}
	}
	_, _ = tx.ExecContext(ctx, `RELEASE SAVEPOINT deletion_fallback_notice`)
}

func (s *Service) deletionNotifyOwners(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, accountNotification bool, title, body string) error {
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ? ORDER BY user_id`), workspace, Owner)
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
	notificationWorkspace := workspace
	if accountNotification {
		notificationWorkspace = 0
	}
	for _, owner := range owners {
		if _, err := s.CreateNotificationInTx(ctx, tx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: owner, WorkspaceID: notificationWorkspace, NotificationType: "managed_workspace", Title: title, Body: body}, AuditContext{}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ProcessScheduledWorkspaceDeletions(ctx context.Context) error {
	const batchSize = 100
	due := timestamp(s.now().UTC())
	var last WorkspaceID
	var failures error
	for {
		rows, err := s.db.QueryContext(ctx, s.bind(`SELECT workspace_id FROM managed_workspace_deletion_schedules WHERE scheduled_at <= ? AND workspace_id > ? ORDER BY workspace_id LIMIT ?`), due, last, batchSize)
		if err != nil {
			return errors.Join(failures, err)
		}
		var workspaces []WorkspaceID
		for rows.Next() {
			var id WorkspaceID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return errors.Join(failures, err)
			}
			workspaces = append(workspaces, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return errors.Join(failures, err)
		}
		if err := rows.Close(); err != nil {
			return errors.Join(failures, err)
		}
		for _, workspace := range workspaces {
			if err := s.processScheduledWorkspaceDeletion(ctx, workspace); err != nil {
				failures = errors.Join(failures, fmt.Errorf("workspace %s: %w", workspace, err))
				if ctx.Err() == nil {
					if noticeErr := s.notifyScheduledWorkspaceDeletionFailure(ctx, workspace); noticeErr != nil {
						failures = errors.Join(failures, fmt.Errorf("workspace %s failure notice: %w", workspace, noticeErr))
					}
				}
			}
		}
		if len(workspaces) < batchSize {
			return failures
		}
		last = workspaces[len(workspaces)-1]
	}
}

func (s *Service) notifyScheduledWorkspaceDeletionFailure(ctx context.Context, workspace WorkspaceID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_deletion_schedules SET failure_notified_at = ? WHERE workspace_id = ? AND scheduled_at <= ? AND failure_notified_at IS NULL`, timestamp(s.now().UTC()), workspace, timestamp(s.now().UTC()))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return tx.Commit()
	}
	if err := s.deletionNotifyOwners(ctx, tx, workspace, false, "Scheduled deletion needs attention", "The scheduled deletion could not be completed. It will be retried; review or cancel the schedule in workspace settings."); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) processScheduledWorkspaceDeletion(ctx context.Context, workspace WorkspaceID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.deletionLock(ctx, tx, workspace); err != nil {
		return err
	}
	var requester UserID
	err = s.queryRow(ctx, tx, `SELECT requested_by_user_id FROM managed_workspace_deletion_schedules WHERE workspace_id = ? AND scheduled_at <= ?`, workspace, timestamp(s.now().UTC())).Scan(&requester)
	if errors.Is(err, sql.ErrNoRows) {
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	actor := Principal{UserID: requester, WorkspaceID: workspace, AuthMethod: "system"}
	if err := s.deletionOwner(ctx, tx, actor); err != nil {
		if !errors.Is(err, ErrForbidden) && !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_deletion_schedules WHERE workspace_id = ?`, workspace); err != nil {
			return err
		}
		if err := s.deletionNotifyOwners(ctx, tx, workspace, false, "Scheduled deletion canceled", "The requester is no longer a workspace owner."); err != nil {
			return err
		}
		if err := s.deletionAudit(ctx, tx, actor, "workspace.deletion_canceled", AuditContext{}); err != nil {
			return err
		}
		return tx.Commit()
	}
	snapshot, err := s.deletionSnapshot(ctx, tx, actor)
	if err != nil {
		return err
	}
	if err := s.deleteWorkspaceInTx(ctx, tx, actor, snapshot, AuditContext{}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.workspaceDeletedEffect != nil {
		s.workspaceDeletedEffect(ctx, workspace)
	}
	return nil
}
