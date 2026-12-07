package files

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// CleanupExpiredWorkspaces fences and removes retained objects after irreversible cleanup starts.
// Rows and reservations remain when storage cannot prove removal or a writer is still active.
func (s *Service) CleanupExpiredWorkspaces(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT f.id, f.workspace_id FROM files f JOIN managed_workspace_deletions d ON d.workspace_id = f.workspace_id WHERE d.cleanup_started_at IS NOT NULL AND f.cleaned_at IS NULL ORDER BY f.id`)
	if err != nil {
		return err
	}
	type candidate struct {
		id        FileID
		workspace identity.WorkspaceID
	}
	var candidates []candidate
	for rows.Next() {
		var file candidate
		if err := rows.Scan(&file.id, &file.workspace); err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, file)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	var unresolved error
	for _, file := range candidates {
		if err := s.cleanupDeletedFile(ctx, file.workspace, file.id); err != nil {
			unresolved = errors.Join(unresolved, err)
		}
	}
	return unresolved
}

func (s *Service) cleanupDeletedFile(ctx context.Context, workspace identity.WorkspaceID, fileID FileID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		return err
	}
	var key string
	var tracked bool
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT f.object_key, f.tracked_staging FROM files f JOIN managed_workspace_deletions d ON d.workspace_id = f.workspace_id WHERE f.id = ? AND f.workspace_id = ? AND f.cleaned_at IS NULL AND d.cleanup_started_at IS NOT NULL`), fileID, workspace).Scan(&key, &tracked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET status = 'failed', outcome = COALESCE(outcome, 'failed') WHERE id = ? AND workspace_id = ? AND status = 'pending'`), fileID, workspace); err != nil {
		return err
	}
	released, err := s.releaseUnpublishedReservation(ctx, tx, fileID)
	if err != nil {
		return err
	}
	if released {
		return tx.Commit()
	}
	if !tracked {
		return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, ErrNotSupported)
	}
	if err := s.store.FenceAndDelete(ctx, key); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET status = 'failed', outcome = COALESCE(outcome, 'failed'), size = 0, cleaned_at = ?, accounting_uncertain = 0 WHERE id = ? AND workspace_id = ? AND cleaned_at IS NULL`), stamp(s.now()), fileID, workspace); err != nil {
		return err
	}
	return tx.Commit()
}
