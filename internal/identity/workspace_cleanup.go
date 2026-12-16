package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrWorkspaceCleanupPending means a workspace still has retained data or dependencies.
var ErrWorkspaceCleanupPending = errors.New("workspace cleanup is not yet safe to finalize")

// FinalizeExpiredWorkspaceCleanup removes workspace records only after storage
// cleanup has proved that every writer is fenced and every object is gone.
func (s *Service) FinalizeExpiredWorkspaceCleanup(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, s.bind(`SELECT workspace_id FROM managed_workspace_deletions WHERE cleanup_started_at IS NOT NULL AND recovery_deadline <= ? ORDER BY workspace_id`), timestamp(s.now()))
	if err != nil {
		return err
	}
	var workspaces []WorkspaceID
	for rows.Next() {
		var workspace WorkspaceID
		if err := rows.Scan(&workspace); err != nil {
			rows.Close()
			return err
		}
		workspaces = append(workspaces, workspace)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	var result error
	for _, workspace := range workspaces {
		if err := s.finalizeWorkspaceCleanup(ctx, workspace); err != nil {
			result = errors.Join(result, fmt.Errorf("finalize workspace %s: %w", workspace.String(), err))
		}
	}
	return result
}

func (s *Service) finalizeWorkspaceCleanup(ctx context.Context, workspace WorkspaceID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		return err
	}
	var eligible int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ? AND cleanup_started_at IS NOT NULL AND recovery_deadline <= ?`, workspace, timestamp(s.now())).Scan(&eligible); err != nil {
		return err
	}
	if eligible == 0 {
		return nil
	}
	var blocked int
	if err := s.queryRow(ctx, tx, `SELECT
		(SELECT COUNT(*) FROM files WHERE workspace_id = ? AND (cleaned_at IS NULL OR status <> 'failed' OR size <> 0 OR accounting_uncertain <> 0)) +
		(SELECT COUNT(*) FROM managed_workspace_relationships WHERE managing_workspace_id = ?) +
		(SELECT COUNT(*) FROM managed_workspace_deletions WHERE original_manager_id = ? AND workspace_id <> ?)`, workspace, workspace, workspace, workspace).Scan(&blocked); err != nil {
		return err
	}
	if blocked != 0 {
		return ErrWorkspaceCleanupPending
	}
	if s.workspaceCleanupCheck != nil {
		if err := s.workspaceCleanupCheck(ctx, tx, workspace, s.now().UTC()); err != nil {
			return err
		}
	}
	for _, query := range []string{
		`UPDATE engagements SET agreement_file_id = NULL WHERE workspace_id = ?`,
		`DELETE FROM browser_file_operations WHERE file_id IN (SELECT id FROM files WHERE workspace_id = ?)`,
		`DELETE FROM file_version_lineage WHERE file_id IN (SELECT id FROM files WHERE workspace_id = ?)`,
		`DELETE FROM files WHERE workspace_id = ?`,
	} {
		if _, err := s.exec(ctx, tx, query, workspace); err != nil {
			return err
		}
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitations WHERE managing_workspace_id = ? OR accepted_workspace_id = ?`, workspace, workspace); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_deletions WHERE workspace_id = ?`, workspace); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspaces WHERE id = ?`, workspace); err != nil {
		return err
	}
	return tx.Commit()
}
