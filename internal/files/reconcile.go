package files

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// reconcileInvalidReadySizes repairs only sizes proven by an immutable object's recorded digest.
func (s *Service) reconcileInvalidReadySizes(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, object_key, sha256 FROM files WHERE status = 'ready' AND size < 0`)
	if err != nil {
		return err
	}
	type candidate struct {
		id        FileID
		workspace identity.WorkspaceID
		key       string
		digest    sql.NullString
	}
	var candidates []candidate
	for rows.Next() {
		var file candidate
		if err := rows.Scan(&file.id, &file.workspace, &file.key, &file.digest); err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, file)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var unresolved error
	for _, file := range candidates {
		err := func() error {
			if !file.digest.Valid || file.digest.String == "" {
				return identity.ErrManagedWorkspaceCapacityUncertain
			}
			reader, err := s.store.Get(ctx, file.key)
			if err != nil {
				return err
			}
			hash := sha256.New()
			size, readErr := io.Copy(hash, reader)
			if err := errors.Join(readErr, reader.Close()); err != nil {
				return err
			}
			if hex.EncodeToString(hash.Sum(nil)) != file.digest.String {
				return identity.ErrManagedWorkspaceCapacityUncertain
			}
			tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
			if err != nil {
				return err
			}
			defer tx.Rollback()
			lock, err := tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`)
			if err != nil {
				return err
			}
			if count, err := lock.RowsAffected(); err != nil || count != 1 {
				return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err)
			}
			result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET size = ? WHERE id = ? AND workspace_id = ? AND object_key = ? AND sha256 = ? AND status = 'ready' AND size < 0`), size, file.id, file.workspace, file.key, file.digest.String)
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil || count == 0 {
				return err
			}
			if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "workspace.capacity.reconciled", AuthMethod: "system", WorkspaceID: file.workspace, TargetType: "file", TargetKey: int64(file.id), Action: "workspace.capacity.reconcile", Outcome: "success", Metadata: fmt.Sprintf(`{"retainedBytes":%d}`, size), CreatedAt: s.now().UTC()}); err != nil {
				return err
			}
			return tx.Commit()
		}()
		if err != nil {
			s.logger.ErrorContext(ctx, "file accounting reconciliation unresolved", "workspace_id", file.workspace.String(), "file_id", file.id.String(), "error", err)
			unresolved = errors.Join(unresolved, fmt.Errorf("file %s accounting unresolved: %w", file.id.String(), err))
		}
	}
	return unresolved
}
