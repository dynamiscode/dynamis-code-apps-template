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

type InventorySaleReceiptInput struct {
	AccountID        AccountID
	AmountMinor      int64
	Currency         string
	EffectiveOn      string
	PaymentMethod    string
	SupportReference string
	Reason           string
	OperationKey     string
}

type InventorySaleReceipt struct {
	DirectID         int64
	TransactionID    transactions.EntryID
	MovementID       MovementID
	AccountID        AccountID
	AccountName      string
	AmountMinor      int64
	Currency         string
	EffectiveOn      string
	PaymentMethod    string
	SupportReference string
	CreatedBy        identity.UserID
	CreatedAt        string
}

type InventorySaleReceiptCorrectionInput struct {
	OriginalDirectID int64
	AmountMinor      int64
	Currency         string
	EffectiveOn      string
	Reason           string
	OperationKey     string
}

type InventorySaleReceiptCorrection struct {
	DirectID         int64
	TransactionID    transactions.EntryID
	MovementID       MovementID
	AccountID        AccountID
	AccountName      string
	AmountMinor      int64
	Currency         string
	EffectiveOn      string
	PaymentMethod    string
	SupportReference string
	CreatedBy        identity.UserID
	CreatedAt        string
}

func inventorySaleReceiptHash(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

// AuthorizeInventorySaleReceiptInTx proves every permission needed to inspect related records.
func (s *Service) AuthorizeInventorySaleReceiptInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, accountID AccountID) error {
	for _, permission := range []identity.Permission{"finance_accounts:read", "finance_accounts:update", "payment_methods:read", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	for _, permission := range []identity.Permission{"transactions:read", "transactions:create"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
			return identity.ErrForbidden
		}
	}
	if accountID != 0 {
		return s.requireKnownSources(ctx, tx, actor, workspace, int64(accountID))
	}
	return nil
}

func (s *Service) AuthorizeInventorySaleReceiptCorrectionInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	for _, permission := range []identity.Permission{"finance_accounts:read", "finance_accounts:update", "payment_methods:read", "currencies:read", "transactions:read", "transactions:void"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	return nil
}

// InventorySaleReceiptReadableInTx reports whether the actor may read the receipt's related finance records.
func (s *Service) InventorySaleReceiptReadableInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, directID int64) (bool, error) {
	for _, permission := range []identity.Permission{"finance_accounts:read", "transactions:read", "payment_methods:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); errors.Is(err, identity.ErrForbidden) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	var creator identity.UserID
	err := tx.QueryRowContext(ctx, `SELECT e.created_by FROM finance_direct_movements d JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id WHERE d.workspace_id=$1 AND d.id=$2`, workspace, directID).Scan(&creator)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return plan.Allows(identity.ResourceAttributes{CreatedBy: creator}), nil
}

// ValidateInventorySaleReceiptInTx checks the receipt account for review without recording money.
func (s *Service) ValidateInventorySaleReceiptInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, accountID AccountID, currency, effectiveOn string) (string, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if accountID <= 0 || currency == "" || !validReceivableDate(effectiveOn) {
		return "", ErrInvalidInput
	}
	if err := s.AuthorizeInventorySaleReceiptInTx(ctx, tx, actor, workspace, accountID); err != nil {
		return "", err
	}
	var name, accountCurrency, openingOn string
	var archived bool
	err := tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING name,currency,archived,opening_on`, workspace, accountID).Scan(&name, &accountCurrency, &archived, &openingOn)
	if errors.Is(err, sql.ErrNoRows) {
		return "", identity.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if archived {
		return "", ErrConflict
	}
	if accountCurrency != currency || effectiveOn < openingOn {
		return "", ErrInvalidInput
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(accountID)); err != nil {
		return "", err
	}
	return name, nil
}

// CreateInventorySaleReceiptInTx records one account receipt and its income entry in the caller's transaction.
func (s *Service) CreateInventorySaleReceiptInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, input InventorySaleReceiptInput) (InventorySaleReceipt, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.PaymentMethod = strings.TrimSpace(input.PaymentMethod)
	input.SupportReference = strings.TrimSpace(input.SupportReference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.AccountID <= 0 || input.AmountMinor <= 0 || input.Currency == "" || input.PaymentMethod == "" || !validText(input.PaymentMethod, 64) ||
		!validReceivableDate(input.EffectiveOn) || !validText(input.SupportReference, 1000) || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return InventorySaleReceipt{}, ErrInvalidInput
	}
	if err := s.AuthorizeInventorySaleReceiptInTx(ctx, tx, actor, workspace, input.AccountID); err != nil {
		return InventorySaleReceipt{}, err
	}
	var name, currency, openingOn string
	var revision int64
	var archived bool
	err := tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING name,currency,revision,archived,opening_on`, workspace, input.AccountID).Scan(&name, &currency, &revision, &archived, &openingOn)
	if errors.Is(err, sql.ErrNoRows) {
		return InventorySaleReceipt{}, identity.ErrNotFound
	}
	if err != nil {
		return InventorySaleReceipt{}, err
	}
	if archived || currency != input.Currency || input.EffectiveOn < openingOn {
		return InventorySaleReceipt{}, ErrInvalidInput
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
		return InventorySaleReceipt{}, err
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2) OR EXISTS(SELECT 1 FROM finance_direct_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
		return InventorySaleReceipt{}, err
	}
	if used {
		return InventorySaleReceipt{}, ErrConflict
	}
	if input.SupportReference != "" {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_direct_movements WHERE workspace_id=$1 AND support_reference=$2)`, workspace, input.SupportReference).Scan(&used); err != nil {
			return InventorySaleReceipt{}, err
		}
		if used {
			return InventorySaleReceipt{}, ErrInvalidInput
		}
	}
	hash, err := inventorySaleReceiptHash(struct {
		Workspace identity.WorkspaceID
		Input     InventorySaleReceiptInput
	}{workspace, input})
	if err != nil {
		return InventorySaleReceipt{}, err
	}
	entry, err := transactions.NewService(s.db, s.auth).CreateInTx(ctx, tx, actor, workspace, transactions.Input{Description: "Inventory sale", Direction: "in", AmountMinor: input.AmountMinor, Currency: currency, PaymentMethod: input.PaymentMethod, OccurredOn: input.EffectiveOn})
	if err != nil {
		return InventorySaleReceipt{}, err
	}
	if entry.ID == 0 {
		return InventorySaleReceipt{}, identity.ErrForbidden
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var directID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_direct_movements(workspace_id,account_id,transaction_id,operation_key,request_hash,counterparty,receipt_category,support_reference,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,'','Inventory sale',$6,$7,$8,$9) RETURNING id`, workspace, input.AccountID, entry.ID, input.OperationKey, hash, input.SupportReference, input.Reason, actor.UserID, created).Scan(&directID)
	if err != nil {
		return InventorySaleReceipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO transactions_entry_links(workspace_id,entry_id,source_type,source_id) VALUES($1,$2,'direct',$3)`, workspace, entry.ID, strconv.FormatInt(directID, 10)); err != nil {
		return InventorySaleReceipt{}, err
	}
	var movementID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'direct',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, input.AmountMinor, input.EffectiveOn, strconv.FormatInt(directID, 10), actor.UserID, created, input.OperationKey).Scan(&movementID); err != nil {
		return InventorySaleReceipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_direct_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movementID, workspace, directID); err != nil {
		return InventorySaleReceipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
		return InventorySaleReceipt{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.direct.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(input.AccountID), Action: "finance.direct.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return InventorySaleReceipt{}, err
	}
	return InventorySaleReceipt{DirectID: directID, TransactionID: entry.ID, MovementID: MovementID(movementID), AccountID: input.AccountID, AccountName: name, AmountMinor: input.AmountMinor, Currency: currency, EffectiveOn: input.EffectiveOn, PaymentMethod: input.PaymentMethod, SupportReference: input.SupportReference, CreatedBy: actor.UserID, CreatedAt: created}, nil
}

// CorrectInventorySaleReceiptInTx records the compensating receipt reversal in the caller's transaction.
func (s *Service) CorrectInventorySaleReceiptInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, input InventorySaleReceiptCorrectionInput) (InventorySaleReceiptCorrection, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.OriginalDirectID <= 0 || input.AmountMinor <= 0 || input.Currency == "" || !validReceivableDate(input.EffectiveOn) || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return InventorySaleReceiptCorrection{}, ErrInvalidInput
	}
	if err := s.AuthorizeInventorySaleReceiptCorrectionInTx(ctx, tx, actor, workspace); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	var accountID, transactionID, movementID, movementAmount, transactionAmount int64
	var correctionOf sql.NullInt64
	var movementDate, movementSource, direction, accountCurrency, openingOn string
	var transactionCurrency, accountName string
	var transactionCreator identity.UserID
	var voidedAt sql.NullString
	var archived bool
	err := tx.QueryRowContext(ctx, `SELECT d.account_id,d.transaction_id,d.movement_id,d.correction_of,m.amount_minor,m.effective_on,m.source_type,e.direction,e.amount_minor,e.currency,e.voided_at,e.created_by,a.name,a.currency,a.archived,a.opening_on FROM finance_direct_movements d JOIN finance_account_movements m ON m.workspace_id=d.workspace_id AND m.id=d.movement_id JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id JOIN finance_accounts a ON a.workspace_id=d.workspace_id AND a.id=d.account_id WHERE d.workspace_id=$1 AND d.id=$2`, workspace, input.OriginalDirectID).Scan(&accountID, &transactionID, &movementID, &correctionOf, &movementAmount, &movementDate, &movementSource, &direction, &transactionAmount, &transactionCurrency, &voidedAt, &transactionCreator, &accountName, &accountCurrency, &archived, &openingOn)
	if errors.Is(err, sql.ErrNoRows) {
		return InventorySaleReceiptCorrection{}, identity.ErrNotFound
	}
	if err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if err != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: transactionCreator}) {
		return InventorySaleReceiptCorrection{}, identity.ErrForbidden
	}
	if correctionOf.Valid || movementSource != "direct" || direction != "in" || voidedAt.Valid || movementAmount <= 0 || movementAmount != transactionAmount || movementAmount != input.AmountMinor || transactionCurrency != input.Currency || accountCurrency != input.Currency {
		return InventorySaleReceiptCorrection{}, ErrConflict
	}
	if input.EffectiveOn < movementDate || input.EffectiveOn < openingOn {
		return InventorySaleReceiptCorrection{}, ErrInvalidInput
	}
	var name, currency string
	var revision int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING name,currency,revision,archived,opening_on`, workspace, accountID).Scan(&name, &currency, &revision, &archived, &openingOn)
	if errors.Is(err, sql.ErrNoRows) {
		return InventorySaleReceiptCorrection{}, identity.ErrNotFound
	}
	if err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	if archived || currency != input.Currency || input.EffectiveOn < openingOn {
		return InventorySaleReceiptCorrection{}, ErrConflict
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, accountID); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, accountID); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_direct_movements WHERE workspace_id=$1 AND correction_of=$2) OR EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$3) OR EXISTS(SELECT 1 FROM finance_direct_movements WHERE workspace_id=$1 AND operation_key=$3) OR EXISTS(SELECT 1 FROM transactions_entry_corrections WHERE workspace_id=$1 AND entry_id=$4) OR EXISTS(SELECT 1 FROM finance_receipt_allocations WHERE workspace_id=$1 AND direct_id=$2)`, workspace, input.OriginalDirectID, input.OperationKey, transactionID).Scan(&used); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	if used {
		return InventorySaleReceiptCorrection{}, ErrConflict
	}
	hash, err := inventorySaleReceiptHash(struct {
		Workspace identity.WorkspaceID
		Input     InventorySaleReceiptCorrectionInput
	}{workspace, input})
	if err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var correctionDirectID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_direct_movements(workspace_id,account_id,transaction_id,operation_key,request_hash,counterparty,receipt_category,support_reference,correction_of,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,'','','',$6,$7,$8,$9) RETURNING id`, workspace, accountID, transactionID, input.OperationKey, hash, input.OriginalDirectID, input.Reason, actor.UserID, created).Scan(&correctionDirectID)
	if err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	var correctionMovement int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'direct_correction',$5,$6,$7,$8) RETURNING id`, workspace, accountID, -input.AmountMinor, input.EffectiveOn, strconv.FormatInt(correctionDirectID, 10), actor.UserID, created, input.OperationKey).Scan(&correctionMovement); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_direct_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, correctionMovement, workspace, correctionDirectID); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO transactions_entry_corrections(workspace_id,entry_id,effective_on,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6)`, workspace, transactionID, input.EffectiveOn, input.Reason, actor.UserID, created); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	var negative bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running < 0)`, workspace, accountID).Scan(&negative); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	if negative {
		return InventorySaleReceiptCorrection{}, ErrInsufficientFunds
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, accountID); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.direct.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: accountID, Action: "finance.direct.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return InventorySaleReceiptCorrection{}, err
	}
	return InventorySaleReceiptCorrection{DirectID: correctionDirectID, TransactionID: transactions.EntryID(transactionID), MovementID: MovementID(correctionMovement), AccountID: AccountID(accountID), AccountName: name, AmountMinor: -input.AmountMinor, Currency: input.Currency, EffectiveOn: input.EffectiveOn, PaymentMethod: "", SupportReference: "", CreatedBy: actor.UserID, CreatedAt: created}, nil
}
