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

type DirectInput struct {
	AccountID            AccountID
	Direction            string
	Amount               string
	Locale               string
	EffectiveOn          string
	Description          string
	CategoryID           *transactions.CategoryID
	ReceiptCategory      string
	Counterparty         string
	Reference            string
	PaymentMethod        string
	OperationKey         string
	ExpectedBalanceMinor string
	ExpectedRevision     string
}

type DirectResult struct {
	MovementID    MovementID           `json:"id"`
	TransactionID transactions.EntryID `json:"transactionId"`
}

func (s *Service) RecordDirect(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input DirectInput) (DirectResult, error) {
	for attempt := 0; ; attempt++ {
		result, err := s.recordDirect(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return DirectResult{}, err
		}
	}
}

func (s *Service) recordDirect(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input DirectInput) (DirectResult, error) {
	input.Direction = strings.TrimSpace(input.Direction)
	input.Description = strings.TrimSpace(input.Description)
	input.ReceiptCategory = strings.TrimSpace(input.ReceiptCategory)
	input.Counterparty = strings.TrimSpace(input.Counterparty)
	input.Reference = strings.TrimSpace(input.Reference)
	input.PaymentMethod = strings.TrimSpace(input.PaymentMethod)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.AccountID <= 0 || (input.Direction != "in" && input.Direction != "out") || input.OperationKey == "" || !validText(input.OperationKey, 200) || input.Description == "" || !validText(input.Description, 200) || !validText(input.Counterparty, 200) || !validText(input.Reference, 1000) {
		return DirectResult{}, ErrInvalidInput
	}
	if !validText(input.ReceiptCategory, 200) || (input.Direction == "in" && (input.ReceiptCategory == "" || input.CategoryID != nil)) || (input.Direction == "out" && (input.ReceiptCategory != "" || input.CategoryID == nil)) {
		return DirectResult{}, ErrInvalidInput
	}
	if _, err := time.Parse("2006-01-02", input.EffectiveOn); err != nil {
		return DirectResult{}, ErrInvalidInput
	}
	expectedBalance, err := strconv.ParseInt(input.ExpectedBalanceMinor, 10, 64)
	if err != nil || expectedBalance < 0 {
		return DirectResult{}, ErrInvalidInput
	}
	input.ExpectedBalanceMinor = strconv.FormatInt(expectedBalance, 10)
	expectedRevision, err := strconv.ParseInt(input.ExpectedRevision, 10, 64)
	if err != nil || expectedRevision < 1 {
		return DirectResult{}, ErrInvalidInput
	}
	input.ExpectedRevision = strconv.FormatInt(expectedRevision, 10)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return DirectResult{}, err
	}
	defer tx.Rollback()
	for _, permission := range []identity.Permission{"finance_accounts:read", "finance_accounts:update", "currencies:read", "payment_methods:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return DirectResult{}, err
		}
	}
	for _, permission := range []identity.Permission{"transactions:read", "transactions:create"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
			return DirectResult{}, identity.ErrForbidden
		}
	}
	if input.CategoryID != nil {
		if err := s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
			return DirectResult{}, err
		}
	}
	var currency string
	var archived bool
	var revision int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency, archived, revision`, workspace, input.AccountID).Scan(&currency, &archived, &revision); errors.Is(err, sql.ErrNoRows) {
		return DirectResult{}, identity.ErrNotFound
	} else if err != nil {
		return DirectResult{}, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
		return DirectResult{}, err
	}
	amount, err := transactions.ParseAmount(input.Amount, currency, input.Locale)
	if err != nil || amount <= 0 {
		return DirectResult{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	encoded, err := json.Marshal(input)
	if err != nil {
		return DirectResult{}, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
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
	if input.Reference != "" {
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_direct_movements WHERE workspace_id=$1 AND support_reference=$2)`, workspace, input.Reference).Scan(&used); err != nil {
			return DirectResult{}, err
		}
		if used {
			return DirectResult{}, ErrInvalidInput
		}
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return DirectResult{}, err
	}
	var balance int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on <= $3`, workspace, input.AccountID, today).Scan(&balance); err != nil {
		return DirectResult{}, err
	}
	if balance != expectedBalance {
		return DirectResult{}, ErrConflict
	}
	entry, err := transactions.NewService(s.db, s.auth).CreateInTx(ctx, tx, actor, workspace, transactions.Input{Description: input.Description, Direction: input.Direction, AmountMinor: amount, Currency: currency, PaymentMethod: input.PaymentMethod, OccurredOn: input.EffectiveOn, CategoryID: input.CategoryID})
	if err != nil {
		return DirectResult{}, err
	}
	if entry.ID == 0 {
		return DirectResult{}, identity.ErrForbidden
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var sourceID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_direct_movements (workspace_id,account_id,transaction_id,operation_key,request_hash,counterparty,receipt_category,support_reference,reason,created_by,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'',$9,$10) RETURNING id`, workspace, input.AccountID, entry.ID, input.OperationKey, hash, input.Counterparty, input.ReceiptCategory, input.Reference, actor.UserID, created).Scan(&sourceID); err != nil {
		return DirectResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO transactions_entry_links (workspace_id,entry_id,source_type,source_id) VALUES ($1,$2,'direct',$3)`, workspace, entry.ID, strconv.FormatInt(sourceID, 10)); err != nil {
		return DirectResult{}, err
	}
	signed := amount
	if input.Direction == "out" {
		signed = -amount
	}
	var movement MovementID
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements (workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES ($1,$2,$3,$4,'direct',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, signed, input.EffectiveOn, strconv.FormatInt(sourceID, 10), actor.UserID, created, input.OperationKey).Scan(&movement); err != nil {
		return DirectResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_direct_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movement, workspace, sourceID); err != nil {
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
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.direct.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(input.AccountID), Action: "finance.direct.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return DirectResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return DirectResult{}, err
	}
	return DirectResult{MovementID: movement, TransactionID: entry.ID}, nil
}
