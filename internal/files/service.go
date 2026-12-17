// Package files manages workspace-scoped private file metadata and object storage.
//
// File Lifecycle State Machine:
// Files begin in Pending status upon Initiate or reservation.
// Valid state transitions are strictly:
//   - Pending -> Ready: Upload and content validation succeeded.
//   - Pending -> Failed: Upload, inspect, or complete validation failed.
//
// Invalid transitions (e.g. Failed -> Ready, Ready -> Failed, or self-transitions)
// are rejected with ErrInvalidTransition.
//
// Quota Accounting:
// Pending and failed files reserve workspace storage until cleanup confirms removal.
// CleanupStaleFiles retains terminal operation records after releasing their reservations.
package files

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// FileStatus is the persisted lifecycle state of a file.
type FileStatus string

const (
	Pending FileStatus = "pending"
	Ready   FileStatus = "ready"
	Failed  FileStatus = "failed"
)

// UploadLeaseDuration bounds an idle writer's authority to continue.
const UploadLeaseDuration = 30 * time.Minute

var (
	ErrInvalidInput      = errors.New("file input is invalid")
	ErrNotFound          = errors.New("file not found")
	ErrLimit             = errors.New("file storage limit reached")
	ErrObjectLimit       = errors.New("file object limit reached")
	ErrNotReady          = errors.New("file is not ready")
	ErrOperationConflict = errors.New("file operation identity conflicts with an earlier request")
	ErrInvalidTransition = errors.New("invalid file state transition")
)

var validTransitions = map[FileStatus]map[FileStatus]bool{
	Pending: {
		Ready:  true,
		Failed: true,
	},
}

func isValidTransition(fromStatus, toStatus FileStatus) bool {
	return validTransitions[fromStatus][toStatus]
}

type File struct {
	ID            FileID               `json:"id"`
	WorkspaceID   identity.WorkspaceID `json:"workspaceId"`
	OwnerUserID   *identity.UserID     `json:"ownerUserId"`
	storageKey    string
	requestDigest *string
	OriginalName  string     `json:"originalName"`
	VersionNumber int64      `json:"-"`
	DetectedMIME  *string    `json:"detectedMime,omitempty"`
	Size          int64      `json:"size"`
	SHA256        *string    `json:"sha256,omitempty"`
	Status        FileStatus `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type Service struct {
	db                *sql.DB
	driver            config.DatabaseDriver
	auth              *identity.Service
	store             ObjectStore
	maxObjectBytes    int64
	maxWorkspaceBytes int64
	signedURLTTL      time.Duration
	prefix            string
	now               func() time.Time
	logger            *slog.Logger
	// ponytail: one process-wide finalization lock; use per-file/distributed claims if throughput or multi-instance local storage requires it.
	finalizationMu sync.Mutex
}

type InitiateInput struct {
	OriginalName     string
	Size             int64
	ContentType      string
	OperationID      string
	RecoverInBrowser bool
}

func NewService(db *sql.DB, driver config.DatabaseDriver, auth *identity.Service, store ObjectStore, maxObjectBytes, maxWorkspaceBytes int64, signedURLTTL time.Duration, prefix string) *Service {
	return &Service{db: db, driver: driver, auth: auth, store: store, maxObjectBytes: maxObjectBytes, maxWorkspaceBytes: maxWorkspaceBytes, signedURLTTL: signedURLTTL, prefix: prefix, now: time.Now, logger: slog.Default()}
}

// RequiresCompletion reports whether a content write leaves the file pending
// until Complete verifies the stored object.
func (s *Service) RequiresCompletion() bool { return s.store.RequiresCompletion() }

func (s *Service) Initiate(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input InitiateInput, audit identity.AuditContext) (File, error) {
	name, err := safeFilename(input.OriginalName)
	if err != nil || input.Size < 1 || !allowedDeclaredType(input.ContentType, name) || len(input.OperationID) > 128 || input.OperationID != "" && strings.TrimSpace(input.OperationID) == "" || input.RecoverInBrowser && input.OperationID == "" {
		return File{}, ErrInvalidInput
	}
	if input.Size > s.maxObjectBytes {
		return File{}, ErrObjectLimit
	}
	keyHash, requestHash := "", ""
	if input.OperationID != "" {
		key := sha256.Sum256([]byte(input.OperationID))
		request := sha256.Sum256([]byte(fmt.Sprintf("initiate:%q:%d:%q", input.OriginalName, input.Size, input.ContentType)))
		keyHash, requestHash = hex.EncodeToString(key[:]), hex.EncodeToString(request[:])
	}
	file, err := s.reserve(ctx, actor, workspaceID, name, input.Size, keyHash, requestHash, nil, 0, input.RecoverInBrowser, audit)
	if err != nil {
		return File{}, err
	}
	return file, nil
}

// InitiateVersion reserves a new retained version of an existing file.
func (s *Service) InitiateVersion(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, sourceID FileID, input InitiateInput, audit identity.AuditContext) (File, error) {
	if input.OperationID == "" || len(input.OperationID) > 128 || strings.TrimSpace(input.OperationID) == "" {
		return File{}, ErrInvalidInput
	}
	name, err := safeFilename(input.OriginalName)
	if err != nil || input.Size < 1 || !allowedDeclaredType(input.ContentType, name) {
		return File{}, ErrInvalidInput
	}
	if input.Size > s.maxObjectBytes {
		return File{}, ErrObjectLimit
	}
	key := sha256.Sum256([]byte(input.OperationID))
	request := sha256.Sum256([]byte(fmt.Sprintf("version:%d:%q:%d:%q", sourceID, input.OriginalName, input.Size, input.ContentType)))
	keyHash, requestHash := hex.EncodeToString(key[:]), hex.EncodeToString(request[:])
	if previous, found, err := s.priorOperation(ctx, actor, workspaceID, keyHash, requestHash); found || err != nil {
		return previous, err
	}
	source, err := s.Get(ctx, actor, workspaceID, sourceID)
	if err != nil {
		return File{}, err
	}
	if name != source.OriginalName {
		return File{}, ErrInvalidInput
	}
	return s.reserve(ctx, actor, workspaceID, name, input.Size, keyHash, requestHash, nil, sourceID, input.RecoverInBrowser, audit)
}

// FileVersion identifies a retained immutable version.
type FileVersion struct {
	ID            FileID `json:"id"`
	VersionNumber int64  `json:"versionNumber"`
	OriginalName  string `json:"originalName"`
	Size          int64  `json:"size"`
}

// Versions lists the ready versions of a file without exposing pending writes.
func (s *Service) Versions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) ([]FileVersion, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:read"); err != nil {
		return nil, identity.ErrForbidden
	}
	if _, err := s.GetInTx(ctx, tx, workspaceID, fileID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT f.id, COALESCE(v.version_number, 1), f.original_name, f.size
		FROM files f LEFT JOIN file_version_lineage v ON f.id = v.file_id
		WHERE (v.root_id = COALESCE((SELECT root_id FROM file_version_lineage WHERE file_id = ?), ?) OR (v.file_id IS NULL AND f.id = ?))
		AND f.workspace_id = ? AND f.status = ? ORDER BY COALESCE(v.version_number, 1) DESC`), fileID, fileID, fileID, workspaceID, Ready)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := make([]FileVersion, 0)
	for rows.Next() {
		var version FileVersion
		if err := rows.Scan(&version.ID, &version.VersionNumber, &version.OriginalName, &version.Size); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

// Copy stores a separate logical file from one verified source version.
func (s *Service) Copy(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, sourceID FileID, operationID string, audit identity.AuditContext) (File, error) {
	if operationID == "" || len(operationID) > 128 || strings.TrimSpace(operationID) == "" {
		return File{}, ErrInvalidInput
	}
	key := sha256.Sum256([]byte(operationID))
	request := sha256.Sum256([]byte(fmt.Sprintf("copy:%d", sourceID)))
	keyHash, requestHash := hex.EncodeToString(key[:]), hex.EncodeToString(request[:])
	if previous, found, err := s.priorOperation(ctx, actor, workspaceID, keyHash, requestHash); found || err != nil {
		return previous, err
	}
	source, reader, err := s.Open(ctx, actor, workspaceID, sourceID)
	if err != nil {
		return File{}, err
	}
	defer reader.Close()
	if source.SHA256 == nil {
		return File{}, ErrNotReady
	}
	file, err := s.reserve(ctx, actor, workspaceID, source.OriginalName, source.Size, keyHash, requestHash, source.SHA256, 0, false, audit)
	if err != nil {
		return File{}, err
	}
	if file.Status != Pending {
		return file, nil
	}
	copied, err := s.putContent(ctx, actor, workspaceID, file.ID, reader, source.SHA256, audit)
	if errors.Is(err, ErrNotReady) {
		status, statusErr := s.UploadStatus(ctx, actor, workspaceID, file.ID)
		if statusErr == nil && status.State == "pending" {
			return file, nil
		}
	}
	if err != nil {
		return File{}, err
	}
	if copied.Status == Pending {
		return s.Complete(ctx, actor, workspaceID, copied.ID, audit)
	}
	return copied, nil
}

func (s *Service) priorOperation(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, keyHash, requestHash string) (File, bool, error) {
	tx, err := s.contentTx(ctx, actor, workspaceID)
	if err != nil {
		return File{}, false, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:read"); err != nil {
		return File{}, false, identity.ErrForbidden
	}
	var previousWorkspace identity.WorkspaceID
	var previousOwner sql.NullInt64
	var previousRequest string
	var previousOutcome, previousDigest sql.NullString
	var previousID FileID
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT workspace_id, owner_user_id, operation_request_hash, COALESCE(terminal_error, outcome), expected_sha256, id FROM files WHERE operation_key_hash = ?`), keyHash).Scan(&previousWorkspace, &previousOwner, &previousRequest, &previousOutcome, &previousDigest, &previousID)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, false, nil
	}
	if err != nil {
		return File{}, false, err
	}
	if previousWorkspace != workspaceID || !previousOwner.Valid || previousOwner.Int64 != int64(actor.UserID) || previousRequest != requestHash {
		return File{}, false, ErrOperationConflict
	}
	if previousOutcome.Valid {
		if outcomeErr := fileOutcomeError(previousOutcome.String); outcomeErr != nil {
			file := File{}
			if previousDigest.Valid {
				file.requestDigest = &previousDigest.String
			}
			return file, true, outcomeErr
		}
	}
	var previous File
	err = scanRow(tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT id, workspace_id, owner_user_id, object_key, original_name, detected_mime, size, sha256, status, created_at, updated_at FROM files WHERE id = ?`), previousID), &previous)
	if previous.Status == Failed && previousDigest.Valid {
		previous.requestDigest = &previousDigest.String
	}
	return previous, true, err
}

func (s *Service) Upload(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, originalName string, source io.Reader, audit identity.AuditContext) (File, error) {
	return s.uploadStream(ctx, actor, workspaceID, originalName, source, "", 0, false, nil, audit)
}

// UploadIdentified streams a multipart request under a caller-supplied retry identity.
func (s *Service) UploadIdentified(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, originalName string, source io.Reader, operationID string, declared [sha256.Size]byte, audit identity.AuditContext) (File, error) {
	if operationID == "" || len(operationID) > 128 || strings.TrimSpace(operationID) == "" {
		return File{}, ErrInvalidInput
	}
	return s.uploadStream(ctx, actor, workspaceID, originalName, source, operationID, 0, false, &declared, audit)
}

// UploadBrowser streams a form upload under a durable, recoverable operation identity.
func (s *Service) UploadBrowser(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, originalName string, source io.Reader, operationID string, versionOf FileID, audit identity.AuditContext) (File, error) {
	if operationID == "" || len(operationID) > 128 || strings.TrimSpace(operationID) == "" {
		return File{}, ErrInvalidInput
	}
	return s.uploadStream(ctx, actor, workspaceID, originalName, source, operationID, versionOf, true, nil, audit)
}

func (s *Service) uploadStream(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, originalName string, source io.Reader, operationID string, versionOf FileID, browser bool, declared *[sha256.Size]byte, audit identity.AuditContext) (File, error) {
	name, err := safeFilename(originalName)
	if err != nil {
		return File{}, ErrInvalidInput
	}
	keyHash, requestHash := "", ""
	if operationID != "" {
		key := sha256.Sum256([]byte(operationID))
		kind := "api-multipart"
		if browser {
			kind = "multipart"
		}
		request := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%q", kind, versionOf, originalName)))
		if declared != nil {
			request = sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%q:%x", kind, versionOf, originalName, *declared)))
		}
		keyHash, requestHash = hex.EncodeToString(key[:]), hex.EncodeToString(request[:])
		if versionOf != 0 {
			prior, found, err := s.priorOperation(ctx, actor, workspaceID, keyHash, requestHash)
			if found || err != nil {
				return s.replayStream(prior, source, declared, err)
			}
			existing, err := s.Get(ctx, actor, workspaceID, versionOf)
			if err != nil {
				return File{}, err
			}
			name = existing.OriginalName
		}
	}
	file, err := s.reserve(ctx, actor, workspaceID, name, 0, keyHash, requestHash, nil, versionOf, browser, audit)
	if err != nil {
		return s.replayStream(file, source, declared, err)
	}
	if file.Status != Pending {
		return s.replayStream(file, source, declared, nil)
	}
	writerToken, err := s.claimWriter(ctx, file.ID)
	if err != nil {
		return File{}, s.auth.ReportManagedCapacityUncertainty(ctx, actor, workspaceID, audit, err)
	}
	stage, closeStage, err := s.store.Stage(ctx, s.storedObjectKey(file))
	if err != nil {
		if _, local := s.store.(*localStore); local && errors.Is(err, unix.EWOULDBLOCK) {
			return File{}, s.releaseContendedWriter(ctx, file.ID, writerToken)
		}
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", nil)
		return File{}, err
	}
	defer func() { s.finishStage(ctx, file.ID, writerToken, closeStage) }()
	var consumed int64
	reserved := file.Size
	target := reservationWriter{Writer: stage, reserve: func(n int64) error {
		if n > s.maxObjectBytes-consumed {
			return ErrObjectLimit
		}
		growth := max(int64(0), consumed+n-reserved)
		if err := s.reserveChunk(ctx, actor, file, writerToken, growth); err != nil {
			return s.auth.ReportManagedCapacityUncertainty(ctx, actor, workspaceID, audit, err)
		}
		reserved += growth
		consumed += n
		return nil
	}}
	var contentHash hash.Hash
	if operationID != "" {
		contentHash = sha256.New()
	}
	size, detected, digest, err := inspect(source, &target, s.maxObjectBytes, contentHash)
	if err != nil || !validContent(name, detected) {
		outcome := "failed"
		if errors.Is(err, ErrLimit) {
			outcome = "limit"
		} else if errors.Is(err, ErrObjectLimit) {
			outcome = "object_limit"
		} else if err == nil || errors.Is(err, ErrInvalidInput) {
			outcome = "invalid"
		}
		var requestDigest *string
		if contentHash != nil && outcome != "failed" && declared == nil {
			n, drainErr := io.Copy(contentHash, io.LimitReader(source, s.maxObjectBytes+1))
			if drainErr == nil && n <= s.maxObjectBytes {
				value := hex.EncodeToString(contentHash.Sum(nil))
				requestDigest = &value
			}
		}
		s.markFailedOutcome(ctx, file.ID, writerToken, outcome, requestDigest)
		if err != nil {
			return File{}, err
		}
		return File{}, ErrInvalidInput
	}
	if declared != nil && digest != *declared {
		s.markFailedOutcome(ctx, file.ID, writerToken, "invalid", nil)
		return File{}, ErrInvalidInput
	}
	if _, err := stage.Seek(0, io.SeekStart); err != nil {
		value := hex.EncodeToString(digest[:])
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", &value)
		return File{}, err
	}
	s.finalizationMu.Lock()
	defer s.finalizationMu.Unlock()
	if err := s.markObjectWriteStarted(ctx, file.ID, writerToken); err != nil {
		return File{}, err
	}
	tx, err := s.contentTx(ctx, actor, file.WorkspaceID)
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback()
	if err := s.checkWriter(ctx, tx, file, writerToken); err != nil {
		return File{}, err
	}
	if err := s.store.Put(ctx, s.storedObjectKey(file), stage, size, detected); err != nil {
		tx.Rollback()
		value := hex.EncodeToString(digest[:])
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", &value)
		return File{}, err
	}
	if err := s.confirmStorageWrite(ctx, tx, file, writerToken); err != nil {
		return File{}, err
	}
	if err := closeStage(); err != nil {
		tx.Rollback()
		value := hex.EncodeToString(digest[:])
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", &value)
		return File{}, err
	}
	closeStage = func() error { return nil }
	return s.completeDB(ctx, tx, actor, file, size, detected, digest, audit)
}

func (s *Service) replayStream(file File, source io.Reader, declared *[sha256.Size]byte, err error) (File, error) {
	if declared != nil {
		if err != nil || file.Status != Ready {
			return file, err
		}
		_, _, digest, readErr := inspect(source, io.Discard, s.maxObjectBytes, nil)
		if readErr != nil || digest != *declared {
			return File{}, ErrInvalidInput
		}
		return file, nil
	}
	if file.requestDigest != nil {
		hash := sha256.New()
		maximum := int64(math.MaxInt64)
		if s.maxObjectBytes <= (math.MaxInt64-2)/2 {
			maximum = s.maxObjectBytes*2 + 2
		}
		n, readErr := io.Copy(hash, io.LimitReader(source, maximum))
		if readErr != nil {
			return File{}, readErr
		}
		if n == maximum {
			return File{}, ErrOperationConflict
		}
		if hex.EncodeToString(hash.Sum(nil)) != *file.requestDigest {
			return File{}, ErrOperationConflict
		}
		return file, err
	}
	if err != nil {
		if errors.Is(err, ErrLimit) || errors.Is(err, ErrObjectLimit) || errors.Is(err, ErrInvalidInput) {
			return File{}, ErrNotReady
		}
		return file, err
	}
	if file.Status != Ready {
		return file, nil
	}
	size, _, digest, err := inspect(source, io.Discard, s.maxObjectBytes, nil)
	if err != nil {
		if errors.Is(err, ErrObjectLimit) {
			return File{}, ErrOperationConflict
		}
		return File{}, err
	}
	if size != file.Size || file.SHA256 == nil || hex.EncodeToString(digest[:]) != *file.SHA256 {
		return File{}, ErrOperationConflict
	}
	return file, nil
}

func (s *Service) claimWriter(ctx context.Context, fileID FileID) (string, error) {
	if !s.store.ProvesSuccessfulPut() {
		return "", errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, ErrNotSupported)
	}
	token, err := id.New()
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := s.auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		return "", err
	}
	var key string
	var fenced, started, removed, writeStarted, confirmed, tracked, uncertain bool
	var size int64
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT object_key, writer_fenced, writer_started, staging_removed, object_write_started, storage_write_confirmed, tracked_staging, accounting_uncertain, size FROM files WHERE id = ? AND status = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = files.workspace_id)`), fileID, Pending).Scan(&key, &fenced, &started, &removed, &writeStarted, &confirmed, &tracked, &uncertain, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotReady
	}
	if err != nil {
		return "", err
	}
	if fenced && started && (!removed || writeStarted) && !confirmed && tracked && !uncertain {
		store, ok := s.store.(*localStore)
		if !ok {
			return "", ErrNotReady
		}
		release, err := store.recoverStage(key, size)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return "", ErrNotReady
		}
		if err != nil {
			if _, updateErr := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET accounting_uncertain = 1 WHERE id = ? AND status = ? AND writer_fenced = 1`), fileID, Pending); updateErr != nil {
				return "", errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err, updateErr)
			}
			if commitErr := tx.Commit(); commitErr != nil {
				return "", errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err, commitErr)
			}
			return "", errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, err)
		}
		defer release()
		if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET staging_removed = 1, object_write_started = 0 WHERE id = ? AND status = ? AND writer_fenced = 1 AND writer_started = 1 AND storage_write_confirmed = 0`), fileID, Pending); err != nil {
			return "", err
		}
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET writer_started = 1, writer_token = ?, writer_fenced = 0, staging_removed = 0, updated_at = ? WHERE id = ? AND status = ? AND accounting_uncertain = 0 AND updated_at > ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = files.workspace_id) AND (writer_started = 0 OR (writer_fenced = 1 AND staging_removed = 1 AND object_write_started = 0))`), token, stamp(now), fileID, Pending, stamp(now.Add(-UploadLeaseDuration)))
	if err != nil {
		return "", err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if count != 1 {
		return "", ErrNotReady
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) releaseContendedWriter(ctx context.Context, fileID FileID, token string) error {
	_, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET writer_started = 0, writer_token = NULL WHERE id = ? AND status = ? AND writer_token = ? AND writer_fenced = 0 AND object_write_started = 0`), fileID, Pending, token)
	return errors.Join(ErrNotReady, err)
}

func (s *Service) markObjectWriteStarted(ctx context.Context, fileID FileID, token string) error {
	now := s.now()
	result, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET object_write_started = 1 WHERE id = ? AND status = ? AND writer_token = ? AND writer_started = 1 AND writer_fenced = 0 AND object_write_started = 0 AND updated_at > ?`), fileID, Pending, token, stamp(now.Add(-UploadLeaseDuration)))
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

func (s *Service) checkWriter(ctx context.Context, tx *sql.Tx, file File, token string) error {
	var active bool
	err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ? AND workspace_id = ? AND object_key = ? AND writer_token = ? AND writer_started = 1 AND writer_fenced = 0 AND status = ? AND accounting_uncertain = 0 AND updated_at > ?)`), file.ID, file.WorkspaceID, file.storageKey, token, Pending, stamp(s.now().Add(-UploadLeaseDuration))).Scan(&active)
	if err != nil {
		return err
	}
	if !active {
		return ErrNotReady
	}
	return nil
}

func (s *Service) finishStage(ctx context.Context, fileID FileID, token string, closeStage func() error) {
	if err := closeStage(); err != nil {
		s.logger.ErrorContext(ctx, "file staging cleanup unresolved", "file_id", fileID.String(), "error", err)
		return
	}
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if _, err := s.db.ExecContext(recordCtx, database.Rebind(s.driver, `UPDATE files SET staging_removed = 1 WHERE id = ? AND writer_token = ? AND writer_started = 1`), fileID, token); err != nil {
		s.logger.ErrorContext(recordCtx, "file staging removal proof not recorded", "file_id", fileID.String(), "error", err)
	}
}

func (s *Service) confirmStorageWrite(ctx context.Context, tx *sql.Tx, file File, token string) error {
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET storage_write_confirmed = 1, confirmed_object_key = ?, confirmed_writer_token = ?, confirmed_provider = ? WHERE id = ? AND workspace_id = ? AND object_key = ? AND writer_token = ? AND writer_started = 1 AND status = ?`), file.storageKey, token, s.store.PublicationProvider(), file.ID, file.WorkspaceID, file.storageKey, token, Pending)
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

func (s *Service) PutContent(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID, source io.Reader, audit identity.AuditContext) (File, error) {
	return s.putContent(ctx, actor, workspaceID, fileID, source, nil, audit)
}

func (s *Service) putContent(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID, source io.Reader, expectedDigest *string, audit identity.AuditContext) (File, error) {
	file, err := s.pending(ctx, actor, workspaceID, fileID)
	if err != nil {
		return File{}, err
	}
	writerToken, err := s.claimWriter(ctx, file.ID)
	if err != nil {
		return File{}, s.auth.ReportManagedCapacityUncertainty(ctx, actor, workspaceID, audit, err)
	}
	stage, closeStage, err := s.store.Stage(ctx, s.storedObjectKey(file))
	if err != nil {
		if _, local := s.store.(*localStore); local && errors.Is(err, unix.EWOULDBLOCK) {
			return File{}, s.releaseContendedWriter(ctx, file.ID, writerToken)
		}
		return File{}, err
	}
	defer func() { s.finishStage(ctx, fileID, writerToken, closeStage) }()
	remaining := file.Size
	target := reservationWriter{Writer: stage, reserve: func(n int64) error {
		if n > remaining {
			return ErrInvalidInput
		}
		if err := s.renewWriter(ctx, actor, file, writerToken); err != nil {
			return err
		}
		remaining -= n
		return nil
	}}
	size, detected, digest, err := inspect(source, &target, s.maxObjectBytes, nil)
	if err != nil || size != file.Size || !validContent(file.OriginalName, detected) {
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", nil)
		if err != nil {
			return File{}, err
		}
		return File{}, ErrInvalidInput
	}
	if expectedDigest != nil && hex.EncodeToString(digest[:]) != *expectedDigest {
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", nil)
		return File{}, ErrNotReady
	}
	s.finalizationMu.Lock()
	defer s.finalizationMu.Unlock()
	file, err = s.pending(ctx, actor, file.WorkspaceID, file.ID)
	if err != nil {
		return File{}, err
	}
	if file.Size != size || !validContent(file.OriginalName, detected) {
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", nil)
		return File{}, ErrInvalidInput
	}
	if _, err := stage.Seek(0, io.SeekStart); err != nil {
		return File{}, err
	}
	if err := s.markObjectWriteStarted(ctx, file.ID, writerToken); err != nil {
		return File{}, err
	}
	tx, err := s.contentTx(ctx, actor, file.WorkspaceID)
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback()
	if err := s.checkWriter(ctx, tx, file, writerToken); err != nil {
		return File{}, err
	}
	if err := s.store.Put(ctx, s.storedObjectKey(file), stage, size, detected); err != nil {
		tx.Rollback()
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", nil)
		return File{}, err
	}
	if err := s.confirmStorageWrite(ctx, tx, file, writerToken); err != nil {
		return File{}, err
	}
	if err := closeStage(); err != nil {
		tx.Rollback()
		s.markFailedOutcome(ctx, file.ID, writerToken, "failed", nil)
		return File{}, err
	}
	closeStage = func() error { return nil }
	if s.store.RequiresCompletion() {
		if err := tx.Commit(); err != nil {
			return File{}, err
		}
		return file, nil
	}
	return s.completeDB(ctx, tx, actor, file, size, detected, digest, audit)
}

func (s *Service) Complete(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID, audit identity.AuditContext) (File, error) {
	if workspaceID == 0 {
		return File{}, ErrInvalidInput
	}
	if fileID == 0 {
		return File{}, ErrNotFound
	}
	if !s.store.ProvesSuccessfulPut() {
		return File{}, errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, ErrNotSupported)
	}
	s.finalizationMu.Lock()
	defer s.finalizationMu.Unlock()
	file, err := s.pending(ctx, actor, workspaceID, fileID)
	if err != nil {
		return File{}, err
	}
	object, err := s.store.Head(ctx, s.storedObjectKey(file))
	if err != nil {
		if errors.Is(err, ErrObjectNotFound) {
			return File{}, ErrNotFound
		}
		return File{}, err
	}
	if object.Size > s.maxObjectBytes {
		s.markFailed(ctx, file.ID)
		return File{}, ErrObjectLimit
	}
	if object.Size < 1 || object.Size != file.Size {
		s.markFailed(ctx, file.ID)
		return File{}, ErrInvalidInput
	}
	reader, err := s.store.Get(ctx, s.storedObjectKey(file))
	if err != nil {
		if errors.Is(err, ErrObjectNotFound) {
			return File{}, ErrNotFound
		}
		return File{}, err
	}
	size, detected, digest, inspectErr := inspect(reader, io.Discard, s.maxObjectBytes, nil)
	reader.Close()
	if inspectErr != nil || size != object.Size || !validContent(file.OriginalName, detected) {
		if errors.Is(inspectErr, ErrObjectLimit) {
			s.markFailed(ctx, file.ID)
			return File{}, ErrObjectLimit
		}
		s.markFailed(ctx, file.ID)
		return File{}, ErrInvalidInput
	}
	tx, err := s.contentTx(ctx, actor, file.WorkspaceID)
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback()
	return s.completeDB(ctx, tx, actor, file, size, detected, digest, audit)
}

const currentFileVersion = `NOT EXISTS (
	SELECT 1 FROM file_version_lineage current_version
	JOIN file_version_lineage later_version ON later_version.root_id = current_version.root_id
	JOIN files later_file ON later_file.id = later_version.file_id AND later_file.status = 'ready'
	WHERE current_version.file_id = files.id AND later_version.version_number > current_version.version_number
)`

func (s *Service) List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) ([]File, error) {
	if limit < 1 || limit > 100 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:read"); err != nil {
		return nil, identity.ErrForbidden
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `
		SELECT id, workspace_id, owner_user_id, object_key, original_name, detected_mime,
			size, sha256, status, created_at, updated_at
		FROM files WHERE workspace_id = ? AND status = ? AND `+currentFileVersion+`
		ORDER BY created_at DESC, id DESC LIMIT ?
	`), workspaceID, Ready, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]File, 0)
	for rows.Next() {
		file, err := scan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, file)
	}
	return result, rows.Err()
}

type ListInput struct {
	Limit int
	// Page is 1-based; zero means the first page.
	Page               int
	Search, MIME, Sort string
	// Match is "all" (default) or "any": how the name, type, and size conditions combine.
	Match            string
	MinSize, MaxSize *int64
	Descending       bool
}

type Page struct {
	Files []File
	Total int
	Page  int
}

// ListPage returns a workspace-authorized page of ready files, numbered from 1, in a stable order.
func (s *Service) ListPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ListInput) (Page, error) {
	return s.listPage(ctx, actor, workspaceID, input, false)
}

// ListOwnerExportPage lists files for an authorized owner's explicit export.
func (s *Service) ListOwnerExportPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ListInput) (Page, error) {
	return s.listPage(ctx, actor, workspaceID, input, true)
}

func (s *Service) listPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ListInput, ownerExport bool) (Page, error) {
	if input.Limit < 1 || input.Limit > 100 || input.Match != "" && input.Match != "all" && input.Match != "any" || input.Sort != "original_name" && input.Sort != "size" && input.Sort != "created_at" || len(input.Search) > 200 || len(input.MIME) > 128 || input.Page < 0 || input.Page > 1000000 || input.MinSize != nil && *input.MinSize < 0 || input.MaxSize != nil && *input.MaxSize < 0 || input.MinSize != nil && input.MaxSize != nil && *input.MinSize > *input.MaxSize {
		return Page{}, ErrInvalidInput
	}
	if workspaceID == 0 {
		return Page{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	if ownerExport {
		if err := s.authorizeOwnerExport(ctx, tx, actor, workspaceID); err != nil {
			return Page{}, err
		}
	} else if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:read"); err != nil {
		return Page{}, identity.ErrForbidden
	}
	if input.Page == 0 {
		input.Page = 1
	}
	columns := map[string]string{"original_name": "LOWER(original_name)", "size": "size", "created_at": "created_at"}
	order := " ASC"
	if input.Descending {
		order = " DESC"
	}
	column := columns[input.Sort]
	where := "workspace_id = ? AND status = ?"
	args := []any{workspaceID, Ready}
	if !ownerExport {
		where += " AND " + currentFileVersion
	}
	// The name search always combines with AND. The type and size conditions are the filter conditions:
	// each is one clause, the size bounds are one condition together, and match any joins them with OR.
	if input.Search != "" {
		where += " AND LOWER(original_name) LIKE ? ESCAPE '!'"
		search := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(input.Search))
		args = append(args, "%"+search+"%")
	}
	var clauses []string
	var clauseArgs []any
	if input.MIME != "" {
		clauses = append(clauses, "detected_mime = ?")
		clauseArgs = append(clauseArgs, input.MIME)
	}
	if input.MinSize != nil || input.MaxSize != nil {
		var bounds []string
		if input.MinSize != nil {
			bounds = append(bounds, "size >= ?")
			clauseArgs = append(clauseArgs, *input.MinSize)
		}
		if input.MaxSize != nil {
			bounds = append(bounds, "size <= ?")
			clauseArgs = append(clauseArgs, *input.MaxSize)
		}
		clauses = append(clauses, "("+strings.Join(bounds, " AND ")+")")
	}
	if len(clauses) > 0 {
		joiner := " AND "
		if input.Match == "any" {
			joiner = " OR "
		}
		where += " AND (" + strings.Join(clauses, joiner) + ")"
		args = append(args, clauseArgs...)
	}
	// The total counts every ready file the filters match, before the page is cut.
	var total int
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, "SELECT COUNT(*) FROM files WHERE "+where), args...).Scan(&total); err != nil {
		return Page{}, err
	}
	args = append(args, input.Limit, (input.Page-1)*input.Limit)
	query := `SELECT id, workspace_id, owner_user_id, object_key, original_name, detected_mime, size, sha256, status, created_at, updated_at`
	if ownerExport {
		query += `, COALESCE((SELECT version_number FROM file_version_lineage WHERE file_id = files.id), 1)`
	}
	query += ` FROM files WHERE ` + where + ` ORDER BY ` + column + order + `, id` + order + ` LIMIT ? OFFSET ?`
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	page := Page{Files: make([]File, 0, input.Limit), Total: total, Page: input.Page}
	for rows.Next() {
		var file File
		var err error
		if ownerExport {
			err = scanRow(rows, &file, &file.VersionNumber)
		} else {
			err = scanRow(rows, &file)
		}
		if err != nil {
			return Page{}, err
		}
		page.Files = append(page.Files, file)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) (File, error) {
	return s.get(ctx, actor, workspaceID, fileID, false)
}

// GetInTx retrieves a ready file within an already authorized transaction.
func (s *Service) GetInTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, fileID FileID) (File, error) {
	var file File
	err := scanRow(tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT id, workspace_id, owner_user_id, object_key, original_name, detected_mime, size, sha256, status, created_at, updated_at FROM files WHERE id = ? AND workspace_id = ? AND status = ?`), fileID, workspaceID, Ready), &file)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, ErrNotFound
	}
	return file, err
}

func (s *Service) pending(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) (File, error) {
	if workspaceID == 0 {
		return File{}, ErrInvalidInput
	}
	if fileID == 0 {
		return File{}, ErrNotFound
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:create"); err != nil {
		return File{}, identity.ErrForbidden
	}
	var file File
	err = scanRow(tx.QueryRowContext(ctx, database.Rebind(s.driver, `
		SELECT id, workspace_id, owner_user_id, object_key, original_name, detected_mime,
			size, sha256, status, created_at, updated_at
		FROM files WHERE id = ? AND workspace_id = ? AND status = ?
	`), fileID, workspaceID, Pending), &file)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, ErrNotFound
	}
	if err == nil && (file.OwnerUserID == nil || *file.OwnerUserID != actor.UserID) {
		return File{}, ErrNotFound
	}
	return file, err
}

type UploadStatus struct {
	State          string `json:"state"`
	CleanupPending bool   `json:"cleanupPending"`
}

// UploadStatus returns an operation outcome only to its authorized creator.
func (s *Service) UploadStatus(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) (UploadStatus, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return UploadStatus{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:create"); err != nil {
		return UploadStatus{}, identity.ErrForbidden
	}
	var status FileStatus
	var outcome, cleaned sql.NullString
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT status, outcome, cleaned_at FROM files WHERE id = ? AND workspace_id = ? AND owner_user_id = ?`), fileID, workspaceID, actor.UserID).Scan(&status, &outcome, &cleaned)
	if errors.Is(err, sql.ErrNoRows) {
		return UploadStatus{}, ErrNotFound
	}
	if err != nil {
		return UploadStatus{}, err
	}
	result := UploadStatus{State: string(status)}
	switch status {
	case Ready:
		result.State = "completed"
	case Failed:
		result.State = "failed"
		if outcome.Valid && outcome.String == "canceled" {
			result.State = "canceled"
		}
		result.CleanupPending = !cleaned.Valid
	}
	return result, nil
}

// BrowserUnacknowledged finds a creator's oldest unacknowledged browser operation.
func (s *Service) BrowserUnacknowledged(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (FileID, UploadStatus, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, UploadStatus{}, err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:create"); err != nil {
		tx.Rollback()
		return 0, UploadStatus{}, identity.ErrForbidden
	}
	var fileID FileID
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT f.id FROM browser_file_operations b JOIN files f ON f.id = b.file_id WHERE f.workspace_id = ? AND f.owner_user_id = ? AND b.acknowledged = 0 ORDER BY f.id LIMIT 1`), workspaceID, actor.UserID).Scan(&fileID)
	tx.Rollback()
	if errors.Is(err, sql.ErrNoRows) {
		return 0, UploadStatus{}, nil
	}
	if err != nil {
		return 0, UploadStatus{}, err
	}
	status, err := s.UploadStatus(ctx, actor, workspaceID, fileID)
	return fileID, status, err
}

// AcknowledgeBrowserOperation records that its creator saw a terminal outcome.
func (s *Service) AcknowledgeBrowserOperation(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:create"); err != nil {
		return identity.ErrForbidden
	}
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE browser_file_operations SET acknowledged = 1 WHERE file_id = ? AND EXISTS (SELECT 1 FROM files WHERE id = ? AND workspace_id = ? AND owner_user_id = ? AND status IN (?, ?))`), fileID, fileID, workspaceID, actor.UserID, Ready, Failed)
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
	return tx.Commit()
}

// CancelUpload cancels an unfinished operation; cleanup may continue afterward.
func (s *Service) CancelUpload(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:create"); err != nil {
		return identity.ErrForbidden
	}
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET status = ?, outcome = 'canceled', updated_at = ? WHERE id = ? AND workspace_id = ? AND owner_user_id = ? AND status = ?`), Failed, stamp(s.now()), fileID, workspaceID, actor.UserID, Pending)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		var outcome sql.NullString
		err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT outcome FROM files WHERE id = ? AND workspace_id = ? AND owner_user_id = ?`), fileID, workspaceID, actor.UserID).Scan(&outcome)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !outcome.Valid || outcome.String != "canceled" {
			return ErrNotReady
		}
	}
	return tx.Commit()
}

func (s *Service) Open(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) (File, io.ReadCloser, error) {
	file, err := s.Get(ctx, actor, workspaceID, fileID)
	if err != nil {
		return File{}, nil, err
	}
	reader, err := s.store.Get(ctx, s.storedObjectKey(file))
	if errors.Is(err, ErrObjectNotFound) {
		return File{}, nil, ErrNotFound
	}
	if err != nil {
		return File{}, nil, err
	}
	return file, reader, nil
}

// OpenVersion opens one retained ready version after verifying it belongs to
// the authorized file's version lineage. It is the binary boundary for version
// downloads; authorization and version membership checks stay in this service.
func (s *Service) OpenVersion(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID, versionID FileID) (File, io.ReadCloser, error) {
	if fileID == 0 || versionID == 0 {
		return File{}, nil, ErrNotFound
	}
	versions, err := s.Versions(ctx, actor, workspaceID, fileID)
	if err != nil {
		return File{}, nil, err
	}
	member := false
	for _, version := range versions {
		if version.ID == versionID {
			member = true
			break
		}
	}
	if !member {
		return File{}, nil, ErrNotFound
	}
	return s.Open(ctx, actor, workspaceID, versionID)
}

// OpenOwnerExport opens retained file content only for an authorized owner export.
func (s *Service) OpenOwnerExport(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID) (File, io.ReadCloser, error) {
	file, err := s.get(ctx, actor, workspaceID, fileID, true)
	if err != nil {
		return File{}, nil, err
	}
	reader, err := s.store.Get(ctx, s.storedObjectKey(file))
	if errors.Is(err, ErrObjectNotFound) {
		return File{}, nil, ErrNotFound
	}
	return file, reader, err
}

func (s *Service) authorizeOwnerExport(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID) error {
	export, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "exports:create")
	if err != nil || !export.Allows(identity.ResourceAttributes{}) {
		return identity.ErrForbidden
	}
	if _, err := s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, "files:read"); err != nil {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) reserve(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, name string, size int64, keyHash, requestHash string, expectedDigest *string, versionOf FileID, browser bool, audit identity.AuditContext) (result File, resultErr error) {
	defer func() {
		if errors.Is(resultErr, identity.ErrManagedWorkspaceCapacityUncertain) {
			resultErr = s.auth.ReportManagedCapacityUncertainty(ctx, actor, workspaceID, audit, resultErr)
		}
	}()
	if !s.store.ProvesSuccessfulPut() {
		return File{}, errors.Join(identity.ErrManagedWorkspaceCapacityUncertain, ErrNotSupported)
	}
	objectToken, err := id.New()
	if err != nil {
		return File{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:create"); err != nil {
		return File{}, identity.ErrForbidden
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "files")
	if err != nil {
		return File{}, err
	}
	if !available {
		return File{}, identity.ErrForbidden
	}
	if keyHash != "" {
		var previousWorkspace identity.WorkspaceID
		var previousOwner sql.NullInt64
		var previousRequest string
		var previousOutcome, previousDigest sql.NullString
		var previousID FileID
		err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT workspace_id, owner_user_id, operation_request_hash, COALESCE(terminal_error, outcome), expected_sha256, id FROM files WHERE operation_key_hash = ?`), keyHash).Scan(&previousWorkspace, &previousOwner, &previousRequest, &previousOutcome, &previousDigest, &previousID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return File{}, err
		}
		if err == nil {
			if previousWorkspace != workspaceID || !previousOwner.Valid || previousOwner.Int64 != int64(actor.UserID) || previousRequest != requestHash {
				return File{}, ErrOperationConflict
			}
			if previousOutcome.Valid {
				if outcomeErr := fileOutcomeError(previousOutcome.String); outcomeErr != nil {
					file := File{}
					if previousDigest.Valid {
						file.requestDigest = &previousDigest.String
					}
					return file, outcomeErr
				}
			}
			var previous File
			err = scanRow(tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT id, workspace_id, owner_user_id, object_key, original_name, detected_mime, size, sha256, status, created_at, updated_at FROM files WHERE id = ?`), previousID), &previous)
			if err != nil {
				return File{}, err
			}
			if previous.Status == Failed && previousDigest.Valid {
				previous.requestDigest = &previousDigest.String
			}
			if err := tx.Commit(); err != nil {
				return File{}, err
			}
			return previous, nil
		}
	}
	growthErr := s.checkGrowth(ctx, tx, workspaceID, size)
	// A streamed form without a declared size must resolve earlier browser outcomes first.
	if browser && size == 0 {
		var previous int
		if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT COUNT(*) FROM browser_file_operations b JOIN files f ON f.id = b.file_id WHERE f.workspace_id = ? AND f.owner_user_id = ? AND b.acknowledged = 0`), workspaceID, actor.UserID).Scan(&previous); err != nil {
			return File{}, err
		}
		if previous != 0 {
			return File{}, ErrNotReady
		}
	}
	var rejected bool
	if growthErr != nil {
		if keyHash == "" || !errors.Is(growthErr, ErrLimit) {
			return File{}, growthErr
		}
		rejected = true
		size = 0
	}
	file := File{WorkspaceID: workspaceID, OwnerUserID: &actor.UserID, OriginalName: name, Size: size, Status: Pending, CreatedAt: now, UpdatedAt: now}
	file.storageKey = s.objectKey(workspaceID, objectToken)
	var keyValue, requestValue, outcome, cleaned any
	if keyHash != "" {
		keyValue, requestValue = keyHash, requestHash
	}
	if rejected {
		file.Status, outcome, cleaned = Failed, "limit", stamp(now)
	}
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `
		INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, size, status, created_at, updated_at, tracked_staging, object_write_started, operation_key_hash, operation_request_hash, outcome, cleaned_at, expected_sha256)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, 0, ?, ?, ?, ?, ?)
		RETURNING id
	`), workspaceID, actor.UserID, file.storageKey, name, size, file.Status, stamp(now), stamp(now), keyValue, requestValue, outcome, cleaned, expectedDigest).Scan(&file.ID); err != nil {
		return File{}, err
	}
	root := file.ID
	if versionOf != 0 {
		if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO file_version_lineage (file_id, root_id, version_number) SELECT id, id, 1 FROM files WHERE id = ? AND workspace_id = ? AND status = ? ON CONFLICT (file_id) DO NOTHING`), versionOf, workspaceID, Ready); err != nil {
			return File{}, err
		}
		err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT v.root_id FROM file_version_lineage v JOIN files f ON f.id = v.file_id WHERE f.id = ? AND f.workspace_id = ? AND f.status = ?`), versionOf, workspaceID, Ready).Scan(&root)
		if errors.Is(err, sql.ErrNoRows) {
			return File{}, ErrNotFound
		}
		if err != nil {
			return File{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO file_version_lineage (file_id, root_id, version_number) SELECT ?, ?, COALESCE(MAX(version_number), 0) + 1 FROM file_version_lineage WHERE root_id = ?`), file.ID, root, root); err != nil {
		return File{}, err
	}
	if browser && !rejected {
		if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO browser_file_operations (file_id) VALUES (?)`), file.ID); err != nil {
			return File{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return File{}, err
	}
	if rejected {
		return File{}, ErrLimit
	}
	return file, nil
}

func (s *Service) checkGrowth(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, size int64) (resultErr error) {
	defer func() {
		var state interface{ SQLState() string }
		if resultErr != nil && !errors.Is(resultErr, ErrLimit) && !errors.Is(resultErr, identity.ErrManagedWorkspaceCapacityUncertain) && !errors.Is(resultErr, context.Canceled) && !errors.Is(resultErr, context.DeadlineExceeded) && !(errors.As(resultErr, &state) && state.SQLState() == "40001") {
			resultErr = fmt.Errorf("%w: %v", identity.ErrManagedWorkspaceCapacityUncertain, resultErr)
		}
	}()
	result, err := tx.ExecContext(ctx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return identity.ErrManagedWorkspaceCapacityUncertain
	}
	var used int64
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT COALESCE(SUM(size), 0) FROM files WHERE workspace_id = ?`), workspaceID).Scan(&used); err != nil {
		return err
	}
	if used < 0 {
		return identity.ErrManagedWorkspaceCapacityUncertain
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `WITH RECURSIVE ancestors(id) AS (
		SELECT CAST(? AS BIGINT) UNION SELECT r.managing_workspace_id FROM managed_workspace_relationships r JOIN ancestors a ON r.workspace_id = a.id
	), subtree(root, id) AS (
		SELECT id, id FROM ancestors UNION SELECT t.root, r.workspace_id FROM subtree t JOIN managed_workspace_relationships r ON r.managing_workspace_id = t.id
	)
	SELECT l.retained_file_bytes_limit,
		COALESCE((SELECT SUM(f.size) FROM files f JOIN subtree t ON t.id = f.workspace_id WHERE t.root = a.id), 0),
		(SELECT COUNT(*) FROM files f JOIN subtree t ON t.id = f.workspace_id WHERE t.root = a.id AND (f.size < 0 OR f.accounting_uncertain = 1 OR (f.status IN ('pending', 'failed') AND f.tracked_staging = 0)))
	FROM ancestors a LEFT JOIN managed_workspace_limits l ON l.workspace_id = a.id`), workspaceID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var limit sql.NullInt64
		var count, uncertain int64
		if err := rows.Scan(&limit, &count, &uncertain); err != nil {
			return err
		}
		if count < 0 || uncertain != 0 {
			return identity.ErrManagedWorkspaceCapacityUncertain
		}
		if size > 0 && limit.Valid && count > limit.Int64-size {
			return ErrLimit
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if size > 0 && used > s.maxWorkspaceBytes-size {
		return ErrLimit
	}
	return nil
}

type reservationWriter struct {
	io.Writer
	reserve func(int64) error
}

func (w *reservationWriter) Write(p []byte) (int, error) {
	if err := w.reserve(int64(len(p))); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}

func (s *Service) reserveChunk(ctx context.Context, actor identity.Principal, file File, token string, size int64) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, file.WorkspaceID, "files:create"); err != nil {
		return identity.ErrForbidden
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, file.WorkspaceID, "files")
	if err != nil {
		return err
	}
	if !available {
		return identity.ErrForbidden
	}
	if size == 0 {
		err = s.auth.LockManagedWorkspaceGraphInTx(ctx, tx)
	} else {
		err = s.checkGrowth(ctx, tx, file.WorkspaceID, size)
	}
	if err != nil {
		return err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET size = size + ?, updated_at = ? WHERE id = ? AND status = ? AND writer_started = 1 AND writer_token = ? AND writer_fenced = 0 AND updated_at > ?`), size, stamp(now), file.ID, Pending, token, stamp(now.Add(-UploadLeaseDuration)))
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
	return tx.Commit()
}

func (s *Service) renewWriter(ctx context.Context, actor identity.Principal, file File, token string) error {
	tx, err := s.contentTx(ctx, actor, file.WorkspaceID)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now()
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET updated_at = ? WHERE id = ? AND status = ? AND writer_started = 1 AND writer_token = ? AND writer_fenced = 0 AND accounting_uncertain = 0 AND updated_at > ?`), stamp(now), file.ID, Pending, token, stamp(now.Add(-UploadLeaseDuration)))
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
	return tx.Commit()
}

func (s *Service) contentTx(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (*sql.Tx, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	if err := s.auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		tx.Rollback()
		return nil, err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:create"); err != nil {
		tx.Rollback()
		return nil, identity.ErrForbidden
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "files")
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if !available {
		tx.Rollback()
		return nil, identity.ErrForbidden
	}
	return tx, nil
}

func (s *Service) completeDB(ctx context.Context, tx *sql.Tx, actor identity.Principal, file File, size int64, detected string, digest [32]byte, audit identity.AuditContext) (File, error) {
	now := s.now().UTC()
	var expected sql.NullString
	var reserved int64
	err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT expected_sha256, size FROM files WHERE id = ? AND workspace_id = ? AND status = ? AND storage_write_confirmed = 1 AND writer_token IS NOT NULL AND confirmed_object_key = object_key AND confirmed_writer_token = writer_token AND confirmed_provider = ? AND updated_at > ?`), file.ID, file.WorkspaceID, Pending, s.store.PublicationProvider(), stamp(now.Add(-UploadLeaseDuration))).Scan(&expected, &reserved)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, ErrNotReady
	}
	if err != nil {
		return File{}, err
	}
	if reserved != size || expected.Valid && expected.String != hex.EncodeToString(digest[:]) {
		return File{}, ErrNotReady
	}
	if err := s.transitionFile(ctx, tx, file.ID, Pending, Ready); err != nil {
		if errors.Is(err, ErrInvalidTransition) {
			return File{}, ErrNotReady
		}
		return File{}, err
	}
	sha := hex.EncodeToString(digest[:])
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `
		UPDATE files SET detected_mime = ?, size = ?, sha256 = ?
		WHERE id = ? AND workspace_id = ?
	`), detected, size, sha, file.ID, file.WorkspaceID)
	if err != nil {
		return File{}, err
	}
	if affected, err := result.RowsAffected(); err != nil {
		return File{}, err
	} else if affected != 1 {
		return File{}, ErrNotReady
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "file.uploaded", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: file.WorkspaceID, TargetType: "file", TargetKey: int64(file.ID),
		Action: "file.upload", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: now,
	}); err != nil {
		return File{}, err
	}
	if err := tx.Commit(); err != nil {
		return File{}, err
	}
	file.DetectedMIME = stringPtr(detected)
	file.SHA256 = stringPtr(sha)
	file.Size, file.Status, file.UpdatedAt = size, Ready, now
	return file, nil
}

func (s *Service) get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID FileID, ownerExport bool) (File, error) {
	if workspaceID == 0 {
		return File{}, ErrInvalidInput
	}
	if fileID == 0 {
		return File{}, ErrNotFound
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback()
	if ownerExport {
		if err := s.authorizeOwnerExport(ctx, tx, actor, workspaceID); err != nil {
			return File{}, err
		}
	} else if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "files:read"); err != nil {
		return File{}, identity.ErrForbidden
	}
	var file File
	row := tx.QueryRowContext(ctx, database.Rebind(s.driver, `
		SELECT id, workspace_id, owner_user_id, object_key, original_name, detected_mime,
			size, sha256, status, created_at, updated_at
		FROM files WHERE id = ? AND workspace_id = ? AND status = ?
	`), fileID, workspaceID, Ready)
	if err := scanRow(row, &file); errors.Is(err, sql.ErrNoRows) {
		return File{}, ErrNotFound
	} else if err != nil {
		return File{}, err
	}
	return file, nil
}

// dbExecutor is satisfied by both *sql.DB and *sql.Tx.
type dbExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// transitionFile validates and executes a state transition from fromStatus to toStatus for fileID.
// A nil db runs against the service database; pass an untyped nil, never a typed-nil *sql.Tx. It returns ErrInvalidTransition if the transition is
// disallowed by validTransitions or if the file in the database has already transitioned past fromStatus.
func (s *Service) transitionFile(ctx context.Context, db dbExecutor, fileID FileID, fromStatus, toStatus FileStatus) error {
	if !isValidTransition(fromStatus, toStatus) {
		return ErrInvalidTransition
	}
	if db == nil {
		db = s.db
	}
	result, err := db.ExecContext(ctx, database.Rebind(s.driver, `
		UPDATE files SET status = ?, updated_at = ?, outcome = CASE WHEN ? = 'failed' THEN COALESCE(outcome, 'failed') ELSE outcome END WHERE id = ? AND status = ?
	`), toStatus, stamp(s.now().UTC()), toStatus, fileID, fromStatus)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		var currentStatus FileStatus
		checkErr := db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT status FROM files WHERE id = ?`), fileID).Scan(&currentStatus)
		if errors.Is(checkErr, sql.ErrNoRows) {
			return ErrNotFound
		}
		if checkErr != nil {
			return checkErr
		}
		if !isValidTransition(currentStatus, toStatus) {
			return ErrInvalidTransition
		}
		return ErrNotReady
	}
	return nil
}

func (s *Service) markFailed(ctx context.Context, fileID FileID) {
	result, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET status = ?, updated_at = ?, outcome = COALESCE(outcome, 'failed') WHERE id = ? AND status = ? AND writer_fenced = 0`), Failed, stamp(s.now().UTC()), fileID, Pending)
	if err == nil {
		var count int64
		count, err = result.RowsAffected()
		if err == nil && count == 0 {
			err = ErrNotFound
		}
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "mark file failed", "file_id", fileID.String(), "error", err)
	}
}

func fileOutcomeError(outcome string) error {
	switch outcome {
	case "limit":
		return ErrLimit
	case "object_limit":
		return ErrObjectLimit
	case "invalid":
		return ErrInvalidInput
	default:
		return nil
	}
}

func (s *Service) markFailedOutcome(ctx context.Context, fileID FileID, token, outcome string, requestDigest *string) {
	var terminalError any
	if outcome == "object_limit" || outcome == "invalid" {
		terminalError = outcome
		outcome = "failed"
	}
	_, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET status = ?, updated_at = ?, outcome = ?, terminal_error = ?, expected_sha256 = ? WHERE id = ? AND status = ? AND writer_token = ? AND writer_fenced = 0`), Failed, stamp(s.now().UTC()), outcome, terminalError, requestDigest, fileID, Pending, token)
	if err != nil {
		s.logger.ErrorContext(ctx, "mark file failed", "file_id", fileID.String(), "error", err)
	}
}

func (s *Service) releaseUnpublishedReservation(ctx context.Context, db dbExecutor, fileID FileID) (bool, error) {
	result, err := db.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET size = 0, cleaned_at = ?, accounting_uncertain = 0 WHERE id = ? AND status = ? AND cleaned_at IS NULL AND tracked_staging = 1 AND object_write_started = 0 AND (writer_started = 0 OR staging_removed = 1)`), stamp(s.now()), fileID, Failed)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// CleanupStaleFiles fences tracked staging and objects before releasing reservations.
func (s *Service) CleanupStaleFiles(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.cleanupStaleFiles(ctx, cutoff, false)
}

// CleanupScheduledFiles shares the background scan budget across application instances.
func (s *Service) CleanupScheduledFiles(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.cleanupStaleFiles(ctx, cutoff, true)
}

func (s *Service) cleanupStaleFiles(ctx context.Context, cutoff time.Time, scheduled bool) (int64, error) {
	token, err := s.acquireReconciliationLease(ctx, scheduled)
	if err != nil || token == "" {
		return 0, err
	}
	defer s.releaseReconciliationLease(ctx, token)
	var after FileID
	if err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT cleanup_after FROM file_reconciliation_state WHERE id = 1 AND lease_token = ?`), token).Scan(&after); err != nil {
		return 0, err
	}
	type staleFile struct {
		id        FileID
		workspace identity.WorkspaceID
		key       string
		size      int64
		tracked   bool
	}
	load := func(after FileID) ([]staleFile, error) {
		rows, err := s.db.QueryContext(ctx, database.Rebind(s.driver, `SELECT id, workspace_id, object_key, size, tracked_staging FROM files WHERE cleaned_at IS NULL AND ((status = ? AND updated_at <= ?) OR status = ?) AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = files.workspace_id) AND id > ? ORDER BY id LIMIT 16`), Pending, stamp(cutoff), Failed, after)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var stale []staleFile
		for rows.Next() {
			var file staleFile
			if err := rows.Scan(&file.id, &file.workspace, &file.key, &file.size, &file.tracked); err != nil {
				return nil, err
			}
			stale = append(stale, file)
		}
		return stale, rows.Err()
	}
	stale, err := load(after)
	if err != nil {
		return 0, err
	}
	if len(stale) == 0 && after != 0 {
		stale, err = load(0)
		if err != nil {
			return 0, err
		}
	}
	var cleaned int64
	var cleanupErr error
	for _, file := range stale {
		if err := s.advanceReconciliationCursor(ctx, token, "cleanup_after", file.id); err != nil {
			return cleaned, errors.Join(cleanupErr, err)
		}
		err := func() error {
			tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
			if err != nil {
				return err
			}
			defer tx.Rollback()
			if err := s.auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
				return err
			}
			var deleted bool
			if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT EXISTS (SELECT 1 FROM managed_workspace_deletions WHERE workspace_id = ?)`), file.workspace).Scan(&deleted); err != nil {
				return err
			}
			if deleted {
				return nil
			}
			if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `
				UPDATE files SET status = ?, outcome = COALESCE(outcome, 'failed') WHERE id = ? AND status = ? AND updated_at <= ?
			`), Failed, file.id, Pending, stamp(cutoff)); err != nil {
				return err
			}
			var status FileStatus
			if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT status FROM files WHERE id = ?`), file.id).Scan(&status); errors.Is(err, sql.ErrNoRows) {
				return nil
			} else if err != nil {
				return err
			}
			if status != Failed {
				return nil
			}
			released, err := s.releaseUnpublishedReservation(ctx, tx, file.id)
			if err != nil {
				return err
			}
			if released {
				if err := tx.Commit(); err != nil {
					return err
				}
				cleaned++
				return nil
			}
			if !file.tracked {
				return errors.Join(ErrNotSupported, tx.Commit())
			}
			if err := s.store.FenceAndDelete(ctx, file.key); err != nil {
				return errors.Join(err, tx.Commit())
			}
			result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE files SET size = 0, cleaned_at = ?, accounting_uncertain = 0 WHERE id = ? AND status = ? AND cleaned_at IS NULL`), stamp(s.now()), file.id, Failed)
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			cleaned += count
			return nil
		}()
		if err != nil {
			s.logger.ErrorContext(ctx, "file cleanup unresolved; reservation retained and retry scheduled", "workspace_id", file.workspace.String(), "file_id", file.id.String(), "retained_bytes", file.size, "tracked_staging", file.tracked, "fencing_unsupported", errors.Is(err, ErrNotSupported), "operator_action", "Keep the reservation until writer quiescence and object removal are independently proven.", "error", err)
			cleanupErr = errors.Join(cleanupErr, err)
		}
	}
	return cleaned, errors.Join(cleanupErr, s.reconcileUncertainReservations(ctx, token), s.reconcileReadyAccounting(ctx, token))
}

// CleanupStale is an alias for CleanupStaleFiles.
func (s *Service) CleanupStale(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.CleanupStaleFiles(ctx, cutoff)
}

func scan(rows *sql.Rows) (File, error) {
	var file File
	err := scanRow(rows, &file)
	return file, err
}

type scanner interface {
	Scan(...any) error
}

func scanRow(row scanner, file *File, extra ...any) error {
	var detected, digest sql.NullString
	var owner sql.NullInt64
	var createdAt, updatedAt string
	dest := []any{&file.ID, &file.WorkspaceID, &owner, &file.storageKey, &file.OriginalName, &detected, &file.Size, &digest, &file.Status, &createdAt, &updatedAt}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return err
	}
	var err error
	file.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return err
	}
	file.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return err
	}
	if owner.Valid {
		ownerID := identity.UserID(owner.Int64)
		file.OwnerUserID = &ownerID
	}
	if detected.Valid {
		file.DetectedMIME = &detected.String
	}
	if digest.Valid {
		file.SHA256 = &digest.String
	}
	return nil
}

func inspect(source io.Reader, target io.Writer, maximum int64, hash hash.Hash) (int64, string, [32]byte, error) {
	if hash == nil {
		hash = sha256.New()
	}
	prefix := &prefixWriter{}
	count, err := io.Copy(target, io.LimitReader(io.TeeReader(io.TeeReader(source, hash), prefix), maximum+1))
	if err != nil {
		return 0, "", [32]byte{}, err
	}
	if count < 1 {
		return 0, "", [32]byte{}, ErrInvalidInput
	}
	if count > maximum {
		return 0, "", [32]byte{}, ErrObjectLimit
	}
	detected, _, err := mime.ParseMediaType(http.DetectContentType(prefix.bytes))
	if err != nil {
		return 0, "", [32]byte{}, ErrInvalidInput
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return count, detected, digest, nil
}

type prefixWriter struct{ bytes []byte }

func (w *prefixWriter) Write(value []byte) (int, error) {
	length := len(value)
	if len(w.bytes) < 512 {
		remaining := 512 - len(w.bytes)
		if len(value) > remaining {
			value = value[:remaining]
		}
		w.bytes = append(w.bytes, value...)
	}
	return length, nil
}

func validContent(name, detected string) bool {
	expected := mimeByExtension(filepath.Ext(name))
	if expected == "" || !allowedMIME(detected) {
		return false
	}
	return expected == detected
}

func allowedDeclaredType(value, name string) bool {
	expected := mimeByExtension(filepath.Ext(name))
	if expected == "" {
		return false
	}
	if strings.TrimSpace(value) == "" {
		return true
	}
	detected, _, err := mime.ParseMediaType(value)
	if err != nil || !allowedMIME(detected) {
		return false
	}
	extension := strings.ToLower(filepath.Ext(name))
	return expected == detected || (extension == ".csv" && detected == "text/csv") || detected == "application/octet-stream"
}

func allowedMIME(value string) bool {
	switch value {
	case "text/plain", "text/csv", "application/pdf", "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func mimeByExtension(extension string) string {
	switch strings.ToLower(extension) {
	case ".txt", ".csv":
		return "text/plain"
	case ".pdf":
		return "application/pdf"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return ""
	}
}

func safeFilename(value string) (string, error) {
	value = strings.ReplaceAll(value, "\\", "/")
	name := filepath.Base(value)
	if name == "." || name == ".." || name == "" || len(name) > 255 || strings.TrimSpace(name) == "" || strings.ContainsAny(name, "/\x00\r\n") {
		return "", ErrInvalidInput
	}
	for _, character := range name {
		if character < 0x20 || character == 0x7f {
			return "", ErrInvalidInput
		}
	}
	return name, nil
}

// objectKey uses an opaque token, not the integer file key, so the key exists
// before the row is inserted and never exposes the key.
func (s *Service) objectKey(workspaceID identity.WorkspaceID, token string) string {
	if s.prefix == "" {
		return workspaceID.String() + "/" + token
	}
	return s.prefix + "/" + workspaceID.String() + "/" + token
}

// storedObjectKey returns the key recorded at reservation time. Every file read
// from the database carries one.
func (s *Service) storedObjectKey(file File) string {
	return file.storageKey
}

func stringPtr(value string) *string { return &value }

func stamp(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }
