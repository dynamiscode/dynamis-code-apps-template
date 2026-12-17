package usecases

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// SQLIdempotencyStore persists completed responses in
// use_case_idempotency_records for SQLite and PostgreSQL. It implements both
// IdempotencyStore and ScopedIdempotencyStore; the kernel uses the scoped
// columns so actor, workspace, use-case, and key isolation are enforced by the
// table primary key.
type SQLIdempotencyStore struct {
	db     *sql.DB
	driver config.DatabaseDriver
	now    func() time.Time
}

func NewSQLIdempotencyStore(db *sql.DB, driver config.DatabaseDriver, now func() time.Time) (*SQLIdempotencyStore, error) {
	if db == nil {
		return nil, fmt.Errorf("use-case idempotency store requires a database")
	}
	if driver != config.SQLite && driver != config.Postgres {
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
	if now == nil {
		now = time.Now
	}
	return &SQLIdempotencyStore{db: db, driver: driver, now: now}, nil
}

// Get implements the unscoped IdempotencyStore contract for callers that only
// have an opaque key. Scoped kernel persistence uses GetScoped.
func (s *SQLIdempotencyStore) Get(ctx context.Context, key string) (StoredResponse, bool, error) {
	return s.get(ctx, idempotencyRecordKey{keyHash: key})
}

func (s *SQLIdempotencyStore) Put(ctx context.Context, key string, value StoredResponse) error {
	return s.put(ctx, idempotencyRecordKey{keyHash: key}, value)
}

func (s *SQLIdempotencyStore) GetScoped(ctx context.Context, scope IdempotencyScope) (StoredResponse, bool, error) {
	return s.get(ctx, scopedIdempotencyRecordKey(scope))
}

func (s *SQLIdempotencyStore) PutScoped(ctx context.Context, scope IdempotencyScope, value StoredResponse) error {
	return s.put(ctx, scopedIdempotencyRecordKey(scope), value)
}

type idempotencyRecordKey struct {
	keyHash       string
	principalKind string
	principalKey  int64
	workspaceID   int64
	operation     string
}

func scopedIdempotencyRecordKey(scope IdempotencyScope) idempotencyRecordKey {
	return idempotencyRecordKey{
		keyHash:       scope.Hash(),
		principalKind: scope.PrincipalKind,
		principalKey:  scope.PrincipalKey,
		workspaceID:   int64(scope.WorkspaceID),
		operation:     scope.Operation,
	}
}

func (s *SQLIdempotencyStore) get(ctx context.Context, key idempotencyRecordKey) (StoredResponse, bool, error) {
	if err := ctx.Err(); err != nil {
		return StoredResponse{}, false, err
	}
	var requestHash, resultJSON, expiresAtText string
	err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `
		SELECT request_hash, result_json, expires_at
		FROM use_case_idempotency_records
		WHERE key_hash = ? AND principal_kind = ? AND principal_key = ? AND workspace_id = ? AND operation = ?`),
		key.keyHash, key.principalKind, key.principalKey, key.workspaceID, key.operation,
	).Scan(&requestHash, &resultJSON, &expiresAtText)
	if errors.Is(err, sql.ErrNoRows) {
		return StoredResponse{}, false, nil
	}
	if err != nil {
		return StoredResponse{}, false, fmt.Errorf("read use-case idempotency record: %w", err)
	}
	expiresAt, err := parseUseCaseTimestamp(expiresAtText)
	if err != nil {
		return StoredResponse{}, false, fmt.Errorf("parse use-case idempotency expiry: %w", err)
	}
	if !expiresAt.IsZero() && !s.now().UTC().Before(expiresAt) {
		if _, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `
			DELETE FROM use_case_idempotency_records
			WHERE key_hash = ? AND principal_kind = ? AND principal_key = ? AND workspace_id = ? AND operation = ? AND expires_at = ?`),
			key.keyHash, key.principalKind, key.principalKey, key.workspaceID, key.operation, expiresAtText,
		); err != nil {
			return StoredResponse{}, false, fmt.Errorf("delete expired use-case idempotency record: %w", err)
		}
		return StoredResponse{}, false, nil
	}
	return StoredResponse{
		Response:    json.RawMessage(append([]byte(nil), resultJSON...)),
		RequestHash: requestHash,
		ExpiresAt:   expiresAt,
	}, true, nil
}

func (s *SQLIdempotencyStore) put(ctx context.Context, key idempotencyRecordKey, value StoredResponse) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := s.now().UTC()
	// First-wins: keep an unexpired record, but replace a row whose expiry has
	// passed so the same key can be reused. Delete only the exact expired row
	// observed, avoiding removal of a concurrent refresh.
	var expiresAtText string
	args := []any{key.keyHash, key.principalKind, key.principalKey, key.workspaceID, key.operation}
	err := s.db.QueryRowContext(ctx, database.Rebind(s.driver, `
		SELECT expires_at FROM use_case_idempotency_records
		WHERE key_hash = ? AND principal_kind = ? AND principal_key = ? AND workspace_id = ? AND operation = ?`),
		args...,
	).Scan(&expiresAtText)
	switch {
	case err == nil:
		expiresAt, parseErr := parseUseCaseTimestamp(expiresAtText)
		if parseErr != nil {
			return fmt.Errorf("parse use-case idempotency expiry: %w", parseErr)
		}
		if expiresAt.IsZero() || now.Before(expiresAt) {
			return nil
		}
		if _, err := s.db.ExecContext(ctx, database.Rebind(s.driver, `
			DELETE FROM use_case_idempotency_records
			WHERE key_hash = ? AND principal_kind = ? AND principal_key = ? AND workspace_id = ? AND operation = ? AND expires_at = ?`),
			append(args, expiresAtText)...,
		); err != nil {
			return fmt.Errorf("delete expired use-case idempotency record: %w", err)
		}
	case errors.Is(err, sql.ErrNoRows):
	default:
		return fmt.Errorf("read use-case idempotency record: %w", err)
	}
	_, err = s.db.ExecContext(ctx, database.Rebind(s.driver, `
		INSERT INTO use_case_idempotency_records (
			key_hash, principal_kind, principal_key, workspace_id, operation,
			request_hash, result_json, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (key_hash, principal_kind, principal_key, workspace_id, operation) DO NOTHING`),
		key.keyHash, key.principalKind, key.principalKey, key.workspaceID, key.operation,
		value.RequestHash, string(value.Response), stampUseCaseTime(now), stampUseCaseTime(value.ExpiresAt),
	)
	if err != nil {
		return fmt.Errorf("write use-case idempotency record: %w", err)
	}
	return nil
}

func parseUseCaseTimestamp(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}

func stampUseCaseTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}
