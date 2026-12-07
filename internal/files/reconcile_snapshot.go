package files

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func (s *Service) hashSnapshot(ctx, scanCtx context.Context, token string, fileID FileID, key, digest string, snapshot *localSnapshot, budget int64, revision *int64) (int64, bool, error) {
	hash := sha256.New()
	var savedKey, savedDigest, savedVersion, state string
	var offset int64
	err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT object_key, expected_digest, object_version, byte_offset, hash_state FROM file_reconciliation_progress WHERE file_id = ?`), fileID).Scan(&savedKey, &savedDigest, &savedVersion, &offset, &state)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	if err != nil || savedKey != key || savedDigest != digest || savedVersion != snapshot.version || offset < 0 || offset > snapshot.size {
		offset = 0
	} else {
		encoded, decodeErr := base64.StdEncoding.DecodeString(state)
		if decodeErr != nil || hash.(encoding.BinaryUnmarshaler).UnmarshalBinary(encoded) != nil {
			hash.Reset()
			offset = 0
		}
	}
	if _, err := snapshot.file.Seek(offset, io.SeekStart); err != nil {
		return offset, false, err
	}
	amount := min(budget, snapshot.size-offset)
	read, readErr := io.CopyN(hash, contextReader{ctx: scanCtx, reader: snapshot.reader}, amount)
	offset += read
	if err := snapshot.check(); err != nil {
		return offset, false, err
	}
	if readErr != nil && !errors.Is(readErr, context.DeadlineExceeded) && !errors.Is(readErr, context.Canceled) {
		return offset, false, readErr
	}
	finished := offset == snapshot.size && readErr == nil
	if finished && hex.EncodeToString(hash.Sum(nil)) != digest {
		return offset, false, ErrSizeMismatch
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return offset, false, err
	}
	defer tx.Rollback()
	lease, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE file_reconciliation_state SET lease_until = lease_until WHERE id = 1 AND lease_token = ? AND lease_until > ?`), token, stamp(time.Now().UTC()))
	if err != nil {
		return offset, false, err
	}
	if count, err := lease.RowsAffected(); err != nil || count != 1 {
		return offset, false, errors.Join(ErrNotReady, err)
	}
	var recorded int64
	var uncertain bool
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT size, accounting_uncertain FROM files WHERE id = ? AND object_key = ? AND sha256 = ? AND status = 'ready'`), fileID, key, digest).Scan(&recorded, &uncertain); err != nil {
		return offset, false, errors.Join(ErrNotReady, err)
	}
	needsFlag := (snapshot.size != recorded || readErr != nil) && !uncertain
	needsIncrease := !finished && recorded >= 0 && offset > recorded
	if needsFlag || needsIncrease {
		lock, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1 AND revision = ?`), *revision)
		if err != nil {
			return offset, false, err
		}
		count, err := lock.RowsAffected()
		if err != nil {
			return offset, false, err
		}
		if count == 1 {
			*revision++
		} else if _, err := tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`); err != nil {
			return offset, false, err
		}
		minimum := recorded
		if needsIncrease {
			minimum = offset
		}
		result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 1, size = CASE WHEN size < ? THEN ? ELSE size END WHERE id = ? AND object_key = ? AND sha256 = ? AND status = 'ready' AND size = ?`), minimum, minimum, fileID, key, digest, recorded)
		if err != nil {
			return offset, false, err
		}
		if count, err := result.RowsAffected(); err != nil || count != 1 {
			return offset, false, errors.Join(ErrNotReady, err)
		}
	}
	encoded, marshalErr := hash.(encoding.BinaryMarshaler).MarshalBinary()
	if marshalErr != nil {
		return offset, false, marshalErr
	}
	_, err = tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO file_reconciliation_progress (file_id, object_key, expected_digest, object_version, byte_offset, hash_state) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (file_id) DO UPDATE SET object_key = excluded.object_key, expected_digest = excluded.expected_digest, object_version = excluded.object_version, byte_offset = excluded.byte_offset, hash_state = excluded.hash_state`), fileID, key, digest, snapshot.version, offset, base64.StdEncoding.EncodeToString(encoded))
	if err != nil {
		return offset, false, err
	}
	if err := tx.Commit(); err != nil {
		return offset, false, err
	}
	return offset, finished, readErr
}
