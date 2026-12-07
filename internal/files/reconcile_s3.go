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

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// ReconcileConfirmedS3 verifies one confirmed, immutable S3 publication with bounded bandwidth.
func (s *Service) ReconcileConfirmedS3(ctx context.Context) error {
	store, ok := s.store.(*s3Store)
	if !ok {
		return nil
	}
	if !store.ProvesSuccessfulPut() {
		return errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, ErrNotSupported)
	}
	token, err := id.New()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	lease, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET s3_lease_token = ?, s3_lease_until = ? WHERE id = 1 AND (s3_lease_until IS NULL OR s3_lease_until <= ?)`), token, stamp(now.Add(2*time.Minute)), stamp(now))
	if err != nil {
		return err
	}
	if count, err := lease.RowsAffected(); err != nil || count == 0 {
		return err
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(releaseCtx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET s3_lease_token = NULL, s3_lease_until = NULL WHERE id = 1 AND s3_lease_token = ?`), token)
	}()
	var after FileID
	if err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT s3_after FROM file_reconciliation_state WHERE id = 1 AND s3_lease_token = ?`), token).Scan(&after); err != nil {
		return err
	}
	var fileID FileID
	var workspace identity.WorkspaceID
	var key, digest, writer string
	var recorded int64
	var uncertain bool
	query := `SELECT f.id, f.workspace_id, f.object_key, f.sha256, f.writer_token, f.size, f.accounting_uncertain FROM files f WHERE f.status = 'ready' AND f.storage_write_confirmed = 1 AND f.writer_token IS NOT NULL AND f.confirmed_object_key = f.object_key AND f.confirmed_writer_token = f.writer_token AND f.confirmed_provider = ? AND f.sha256 IS NOT NULL AND (f.size < 0 OR f.size >= ?) AND (f.accounting_uncertain = 1 OR NOT EXISTS (SELECT 1 FROM file_s3_verification v WHERE v.file_id = f.id AND v.object_key = f.object_key AND v.expected_digest = f.sha256 AND v.writer_token = f.writer_token AND v.provider = f.confirmed_provider AND v.verified_at > ?)) AND f.id > ? ORDER BY f.id LIMIT 1`
	load := func(after FileID) error {
		return s.db.QueryRowContext(ctx, database.Rebind(s.driver, query), store.PublicationProvider(), int64(16<<20), stamp(time.Now().Add(-24*time.Hour)), after).Scan(&fileID, &workspace, &key, &digest, &writer, &recorded, &uncertain)
	}
	err = load(after)
	if errors.Is(err, sql.ErrNoRows) && after != 0 {
		err = load(0)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET s3_after = ? WHERE id = 1 AND s3_lease_token = ? AND s3_lease_until > ?`), fileID, token, stamp(time.Now().UTC()))
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.Join(ErrNotReady, err)
	}
	if uncertain {
		if err := s.flagConfirmedS3Uncertain(ctx, token, fileID, workspace, key, digest, writer); err != nil {
			return err
		}
	}
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-workerCtx.Done():
				done <- nil
				return
			case <-ticker.C:
				err := s.renewS3Lease(workerCtx, token, time.Now().UTC())
				if err != nil {
					done <- err
					cancel()
					return
				}
			}
		}
	}()
	reader, err := s.store.Get(workerCtx, key)
	var size int64
	var hashValue string
	if err == nil {
		hash := sha256.New()
		size, err = io.Copy(hash, &pacedReader{ctx: workerCtx, reader: reader, window: time.Now()})
		err = errors.Join(err, reader.Close())
		hashValue = hex.EncodeToString(hash.Sum(nil))
	}
	cancel()
	err = errors.Join(err, <-done)
	if err != nil || hashValue != digest {
		cause := errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err)
		s.logger.ErrorContext(ctx, "confirmed S3 accounting remains uncertain", "workspace_id", workspace.String(), "file_id", fileID.String(), "error", cause)
		if ctx.Err() == nil {
			cause = errors.Join(cause, s.flagConfirmedS3Uncertain(ctx, token, fileID, workspace, key, digest, writer))
		}
		return cause
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	lease, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET s3_lease_until = s3_lease_until WHERE id = 1 AND s3_lease_token = ? AND s3_lease_until > ?`), token, stamp(time.Now().UTC()))
	if err != nil {
		return err
	}
	if count, err := lease.RowsAffected(); err != nil || count != 1 {
		return errors.Join(ErrNotReady, err)
	}
	if uncertain || size != recorded {
		if _, err := tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`); err != nil {
			return err
		}
		result, err = tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET size = ?, accounting_uncertain = 0 WHERE id = ? AND workspace_id = ? AND object_key = ? AND sha256 = ? AND writer_token = ? AND storage_write_confirmed = 1 AND confirmed_object_key = object_key AND confirmed_writer_token = writer_token AND confirmed_provider = ? AND status = 'ready' AND size = ?`), size, fileID, workspace, key, digest, writer, store.PublicationProvider(), recorded)
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil || count != 1 {
			return errors.Join(ErrNotReady, err)
		}
		event := identity.AuditEvent{EventType: "workspace.capacity.reconciled", AuthMethod: "system", WorkspaceID: workspace, TargetType: "file", TargetKey: int64(fileID), Action: "workspace.capacity.reconcile", Outcome: "success", Metadata: fmt.Sprintf(`{"retainedBytes":%d}`, size), CreatedAt: s.now().UTC()}
		if err := s.auth.RecordAuditInTx(ctx, tx, event); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO file_s3_verification (file_id, object_key, expected_digest, writer_token, provider, verified_at) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (file_id) DO UPDATE SET object_key = excluded.object_key, expected_digest = excluded.expected_digest, writer_token = excluded.writer_token, provider = excluded.provider, verified_at = excluded.verified_at`), fileID, key, digest, writer, store.PublicationProvider(), stamp(time.Now()))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) flagConfirmedS3Uncertain(ctx context.Context, token string, fileID FileID, workspace identity.WorkspaceID, key, digest, writer string) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	lease, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET s3_lease_until = s3_lease_until WHERE id = 1 AND s3_lease_token = ? AND s3_lease_until > ?`), token, stamp(time.Now().UTC()))
	if err != nil {
		return err
	}
	if count, err := lease.RowsAffected(); err != nil || count != 1 {
		return errors.Join(ErrNotReady, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 1 WHERE id = ? AND workspace_id = ? AND object_key = ? AND sha256 = ? AND writer_token = ? AND storage_write_confirmed = 1 AND confirmed_object_key = object_key AND confirmed_writer_token = writer_token AND confirmed_provider = ? AND status = 'ready'`), fileID, workspace, key, digest, writer, s.store.PublicationProvider())
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.Join(ErrNotReady, err)
	}
	missing, err := s.needsUncertaintyAudit(ctx, tx, fileID, workspace)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if !missing {
		return nil
	}
	return s.auth.RecordAudit(ctx, identity.AuditEvent{EventType: "workspace.capacity.uncertain", AuthMethod: "system", WorkspaceID: workspace, TargetType: "file", TargetKey: int64(fileID), Action: "workspace.capacity.reconcile", Outcome: "denied", Metadata: `{"resource":"files"}`, CreatedAt: s.now().UTC()})
}

func (s *Service) renewS3Lease(ctx context.Context, token string, now time.Time) error {
	result, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET s3_lease_until = ? WHERE id = 1 AND s3_lease_token = ? AND s3_lease_until > ?`), stamp(now.Add(2*time.Minute)), token, stamp(now))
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

type pacedReader struct {
	ctx    context.Context
	reader io.Reader
	window time.Time
	bytes  int64
}

func (r *pacedReader) Read(p []byte) (int, error) {
	const perSecond int64 = 8 << 20
	if r.bytes >= perSecond {
		delay := time.Until(r.window.Add(time.Second))
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-r.ctx.Done():
				return 0, r.ctx.Err()
			case <-timer.C:
			}
		}
		r.window, r.bytes = time.Now(), 0
	}
	if int64(len(p)) > perSecond-r.bytes {
		p = p[:perSecond-r.bytes]
	}
	n, err := r.reader.Read(p)
	r.bytes += int64(n)
	return n, err
}
