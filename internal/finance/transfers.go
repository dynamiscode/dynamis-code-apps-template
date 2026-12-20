package finance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type TransferInput struct {
	AccountID                       AccountID
	DestinationAccountID            AccountID
	TransferID                      MovementID
	Amount                          string
	Locale                          string
	EffectiveOn                     string
	Reason                          string
	OperationKey                    string
	ExpectedBalanceMinor            string
	ExpectedRevision                string
	ExpectedDestinationBalanceMinor string
	ExpectedDestinationRevision     string
}

type TransferResult struct {
	ID                    MovementID `json:"id"`
	SourceMovementID      MovementID `json:"sourceMovementId"`
	DestinationMovementID MovementID `json:"destinationMovementId"`
}

func (s *Service) Transfer(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input TransferInput) (TransferResult, error) {
	for attempt := 0; ; attempt++ {
		result, err := s.transfer(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return TransferResult{}, err
		}
	}
}

func (s *Service) transfer(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input TransferInput) (TransferResult, error) {
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	correction := input.TransferID != 0
	if input.AccountID <= 0 || input.OperationKey == "" || !validText(input.OperationKey, 200) || (correction && (input.Reason == "" || !validText(input.Reason, 1000))) || (!correction && (input.DestinationAccountID <= 0 || input.AccountID == input.DestinationAccountID)) {
		return TransferResult{}, ErrInvalidInput
	}
	if _, err := time.Parse("2006-01-02", input.EffectiveOn); err != nil {
		return TransferResult{}, ErrInvalidInput
	}
	values := []*string{&input.ExpectedBalanceMinor, &input.ExpectedRevision, &input.ExpectedDestinationBalanceMinor, &input.ExpectedDestinationRevision}
	expected := make([]int64, 4)
	for i, value := range values {
		n, err := strconv.ParseInt(*value, 10, 64)
		if err != nil || n < 0 || (i%2 == 1 && n == 0) {
			return TransferResult{}, ErrInvalidInput
		}
		expected[i] = n
		*value = strconv.FormatInt(n, 10)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return TransferResult{}, err
	}
	defer tx.Rollback()
	for _, p := range []identity.Permission{"finance_accounts:read", "finance_accounts:update", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, p); err != nil {
			return TransferResult{}, err
		}
	}
	if correction {
		var role identity.Role
		if err := tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role); err != nil || (role != identity.Owner && role != identity.Admin) {
			return TransferResult{}, identity.ErrForbidden
		}
	}
	var originalID int64
	var originalAmount int64
	var originalDate string
	if correction {
		err = tx.QueryRowContext(ctx, `SELECT id,destination_account_id,amount_minor,effective_on FROM finance_transfers WHERE workspace_id=$1 AND source_account_id=$2 AND source_movement_id=$3 AND correction_of IS NULL`, workspace, input.AccountID, input.TransferID).Scan(&originalID, &input.DestinationAccountID, &originalAmount, &originalDate)
		if errors.Is(err, sql.ErrNoRows) {
			return TransferResult{}, identity.ErrNotFound
		}
		if err != nil {
			return TransferResult{}, err
		}
	}
	type accountState struct {
		currency, opening string
		archived          bool
		revision          int64
	}
	states := map[AccountID]accountState{}
	first, second := input.AccountID, input.DestinationAccountID
	if first > second {
		first, second = second, first
	}
	for _, id := range []AccountID{first, second} {
		var a accountState
		err := tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,opening_on,archived,revision`, workspace, id).Scan(&a.currency, &a.opening, &a.archived, &a.revision)
		if errors.Is(err, sql.ErrNoRows) {
			return TransferResult{}, identity.ErrNotFound
		}
		if err != nil {
			return TransferResult{}, err
		}
		states[id] = a
	}
	for _, id := range []AccountID{input.AccountID, input.DestinationAccountID} {
		if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(id)); err != nil {
			return TransferResult{}, err
		}
	}
	source, destination := states[input.AccountID], states[input.DestinationAccountID]
	if source.currency != destination.currency {
		return TransferResult{}, ErrInvalidInput
	}
	amount := originalAmount
	if !correction {
		amount, err = transactions.ParseAmount(input.Amount, source.currency, input.Locale)
		if err != nil || amount <= 0 {
			return TransferResult{}, ErrInvalidInput
		}
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	encoded, err := json.Marshal(input)
	if err != nil {
		return TransferResult{}, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	var existing TransferResult
	var existingHash string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT source_movement_id,destination_movement_id,request_hash,created_by FROM finance_transfers WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existing.SourceMovementID, &existing.DestinationMovementID, &existingHash, &creator)
	if err == nil {
		if creator != actor.UserID || existingHash != hash {
			return TransferResult{}, ErrConflict
		}
		existing.ID = existing.SourceMovementID
		if err := tx.Commit(); err != nil {
			return TransferResult{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return TransferResult{}, err
	}
	for _, id := range []AccountID{input.AccountID, input.DestinationAccountID} {
		if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(id)); err != nil {
			return TransferResult{}, err
		}
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
		return TransferResult{}, err
	}
	if used {
		return TransferResult{}, ErrConflict
	}
	if source.archived || destination.archived || source.revision != expected[1] || destination.revision != expected[3] {
		return TransferResult{}, ErrConflict
	}
	if input.EffectiveOn < source.opening || input.EffectiveOn < destination.opening || (correction && input.EffectiveOn < originalDate) {
		return TransferResult{}, ErrInvalidInput
	}
	if correction {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_transfers WHERE workspace_id=$1 AND correction_of=$2)`, workspace, originalID).Scan(&used); err != nil {
			return TransferResult{}, err
		}
		if used {
			return TransferResult{}, ErrConflict
		}
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return TransferResult{}, err
	}
	for i, id := range []AccountID{input.AccountID, input.DestinationAccountID} {
		var balance int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on <= $3`, workspace, id, today).Scan(&balance); err != nil {
			return TransferResult{}, err
		}
		if balance != expected[i*2] {
			return TransferResult{}, ErrConflict
		}
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var transferID int64
	var parent any
	if correction {
		parent = originalID
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_transfers (workspace_id,source_account_id,destination_account_id,amount_minor,effective_on,operation_key,request_hash,correction_of,reason,created_by,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, input.AccountID, input.DestinationAccountID, amount, input.EffectiveOn, input.OperationKey, hash, parent, input.Reason, actor.UserID, created).Scan(&transferID)
	if err != nil {
		return TransferResult{}, err
	}
	signed := -amount
	kind := "transfer"
	if correction {
		signed = amount
		kind = "transfer_correction"
	}
	var result TransferResult
	for i, id := range []AccountID{input.AccountID, input.DestinationAccountID} {
		key := input.OperationKey
		if i == 1 {
			key = "transfer-side:" + strconv.FormatInt(transferID, 10)
		}
		var movement MovementID
		if err := tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements (workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, workspace, id, signed, input.EffectiveOn, kind, strconv.FormatInt(transferID, 10), actor.UserID, created, key).Scan(&movement); err != nil {
			return TransferResult{}, err
		}
		if i == 0 {
			result.SourceMovementID = movement
		} else {
			result.DestinationMovementID = movement
		}
		signed = -signed
		var negative bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running < 0)`, workspace, id).Scan(&negative); err != nil {
			return TransferResult{}, err
		}
		if negative {
			return TransferResult{}, ErrInvalidInput
		}
		if _, err := tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
			return TransferResult{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_transfers SET source_movement_id=$1,destination_movement_id=$2 WHERE workspace_id=$3 AND id=$4`, result.SourceMovementID, result.DestinationMovementID, workspace, transferID); err != nil {
		return TransferResult{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.transfer.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(input.AccountID), Action: "finance.transfer.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return TransferResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return TransferResult{}, err
	}
	result.ID = result.SourceMovementID
	return result, nil
}
