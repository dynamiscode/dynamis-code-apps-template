package identity

import (
	"context"
	"database/sql"
	"errors"
)

// ResolveManagedWorkspaceGrants rechecks the owner, manager and grant chain at submission.
func (s *Service) ResolveManagedWorkspaceGrants(ctx context.Context, actor Principal, proposalID int64, approve bool, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, WorkspaceUpdate)
	if err != nil || current.Role != Owner {
		return ErrForbidden
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return err
	}
	var manager WorkspaceID
	var proposer UserID
	var encoded, snapshot string
	var revision, memberRevision int64
	var memberID MemberID
	err = s.queryRow(ctx, tx, `SELECT managing_workspace_id, proposed_by_user_id, proposer_member_id, proposer_role_revision, grants, grants_revision, authority_snapshot FROM managed_workspace_grant_proposals WHERE id = ? AND workspace_id = ? AND resolved_at IS NULL`, proposalID, actor.WorkspaceID).Scan(&manager, &proposer, &memberID, &memberRevision, &encoded, &revision, &snapshot)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrManagedGrantStale
	}
	if err != nil {
		return err
	}
	view, err := s.managedGrantView(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	if view.ManagingWorkspaceID != manager || view.Revision != revision {
		return ErrManagedGrantStale
	}
	grants, err := decodeManagementGrants(encoded)
	if err != nil {
		return err
	}
	currentSnapshot, err := s.managementRequestSnapshot(ctx, tx, manager, actor.WorkspaceID, view.Direct, grants)
	if err != nil {
		return err
	}
	if currentSnapshot != snapshot {
		return ErrManagedGrantStale
	}
	var role Role
	if err := s.queryRow(ctx, tx, `SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ? AND id = ? AND management_role_revision = ?`, manager, proposer, memberID, memberRevision).Scan(&role); err != nil || (role != Owner && role != Admin) {
		return ErrManagedGrantStale
	}
	allowed, err := s.managementDelegation(ctx, tx, manager)
	if err != nil {
		return err
	}
	if !grants.within(view.Direct.union(allowed)) {
		return ErrManagedGrantStale
	}
	now := s.now().UTC()
	outcome := "rejected"
	if approve {
		outcome = "approved"
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET grants = ?, grants_revision = grants_revision + 1 WHERE workspace_id = ?`, encoded, actor.WorkspaceID); err != nil {
			return err
		}
		needsCheck, err := s.RemoveUnauthorizedManagedEmailInTx(ctx, tx)
		if err != nil {
			return err
		}
		if needsCheck {
			s.managedEmailFallbackNoticeInTx(ctx, tx, proposer, manager, true)
		}
	} else {
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET grants_revision = grants_revision + 1 WHERE workspace_id = ?`, actor.WorkspaceID); err != nil {
			return err
		}
	}
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_grant_proposals SET resolved_at = ?, outcome = ? WHERE id = ? AND resolved_at IS NULL`, timestamp(now), outcome, proposalID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrManagedGrantStale
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "managed_workspace.grants_" + outcome, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: manager, TargetType: "workspace", TargetKey: int64(actor.WorkspaceID), Action: "managed_workspace.grants_" + outcome, Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"before": view.Direct, "requested": grants}), CreatedAt: now}); err != nil {
		return err
	}
	return tx.Commit()
}
