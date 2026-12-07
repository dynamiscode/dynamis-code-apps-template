package files

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// hashS3Snapshot checkpoints only bytes returned for one immutable version.
func (s *Service) hashS3Snapshot(ctx context.Context, store *s3Store, token string, fileID FileID, key, digest, writer string) (int64, string, error) {
	head, err := store.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(store.bucket), Key: aws.String(key)})
	if err != nil {
		return 0, "", err
	}
	if head.VersionId == nil || *head.VersionId == "" || *head.VersionId == "null" || head.ContentLength == nil || *head.ContentLength < 0 {
		return 0, "", ErrNotSupported
	}
	version, size := *head.VersionId, *head.ContentLength
	hash := sha256.New()
	var savedKey, savedDigest, savedWriter, savedProvider, savedVersion, state string
	var savedSize, offset int64
	err = s.db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT object_key, expected_digest, writer_token, provider, object_version, object_size, byte_offset, hash_state FROM file_s3_progress WHERE file_id = ?`), fileID).Scan(&savedKey, &savedDigest, &savedWriter, &savedProvider, &savedVersion, &savedSize, &offset, &state)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, "", err
	}
	if err == nil && savedKey == key && savedDigest == digest && savedWriter == writer && savedProvider == store.PublicationProvider() && savedVersion == version && savedSize == size && offset >= 0 && offset <= size {
		encoded, decodeErr := base64.StdEncoding.DecodeString(state)
		if decodeErr != nil || hash.(encoding.BinaryUnmarshaler).UnmarshalBinary(encoded) != nil {
			return 0, "", ErrNotReady
		}
	} else {
		offset = 0
	}
	paced := &pacedReader{ctx: ctx, window: time.Now()}
	for offset < size {
		end := min(size-1, offset+(4<<20)-1)
		response, getErr := store.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(store.bucket), Key: aws.String(key), VersionId: aws.String(version), Range: aws.String(fmt.Sprintf("bytes=%d-%d", offset, end))}, func(options *s3.Options) {
			options.HTTPClient = s3RangeClient{HTTPClient: options.HTTPClient}
		})
		if getErr != nil {
			return offset, "", getErr
		}
		length := end - offset + 1
		if response.VersionId == nil || *response.VersionId != version || response.ContentLength == nil || *response.ContentLength != length || response.ContentRange == nil || *response.ContentRange != fmt.Sprintf("bytes %d-%d/%d", offset, end, size) {
			response.Body.Close()
			return offset, "", ErrNotSupported
		}
		paced.reader = response.Body
		read, readErr := io.CopyN(hash, paced, length)
		readErr = errors.Join(readErr, response.Body.Close())
		offset += read
		if read > 0 {
			checkpointCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			checkpointErr := s.saveS3Checkpoint(checkpointCtx, token, fileID, key, digest, writer, store.PublicationProvider(), version, size, offset, hash.(encoding.BinaryMarshaler))
			cancel()
			if checkpointErr != nil {
				return offset, "", errors.Join(readErr, checkpointErr)
			}
		}
		if readErr != nil {
			return offset, "", readErr
		}
	}
	latest, err := store.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(store.bucket), Key: aws.String(key)})
	if err != nil {
		return offset, "", err
	}
	if latest.VersionId == nil || *latest.VersionId != version || latest.ContentLength == nil || *latest.ContentLength != size {
		return offset, "", ErrNotReady
	}
	return size, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *Service) saveS3Checkpoint(ctx context.Context, token string, fileID FileID, key, digest, writer, provider, version string, size, offset int64, hash encoding.BinaryMarshaler) error {
	state, err := hash.MarshalBinary()
	if err != nil {
		return err
	}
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
	var count int
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT COUNT(*) FROM files WHERE id = ? AND status = 'ready' AND object_key = ? AND sha256 = ? AND writer_token = ? AND storage_write_confirmed = 1 AND confirmed_object_key = object_key AND confirmed_writer_token = writer_token AND confirmed_provider = ?`), fileID, key, digest, writer, provider).Scan(&count); err != nil || count != 1 {
		return errors.Join(ErrNotReady, err)
	}
	_, err = tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO file_s3_progress (file_id, object_key, expected_digest, writer_token, provider, object_version, object_size, byte_offset, hash_state) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (file_id) DO UPDATE SET object_key = excluded.object_key, expected_digest = excluded.expected_digest, writer_token = excluded.writer_token, provider = excluded.provider, object_version = excluded.object_version, object_size = excluded.object_size, byte_offset = excluded.byte_offset, hash_state = excluded.hash_state`), fileID, key, digest, writer, provider, version, size, offset, base64.StdEncoding.EncodeToString(state))
	if err != nil {
		return err
	}
	return tx.Commit()
}

type s3RangeClient struct{ s3.HTTPClient }

func (c s3RangeClient) Do(request *http.Request) (*http.Response, error) {
	response, err := c.HTTPClient.Do(request)
	if err == nil && response.StatusCode != http.StatusPartialContent {
		response.Body.Close()
		return nil, ErrNotSupported
	}
	return response, err
}
