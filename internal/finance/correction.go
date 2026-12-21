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

type CorrectionInput struct {
	AccountID            AccountID
	MovementID           MovementID
	EffectiveOn          string
	Reason               string
	OperationKey         string
	ExpectedBalanceMinor string
	ExpectedRevision     string
}

func (s *Service) CorrectDirect(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input CorrectionInput) (DirectResult, error) {
	for attempt := 0; ; attempt++ {
		result, err := s.correctDirect(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return DirectResult{}, err
		}
	}
}

func (s *Service) correctDirect(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input CorrectionInput) (DirectResult, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.AccountID <= 0 || input.MovementID <= 0 || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return DirectResult{}, ErrInvalidInput
	}
	if _, err := time.Parse("2006-01-02", input.EffectiveOn); err != nil {
		return DirectResult{}, ErrInvalidInput
	}
	expected, err := strconv.ParseInt(input.ExpectedBalanceMinor, 10, 64)
	if err != nil || expected < 0 {
		return DirectResult{}, ErrInvalidInput
	}
	input.ExpectedBalanceMinor = strconv.FormatInt(expected, 10)
	expectedRevision, err := strconv.ParseInt(input.ExpectedRevision, 10, 64)
	if err != nil || expectedRevision < 1 {
		return DirectResult{}, ErrInvalidInput
	}
	input.ExpectedRevision = strconv.FormatInt(expectedRevision, 10)
	encoded, err := json.Marshal(input)
	if err != nil {
		return DirectResult{}, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return DirectResult{}, err
	}
	defer tx.Rollback()
	for _, permission := range []identity.Permission{"finance_accounts:read", "finance_accounts:update", "transactions:read", "transactions:void"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return DirectResult{}, err
		}
	}
	var role identity.Role
	if err := tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role); err != nil {
		return DirectResult{}, identity.ErrForbidden
	}
	if role != identity.Owner && role != identity.Admin {
		return DirectResult{}, identity.ErrForbidden
	}
	var revision int64
	var archived bool
	err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision, archived`, workspace, input.AccountID).Scan(&revision, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return DirectResult{}, identity.ErrNotFound
	}
	if err != nil {
		return DirectResult{}, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
		return DirectResult{}, err
	}
	var existing DirectResult
	var existingHash string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT movement_id, transaction_id, request_hash, created_by FROM finance_direct_movements WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existing.MovementID, &existing.TransactionID, &existingHash, &creator)
	if err == nil {
		if creator != actor.UserID || existingHash != hash {
			return DirectResult{}, ErrConflict
		}
		if err := tx.Commit(); err != nil {
			return DirectResult{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return DirectResult{}, err
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
		return DirectResult{}, err
	}
	if err := s.authorizeMovementDebts(ctx, tx, actor, workspace, input.MovementID); err != nil {
		return DirectResult{}, err
	}
	var allocated bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_debts WHERE workspace_id=$1 AND loan_movement_id=$2) OR EXISTS(SELECT 1 FROM finance_debt_repayments WHERE workspace_id=$1 AND movement_id=$2)`, workspace, input.MovementID).Scan(&allocated); err != nil {
		return DirectResult{}, err
	}
	if allocated {
		return DirectResult{}, ErrConflict
	}
	if archived || revision != expectedRevision {
		return DirectResult{}, ErrConflict
	}
	var operationUsed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&operationUsed); err != nil {
		return DirectResult{}, err
	}
	if operationUsed {
		return DirectResult{}, ErrConflict
	}
	var sourceID int64
	var originalAmount int64
	var originalDate string
	var transactionID transactions.EntryID
	err = tx.QueryRowContext(ctx, `SELECT d.id,d.transaction_id,m.amount_minor,m.effective_on FROM finance_direct_movements d JOIN finance_account_movements m ON m.workspace_id=d.workspace_id AND m.id=d.movement_id JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id WHERE d.workspace_id=$1 AND d.account_id=$2 AND m.id=$3 AND m.source_type='direct' AND d.correction_of IS NULL AND e.voided_at IS NULL`, workspace, input.AccountID, input.MovementID).Scan(&sourceID, &transactionID, &originalAmount, &originalDate)
	if errors.Is(err, sql.ErrNoRows) {
		return DirectResult{}, identity.ErrNotFound
	}
	if err != nil {
		return DirectResult{}, err
	}
	if input.EffectiveOn < originalDate {
		return DirectResult{}, ErrInvalidInput
	}
	var receiptLinked bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_receipt_allocations WHERE direct_id=$1)`, sourceID).Scan(&receiptLinked); err != nil {
		return DirectResult{}, err
	}
	if receiptLinked {
		return DirectResult{}, ErrConflict
	}
	var corrected bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_direct_movements WHERE workspace_id=$1 AND correction_of=$2)`, workspace, sourceID).Scan(&corrected); err != nil {
		return DirectResult{}, err
	}
	if corrected {
		return DirectResult{}, ErrConflict
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return DirectResult{}, err
	}
	var balance int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on <= $3`, workspace, input.AccountID, today).Scan(&balance); err != nil {
		return DirectResult{}, err
	}
	if balance != expected {
		return DirectResult{}, ErrConflict
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var correctionID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_direct_movements (workspace_id,account_id,transaction_id,operation_key,request_hash,counterparty,support_reference,correction_of,reason,created_by,created_at) VALUES ($1,$2,$3,$4,$5,'','',$6,$7,$8,$9) RETURNING id`, workspace, input.AccountID, transactionID, input.OperationKey, hash, sourceID, input.Reason, actor.UserID, created).Scan(&correctionID); err != nil {
		return DirectResult{}, err
	}
	var movementID MovementID
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements (workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES ($1,$2,$3,$4,'direct_correction',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, -originalAmount, input.EffectiveOn, strconv.FormatInt(correctionID, 10), actor.UserID, created, input.OperationKey).Scan(&movementID); err != nil {
		return DirectResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_direct_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movementID, workspace, correctionID); err != nil {
		return DirectResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO transactions_entry_corrections (workspace_id,entry_id,effective_on,reason,created_by,created_at) VALUES ($1,$2,$3,$4,$5,$6)`, workspace, transactionID, input.EffectiveOn, input.Reason, actor.UserID, created); err != nil {
		return DirectResult{}, err
	}
	var negative bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on, id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running < 0)`, workspace, input.AccountID).Scan(&negative); err != nil {
		return DirectResult{}, err
	}
	if negative {
		return DirectResult{}, ErrInvalidInput
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
		return DirectResult{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.direct.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(input.AccountID), Action: "finance.direct.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return DirectResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return DirectResult{}, err
	}
	return DirectResult{MovementID: movementID, TransactionID: transactionID}, nil
}
