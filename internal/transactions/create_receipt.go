package transactions

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// CreateCommitted reports only a durable creation by the current actor.
func (s *Service) CreateCommitted(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, key string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err := s.authorizeCreate(ctx, tx, actor, workspace, s.auth.FeatureAvailableReadTx); err != nil {
		return false, err
	}
	var committed bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM transactions_create_receipts WHERE workspace_id = $1 AND user_id = $2 AND request_id = $3 AND entry_id IS NOT NULL)`, workspace, actor.UserID, key).Scan(&committed)
	return committed, err
}

// Only the transaction that inserts the claim may apply the financial effects.
func claimCreate(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, user identity.UserID, input Input) (EntryID, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return 0, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	result, err := tx.ExecContext(ctx, `INSERT INTO transactions_create_receipts (workspace_id, user_id, request_id, payload_hash) VALUES ($1,$2,$3,$4) ON CONFLICT (workspace_id, user_id, request_id) DO NOTHING`, workspace, user, input.RequestID, hash)
	if err != nil {
		return 0, err
	}
	if n, err := result.RowsAffected(); err != nil || n == 1 {
		return 0, err
	}
	var previous string
	var id EntryID
	if err := tx.QueryRowContext(ctx, `SELECT payload_hash, entry_id FROM transactions_create_receipts WHERE workspace_id = $1 AND user_id = $2 AND request_id = $3`, workspace, user, input.RequestID).Scan(&previous, &id); err != nil {
		return 0, err
	}
	if previous != hash {
		return 0, usecases.ErrIdempotencyConflict
	}
	return id, nil
}
