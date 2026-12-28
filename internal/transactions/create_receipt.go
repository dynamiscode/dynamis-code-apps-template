package transactions

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type CreateReceipt struct {
	Committed bool
	Canceled  bool
}

func (s *Service) CheckCreate(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, key string) (CreateReceipt, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return CreateReceipt{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeCreate(ctx, tx, actor, workspace, s.auth.FeatureAvailableReadTx); err != nil {
		return CreateReceipt{}, err
	}
	receipt, err := readCreateReceipt(ctx, tx, workspace, actor.UserID, key)
	if errors.Is(err, sql.ErrNoRows) {
		return CreateReceipt{}, nil
	}
	return receipt, err
}

func readCreateReceipt(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, user identity.UserID, key string) (CreateReceipt, error) {
	var committed bool
	if err := tx.QueryRowContext(ctx, `SELECT entry_id IS NOT NULL FROM transactions_create_receipts WHERE workspace_id = $1 AND user_id = $2 AND request_id = $3`, workspace, user, key).Scan(&committed); err != nil {
		return CreateReceipt{}, err
	}
	return CreateReceipt{Committed: committed, Canceled: !committed}, nil
}

const insertCreateReceipt = `INSERT INTO transactions_create_receipts (workspace_id, user_id, request_id, payload_hash) VALUES ($1,$2,$3,$4) ON CONFLICT (workspace_id, user_id, request_id) DO NOTHING`

// CancelCreate competes for the same claim as Create. Only cancellation commits a claim without an entry.
func (s *Service) CancelCreate(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, key string) (CreateReceipt, error) {
	if key == "" {
		return CreateReceipt{}, ErrInvalidInput
	}
	return retrySerialization(ctx, func() (CreateReceipt, error) {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return CreateReceipt{}, err
		}
		defer tx.Rollback()
		if err := s.authorizeCreate(ctx, tx, actor, workspace, s.auth.FeatureAvailableInTx); err != nil {
			return CreateReceipt{}, err
		}
		if _, err := tx.ExecContext(ctx, insertCreateReceipt, workspace, actor.UserID, key, "canceled"); err != nil {
			return CreateReceipt{}, err
		}
		receipt, err := readCreateReceipt(ctx, tx, workspace, actor.UserID, key)
		if err != nil {
			return CreateReceipt{}, err
		}
		if err := tx.Commit(); err != nil {
			return CreateReceipt{}, err
		}
		return receipt, nil
	})
}

// Only the transaction that inserts the claim may apply the financial effects.
func claimCreate(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, user identity.UserID, input Input) (EntryID, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return 0, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	result, err := tx.ExecContext(ctx, insertCreateReceipt, workspace, user, input.RequestID, hash)
	if err != nil {
		return 0, err
	}
	if n, err := result.RowsAffected(); err != nil || n == 1 {
		return 0, err
	}
	var previous string
	var id sql.Null[EntryID]
	if err := tx.QueryRowContext(ctx, `SELECT payload_hash, entry_id FROM transactions_create_receipts WHERE workspace_id = $1 AND user_id = $2 AND request_id = $3`, workspace, user, input.RequestID).Scan(&previous, &id); err != nil {
		return 0, err
	}
	if !id.Valid || previous != hash {
		return 0, usecases.ErrIdempotencyConflict
	}
	return id.V, nil
}
