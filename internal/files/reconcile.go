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
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func (s *Service) acquireReconciliationLease(ctx context.Context, scheduled bool) (string, error) {
	token, err := id.New()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	scheduleFlag := 0
	if scheduled {
		scheduleFlag = 1
	}
	lease, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET lease_token = ?, lease_until = ?, next_phase = 1 - next_phase, next_scan_at = CASE WHEN ? = 1 THEN ? ELSE next_scan_at END WHERE id = 1 AND (lease_until IS NULL OR lease_until <= ?) AND (? = 0 OR next_scan_at IS NULL OR next_scan_at <= ?)`), token, stamp(now.Add(2*time.Minute)), scheduleFlag, stamp(now.Add(time.Minute)), stamp(now), scheduleFlag, stamp(now))
	if err != nil {
		return "", err
	}
	if count, err := lease.RowsAffected(); err != nil || count == 0 {
		return "", err
	}
	return token, nil
}

func (s *Service) releaseReconciliationLease(ctx context.Context, token string) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_, _ = s.db.ExecContext(releaseCtx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET lease_token = NULL, lease_until = NULL WHERE id = 1 AND lease_token = ?`), token)
}

func (s *Service) advanceReconciliationCursor(ctx context.Context, token, column string, fileID FileID) error {
	result, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET `+column+` = ? WHERE id = 1 AND lease_token = ? AND lease_until > ?`), fileID, token, stamp(time.Now().UTC()))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrNotReady
	}
	return nil
}

// reconcileReadyAccounting verifies immutable objects before trusting recorded usage.
func (s *Service) reconcileReadyAccounting(ctx context.Context, token string) error {
	scanCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var readyAfter, flaggedAfter FileID
	var nextPhase int
	if err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT ready_after, flagged_after, next_phase FROM file_reconciliation_state WHERE id = 1 AND lease_token = ?`), token).Scan(&readyAfter, &flaggedAfter, &nextPhase); err != nil {
		return err
	}
	var unresolved error
	type candidate struct {
		id        FileID
		workspace identity.WorkspaceID
		key       string
		digest    sql.NullString
		size      int64
		confirmed bool
		writer    sql.NullString
		provider  sql.NullString
		uncertain bool
	}
	const scanBytes int64 = 16 << 20
	s3Store, isS3 := s.store.(*s3Store)
	processed := 0
	seen := make(map[FileID]struct{}, 4)
	phases := []struct {
		flagged bool
		after   FileID
		limit   int
	}{{true, flaggedAfter, 2}, {false, readyAfter, 4}}
	if nextPhase == 0 {
		phases[0], phases[1] = phases[1], phases[0]
	}
	for _, phase := range phases {
		remaining := 4 - processed
		if remaining <= 0 {
			break
		}
		if remaining < phase.limit {
			phase.limit = remaining
		}
		filter := ""
		if isS3 {
			filter = ` AND (storage_write_confirmed <> 1 OR writer_token IS NULL OR confirmed_object_key IS NULL OR confirmed_writer_token IS NULL OR confirmed_provider IS NULL OR confirmed_object_key <> object_key OR confirmed_writer_token <> writer_token OR confirmed_provider <> ? OR sha256 IS NULL OR sha256 = '')`
		}
		query := `SELECT id, workspace_id, object_key, sha256, size, accounting_uncertain, CASE WHEN storage_write_confirmed = 1 AND confirmed_object_key = object_key AND confirmed_writer_token = writer_token THEN 1 ELSE 0 END, writer_token, confirmed_provider FROM files WHERE status = 'ready' AND accounting_uncertain = ?` + filter + ` AND id > ? ORDER BY id LIMIT ?`
		flagValue := 0
		if phase.flagged {
			flagValue = 1
		}
		load := func(after FileID) ([]candidate, error) {
			args := []any{flagValue}
			if isS3 {
				args = append(args, s3Store.PublicationProvider())
			}
			args = append(args, after, phase.limit)
			rows, err := s.db.QueryContext(ctx, database.Rebind(s.driver, query), args...)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var candidates []candidate
			for rows.Next() {
				var file candidate
				if err := rows.Scan(&file.id, &file.workspace, &file.key, &file.digest, &file.size, &file.uncertain, &file.confirmed, &file.writer, &file.provider); err != nil {
					return nil, err
				}
				candidates = append(candidates, file)
			}
			return candidates, rows.Err()
		}
		candidates, err := load(phase.after)
		if err != nil {
			return errors.Join(unresolved, err)
		}
		if len(candidates) == 0 && phase.after != 0 {
			candidates, err = load(0)
			if err != nil {
				return errors.Join(unresolved, err)
			}
		}
		var estimated int64
		for index, file := range candidates {
			if err := scanCtx.Err(); err != nil {
				return errors.Join(unresolved, err)
			}
			if index > 0 && (estimated >= scanBytes || file.size > 0 && file.size > scanBytes-estimated) {
				break
			}
			previousEstimate := estimated
			if file.size > 0 {
				estimated += file.size
			}
			processed++
			column := "ready_after"
			if phase.flagged {
				column = "flagged_after"
			}
			advance := func() error {
				result, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET `+column+` = ? WHERE id = 1 AND lease_token = ? AND lease_until > ?`), file.id, token, stamp(time.Now().UTC()))
				if err != nil {
					return err
				}
				count, err := result.RowsAffected()
				if err != nil {
					return err
				}
				if count != 1 {
					return ErrNotReady
				}
				return nil
			}
			if _, ok := seen[file.id]; ok {
				processed--
				if err := advance(); err != nil {
					return errors.Join(unresolved, err)
				}
				continue
			}
			seen[file.id] = struct{}{}
			var revision int64
			if err := s.db.QueryRowContext(ctx, `SELECT revision FROM managed_workspace_capacity_revision WHERE id = 1`).Scan(&revision); err != nil {
				return errors.Join(unresolved, err)
			}
			size := file.size
			minimumSize := file.size
			var verifyErr error
			if isS3 && (!s3Store.ProvesSuccessfulPut() || !file.confirmed || !file.writer.Valid || file.writer.String == "" || !file.provider.Valid || file.provider.String != s3Store.PublicationProvider()) {
				verifyErr = errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, ErrNotSupported)
			} else if !file.digest.Valid || file.digest.String == "" {
				verifyErr = identity.ErrManagedWorkspaceCapacityUncertain
			} else if store, ok := s.store.(snapshotStore); ok {
				snapshot, err := store.openSnapshot(scanCtx, file.key)
				if err != nil {
					verifyErr = err
				} else {
					defer snapshot.close()
					offset, complete, scanErr := s.hashSnapshot(ctx, scanCtx, token, file.id, file.key, file.digest.String, snapshot, scanBytes-previousEstimate, &revision)
					size = snapshot.size
					estimated = max(estimated, previousEstimate+min(snapshot.size, scanBytes-previousEstimate))
					verifyErr = errors.Join(scanErr, snapshot.check())
					if errors.Is(scanErr, ErrSizeMismatch) {
						verifyErr = errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, scanErr)
					}
					if !complete && file.size >= 0 && offset > file.size {
						minimumSize = offset
					}
					if !complete && verifyErr == nil && (file.uncertain || size != file.size) {
						verifyErr = identity.ErrManagedWorkspaceCapacityUncertain
					}
					if !complete && verifyErr == nil {
						if err := advance(); err != nil {
							return errors.Join(unresolved, err)
						}
						continue
					}
				}
			} else {
				reader, err := s.store.Get(scanCtx, file.key)
				if err != nil {
					verifyErr = err
				} else {
					hash := sha256.New()
					maximum := scanBytes - previousEstimate + 1
					var readErr error
					size, readErr = io.Copy(hash, io.LimitReader(contextReader{ctx: scanCtx, reader: reader}, maximum))
					verifyErr = errors.Join(readErr, reader.Close())
					if size > file.size && file.size >= 0 {
						estimated += size - file.size
					}
					if verifyErr == nil && size == maximum && file.size >= 0 {
						minimumSize = size
					}
					if verifyErr == nil && (size == maximum || hex.EncodeToString(hash.Sum(nil)) != file.digest.String) {
						verifyErr = identity.ErrManagedWorkspaceCapacityUncertain
					}
				}
			}
			if verifyErr == nil && size == file.size && !file.uncertain {
				if err := advance(); err != nil {
					return errors.Join(unresolved, err)
				}
				continue
			}
			err := func() error {
				tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
				if err != nil {
					return err
				}
				defer tx.Rollback()
				lease, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET lease_until = lease_until WHERE id = 1 AND lease_token = ? AND lease_until > ?`), token, stamp(time.Now().UTC()))
				if err != nil {
					return err
				}
				if count, err := lease.RowsAffected(); err != nil || count != 1 {
					return errors.Join(ErrNotReady, err)
				}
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
					result, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 1, size = CASE WHEN size < ? THEN ? ELSE size END WHERE id = ? AND workspace_id = ? AND object_key = ? AND status = 'ready' AND (accounting_uncertain = 0 OR size < ?)`), minimumSize, minimumSize, file.id, file.workspace, file.key, minimumSize)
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
			if err := advance(); err != nil {
				return errors.Join(unresolved, err)
			}
		}
	}
	return unresolved
}

func (s *Service) reconcileUncertainReservations(ctx context.Context, token string) error {
	var after FileID
	if err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT reservation_after FROM file_reconciliation_state WHERE id = 1 AND lease_token = ?`), token).Scan(&after); err != nil {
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
	load := func(after FileID) ([]reservation, error) {
		rows, err := s.db.QueryContext(ctx, database.Rebind(s.driver, `SELECT id, workspace_id, object_key, size, status, updated_at, tracked_staging, writer_started, accounting_uncertain FROM files WHERE status IN ('pending', 'failed') AND cleaned_at IS NULL AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = files.workspace_id) AND id > ? ORDER BY id LIMIT 16`), after)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var reservations []reservation
		for rows.Next() {
			var file reservation
			if err := rows.Scan(&file.id, &file.workspace, &file.key, &file.size, &file.status, &file.updated, &file.tracked, &file.started, &file.uncertain); err != nil {
				return nil, err
			}
			reservations = append(reservations, file)
		}
		return reservations, rows.Err()
	}
	reservations, err := load(after)
	if err != nil {
		return err
	}
	if len(reservations) == 0 && after != 0 {
		reservations, err = load(0)
		if err != nil {
			return err
		}
	}
	var unresolved error
	for _, file := range reservations {
		if err := s.advanceReconciliationCursor(ctx, token, "reservation_after", file.id); err != nil {
			return errors.Join(unresolved, err)
		}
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
			lease, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET lease_until = lease_until WHERE id = 1 AND lease_token = ? AND lease_until > ?`), token, stamp(time.Now().UTC()))
			if err != nil {
				return err
			}
			if count, err := lease.RowsAffected(); err != nil || count != 1 {
				return errors.Join(ErrNotReady, err)
			}
			lock, err := tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`)
			if err != nil {
				return err
			}
			if count, err := lock.RowsAffected(); err != nil || count != 1 {
				return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err)
			}
			var deleted bool
			if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT EXISTS (SELECT 1 FROM managed_workspace_deletions WHERE workspace_id = ?)`), file.workspace).Scan(&deleted); err != nil {
				return err
			}
			if deleted {
				return nil
			}
			var result sql.Result
			if uncertain {
				result, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 1, size = CASE WHEN size < ? THEN ? ELSE size END WHERE id = ? AND workspace_id = ? AND status = ? AND updated_at = ? AND size = ? AND writer_started = CASE WHEN ? THEN 1 ELSE 0 END AND tracked_staging = CASE WHEN ? THEN 1 ELSE 0 END AND accounting_uncertain = CASE WHEN ? THEN 1 ELSE 0 END AND cleaned_at IS NULL`), observed, observed, file.id, file.workspace, file.status, file.updated, file.size, file.started, file.tracked, file.uncertain)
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

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
