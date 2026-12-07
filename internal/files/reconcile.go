package files

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/sys/unix"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// reconcileReadyAccounting verifies immutable objects before trusting recorded usage.
func (s *Service) reconcileReadyAccounting(ctx context.Context) error {
	var after FileID
	var unresolved error
	type candidate struct {
		id        FileID
		workspace identity.WorkspaceID
		key       string
		digest    sql.NullString
		size      int64
		uncertain bool
	}
	for {
		rows, err := s.db.QueryContext(ctx, database.Rebind(s.driver, `SELECT id, workspace_id, object_key, sha256, size, accounting_uncertain FROM files WHERE status = 'ready' AND id > ? ORDER BY id LIMIT 64`), after)
		if err != nil {
			return errors.Join(unresolved, err)
		}
		var candidates []candidate
		for rows.Next() {
			var file candidate
			if err := rows.Scan(&file.id, &file.workspace, &file.key, &file.digest, &file.size, &file.uncertain); err != nil {
				rows.Close()
				return errors.Join(unresolved, err)
			}
			candidates = append(candidates, file)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return errors.Join(unresolved, err)
		}
		if len(candidates) == 0 {
			return unresolved
		}
		after = candidates[len(candidates)-1].id
		for _, file := range candidates {
			var revision int64
			if err := s.db.QueryRowContext(ctx, `SELECT revision FROM managed_workspace_capacity_revision WHERE id = 1`).Scan(&revision); err != nil {
				return errors.Join(unresolved, err)
			}
			var size int64
			var verifyErr error
			if !file.digest.Valid || file.digest.String == "" {
				verifyErr = identity.ErrManagedWorkspaceCapacityUncertain
			} else {
				reader, err := s.store.Get(ctx, file.key)
				if err != nil {
					verifyErr = err
				} else {
					hash := sha256.New()
					var readErr error
					size, readErr = io.Copy(hash, reader)
					verifyErr = errors.Join(readErr, reader.Close())
					if verifyErr == nil && hex.EncodeToString(hash.Sum(nil)) != file.digest.String {
						verifyErr = identity.ErrManagedWorkspaceCapacityUncertain
					}
				}
			}
			if verifyErr == nil && size == file.size && !file.uncertain {
				continue
			}
			err := func() error {
				tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
				if err != nil {
					return err
				}
				defer tx.Rollback()
				var lock sql.Result
				if verifyErr == nil {
					lock, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1 AND revision = ?`), revision)
				} else {
					lock, err = tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`)
				}
				if err != nil {
					return err
				}
				count, err := lock.RowsAffected()
				if err != nil {
					return err
				}
				if count == 0 && verifyErr == nil {
					verifyErr = identity.ErrManagedWorkspaceCapacityUncertain
					lock, err = tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`)
					if err != nil {
						return err
					}
					count, err = lock.RowsAffected()
				}
				if err != nil || count != 1 {
					return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err)
				}
				var result sql.Result
				if verifyErr != nil {
					result, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 1 WHERE id = ? AND workspace_id = ? AND object_key = ? AND status = 'ready' AND accounting_uncertain = 0`), file.id, file.workspace, file.key)
				} else {
					result, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET size = ?, accounting_uncertain = 0 WHERE id = ? AND workspace_id = ? AND object_key = ? AND sha256 = ? AND size = ? AND status = 'ready'`), size, file.id, file.workspace, file.key, file.digest.String, file.size)
				}
				if err != nil {
					return err
				}
				count, err = result.RowsAffected()
				if err != nil {
					return err
				}
				if count == 0 {
					if verifyErr == nil {
						return nil
					}
					missing, err := s.needsUncertaintyAudit(ctx, tx, file.id, file.workspace)
					if err != nil || !missing {
						return err
					}
				}
				event := identity.AuditEvent{EventType: "workspace.capacity.reconciled", AuthMethod: "system", WorkspaceID: file.workspace, TargetType: "file", TargetKey: int64(file.id), Action: "workspace.capacity.reconcile", Outcome: "success", Metadata: fmt.Sprintf(`{"retainedBytes":%d}`, size), CreatedAt: s.now().UTC()}
				if verifyErr != nil {
					event.EventType, event.Outcome, event.Metadata = "workspace.capacity.uncertain", "denied", `{"resource":"files"}`
					if err := tx.Commit(); err != nil {
						return err
					}
					return s.auth.RecordAudit(ctx, event)
				}
				if err := s.auth.RecordAuditInTx(ctx, tx, event); err != nil {
					return err
				}
				return tx.Commit()
			}()
			if err != nil || verifyErr != nil {
				cause := errors.Join(verifyErr, err)
				s.logger.ErrorContext(ctx, "file accounting reconciliation unresolved", "workspace_id", file.workspace.String(), "file_id", file.id.String(), "error", cause)
				unresolved = errors.Join(unresolved, fmt.Errorf("file %s accounting unresolved: %w", file.id.String(), cause))
			}
		}
	}
}

func (s *Service) reconcileUncertainReservations(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, object_key, size, status, updated_at, tracked_staging, writer_started, accounting_uncertain FROM files WHERE status IN ('pending', 'failed') AND cleaned_at IS NULL`)
	if err != nil {
		return err
	}
	type reservation struct {
		id                          FileID
		workspace                   identity.WorkspaceID
		key                         string
		size                        int64
		status                      FileStatus
		updated                     string
		tracked, started, uncertain bool
	}
	var reservations []reservation
	for rows.Next() {
		var file reservation
		if err := rows.Scan(&file.id, &file.workspace, &file.key, &file.size, &file.status, &file.updated, &file.tracked, &file.started, &file.uncertain); err != nil {
			rows.Close()
			return err
		}
		reservations = append(reservations, file)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var unresolved error
	for _, file := range reservations {
		err := func() error {
			var observed int64
			var release func()
			var inspectErr error
			if file.tracked {
				observed, release, inspectErr = s.store.InspectStage(ctx, file.key)
				if release != nil {
					defer release()
				}
			}
			updated, parseErr := time.Parse(time.RFC3339Nano, file.updated)
			active := parseErr == nil && file.status == Pending && file.started && updated.After(s.now().Add(-UploadLeaseDuration))
			if active && file.tracked && file.size >= 0 && !file.uncertain &&
				(errors.Is(inspectErr, unix.EWOULDBLOCK) || errors.Is(inspectErr, ErrNotSupported) || inspectErr == nil && observed <= file.size) {
				return nil
			}
			if errors.Is(inspectErr, ErrNotSupported) && !file.started && file.tracked && file.size >= 0 && !file.uncertain {
				return nil
			}
			if inspectErr != nil || !file.tracked {
				observed = file.size
			}
			uncertain := !file.tracked || file.started || file.size < 0 || inspectErr != nil || observed > file.size
			if !uncertain && !file.uncertain {
				return nil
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
			var result sql.Result
			if uncertain {
				result, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 1, size = CASE WHEN size < ? THEN ? ELSE size END WHERE id = ? AND workspace_id = ? AND status IN ('pending', 'failed') AND cleaned_at IS NULL`), observed, observed, file.id, file.workspace)
			} else {
				result, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 0 WHERE id = ? AND workspace_id = ? AND status = 'pending' AND writer_started = 0 AND tracked_staging = 1 AND size >= ? AND cleaned_at IS NULL`), file.id, file.workspace, observed)
			}
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil || count == 0 {
				return err
			}
			event := identity.AuditEvent{EventType: "workspace.capacity.reconciled", AuthMethod: "system", WorkspaceID: file.workspace, TargetType: "file", TargetKey: int64(file.id), Action: "workspace.capacity.reconcile", Outcome: "success", Metadata: `{"resource":"files"}`, CreatedAt: s.now().UTC()}
			if uncertain {
				event.EventType, event.Outcome = "workspace.capacity.uncertain", "denied"
				if file.uncertain && observed <= file.size {
					missing, err := s.needsUncertaintyAudit(ctx, tx, file.id, file.workspace)
					if err != nil || !missing {
						return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err)
					}
				}
			}
			if uncertain {
				if err := tx.Commit(); err != nil {
					return err
				}
				if err := s.auth.RecordAudit(ctx, event); err != nil {
					return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err)
				}
				return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, inspectErr)
			}
			if err := s.auth.RecordAuditInTx(ctx, tx, event); err != nil {
				return err
			}
			return tx.Commit()
		}()
		if err != nil {
			s.logger.ErrorContext(ctx, "file reservation accounting unresolved", "workspace_id", file.workspace.String(), "file_id", file.id.String(), "error", err)
			unresolved = errors.Join(unresolved, err)
		}
	}
	return unresolved
}

func (s *Service) needsUncertaintyAudit(ctx context.Context, tx *sql.Tx, fileID FileID, workspace identity.WorkspaceID) (bool, error) {
	var count int
	err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT COUNT(*) FROM files f WHERE f.id = ? AND f.workspace_id = ? AND f.accounting_uncertain = 1 AND NOT EXISTS (SELECT 1 FROM audit_events a WHERE a.workspace_id = f.workspace_id AND a.target_type = 'file' AND a.target_key = f.id AND a.event_type = 'workspace.capacity.uncertain')`), fileID, workspace).Scan(&count)
	return count != 0, err
}
