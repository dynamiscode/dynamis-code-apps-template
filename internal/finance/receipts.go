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

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type ReceiptInput struct {
	ReceivableID                                                                                                                                  ReceivableID
	AccountID                                                                                                                                     AccountID
	Amount, Locale, EffectiveOn, PaymentMethod, Reference, Reason, OperationKey, ExpectedOutstandingMinor, ExpectedBalanceMinor, ExpectedRevision string
}
type ReceiptCorrection struct {
	ReceiptID                                                                                           int64
	EffectiveOn, Reason, OperationKey, ExpectedOutstandingMinor, ExpectedBalanceMinor, ExpectedRevision string
}
type Receipt struct {
	ID            int64                `json:"id,string"`
	ReceivableID  ReceivableID         `json:"receivableId"`
	AccountID     AccountID            `json:"accountId"`
	TransactionID transactions.EntryID `json:"transactionId"`
	MovementID    MovementID           `json:"movementId"`
	AmountMinor   int64                `json:"amountMinor,string"`
	Currency      string               `json:"currency"`
	EffectiveOn   string               `json:"effectiveOn"`
	PaymentMethod string               `json:"paymentMethod"`
	Reference     string               `json:"reference"`
	CorrectionOf  *int64               `json:"correctionOf,string,omitempty"`
	Reason        string               `json:"reason"`
	CreatedBy     identity.UserID      `json:"createdBy"`
	CreatedAt     string               `json:"createdAt"`
}

const receiptFields = `a.id,a.receivable_id,d.account_id,d.transaction_id,d.movement_id,a.amount_minor,e.currency,a.effective_on,e.payment_method,d.support_reference,a.correction_of,a.reason,a.created_by,a.created_at`
const receiptJoins = ` FROM finance_receipt_allocations a JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id `

func scanReceipt(row interface{ Scan(...any) error }) (Receipt, error) {
	var r Receipt
	var original sql.NullInt64
	err := row.Scan(&r.ID, &r.ReceivableID, &r.AccountID, &r.TransactionID, &r.MovementID, &r.AmountMinor, &r.Currency, &r.EffectiveOn, &r.PaymentMethod, &r.Reference, &original, &r.Reason, &r.CreatedBy, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, identity.ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if original.Valid {
		r.CorrectionOf = &original.Int64
	}
	return r, nil
}
func receiptHash(v any) (string, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
func receiptNumber(v string, positive bool) (int64, error) {
	n, e := strconv.ParseInt(v, 10, 64)
	if e != nil || n < 0 || (positive && n == 0) {
		return 0, ErrInvalidInput
	}
	return n, nil
}

// receiptOutstandingInTx is the authoritative signed allocation total for a receivable.
func receiptOutstandingInTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, id ReceivableID, amount int64, asOf string) (int64, error) {
	var applied int64
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM (
		SELECT amount_minor, effective_on FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2
		UNION ALL SELECT amount_minor, collected_on FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2
		UNION ALL SELECT -f.amount_minor, f.effective_on FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2
	) allocations WHERE ($3='' OR effective_on<=$3)`, workspace, id, asOf).Scan(&applied)
	if err != nil {
		return 0, err
	}
	if applied < 0 || applied > amount {
		return 0, ErrConflict
	}
	return amount - applied, nil
}
func (s *Service) receiptReceivable(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) (Receivable, error) {
	r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, id), "")
	if err != nil {
		return r, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return r, err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, r.ClientID, r.EngagementID)
	if err != nil {
		return r, err
	}
	if !visible {
		return r, identity.ErrNotFound
	}
	return r, nil
}
func (s *Service) receiptHistoryAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if err != nil {
		return identity.ErrForbidden
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.created_by FROM finance_receipt_allocations a JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id WHERE a.workspace_id=$1 AND a.receivable_id=$2
		UNION ALL SELECT created_by FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2
		UNION ALL SELECT f.created_by FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2`, workspace, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var creator identity.UserID
		if err := rows.Scan(&creator); err != nil {
			return err
		}
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			return identity.ErrForbidden
		}
	}
	return rows.Err()
}
func (s *Service) ListReceipts(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) ([]Receipt, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	if _, err = s.receiptReceivable(ctx, tx, actor, workspace, id); err != nil {
		return nil, err
	}
	if err = s.receiptHistoryAccess(ctx, tx, actor, workspace, id); err != nil {
		return nil, err
	}
	if err = s.receivableAccountSources(ctx, tx, actor, workspace, id); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+receiptFields+receiptJoins+` WHERE a.workspace_id=$1 AND a.receivable_id=$2 ORDER BY a.id`, workspace, id)
	if err != nil {
		return nil, err
	}
	result := []Receipt{}
	for rows.Next() {
		r, e := scanReceipt(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		result = append(result, r)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
func (s *Service) RecordReceipt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceiptInput) (Receipt, error) {
	for attempt := 0; ; attempt++ {
		r, err := s.recordReceipt(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return r, err
		}
		if err = ctx.Err(); err != nil {
			return Receipt{}, err
		}
	}
}
func (s *Service) recordReceipt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceiptInput) (Receipt, error) {
	input.Reference = strings.TrimSpace(input.Reference)
	input.PaymentMethod = strings.TrimSpace(input.PaymentMethod)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.ReceivableID <= 0 || input.AccountID <= 0 || !validReceivableDate(input.EffectiveOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validText(input.Reference, 1000) || !validText(input.Reason, 1000) {
		return Receipt{}, ErrInvalidInput
	}
	expected, err := receiptNumber(input.ExpectedOutstandingMinor, false)
	if err != nil {
		return Receipt{}, err
	}
	balanceExpected, err := receiptNumber(input.ExpectedBalanceMinor, false)
	if err != nil {
		return Receipt{}, err
	}
	revisionExpected, err := receiptNumber(input.ExpectedRevision, true)
	if err != nil {
		return Receipt{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Receipt{}, err
	}
	defer tx.Rollback()
	for _, p := range []identity.Permission{"finance_accounts:read", "finance_accounts:update", "currencies:read", "payment_methods:read"} {
		if err = s.authorize(ctx, tx, actor, workspace, p); err != nil {
			return Receipt{}, err
		}
	}
	for _, p := range []identity.Permission{"transactions:read", "transactions:create"} {
		plan, e := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, p)
		if e != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
			return Receipt{}, identity.ErrForbidden
		}
	}
	// Lock the account before the receivable, matching every receipt correction.
	var currency, openingOn string
	var revision int64
	var archived bool
	err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,revision,archived,opening_on`, workspace, input.AccountID).Scan(&currency, &revision, &archived, &openingOn)
	if errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, identity.ErrNotFound
	}
	if err != nil {
		return Receipt{}, err
	}
	var lockID int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, input.ReceivableID).Scan(&lockID)
	if errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, identity.ErrNotFound
	}
	if err != nil {
		return Receipt{}, err
	}
	receivable, err := s.receiptReceivable(ctx, tx, actor, workspace, input.ReceivableID)
	if err != nil {
		return Receipt{}, err
	}
	if err = s.receiptHistoryAccess(ctx, tx, actor, workspace, input.ReceivableID); err != nil {
		return Receipt{}, err
	}
	if err = s.receivableAccountSources(ctx, tx, actor, workspace, input.ReceivableID); err != nil {
		return Receipt{}, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
		return Receipt{}, err
	}
	amount, err := transactions.ParseAmount(input.Amount, currency, input.Locale)
	if err != nil || amount <= 0 {
		return Receipt{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	input.ExpectedOutstandingMinor = strconv.FormatInt(expected, 10)
	input.ExpectedBalanceMinor = strconv.FormatInt(balanceExpected, 10)
	input.ExpectedRevision = strconv.FormatInt(revisionExpected, 10)
	hash, err := receiptHash(input)
	if err != nil {
		return Receipt{}, err
	}
	var oldHash string
	var oldCreator identity.UserID
	var oldDirect int64
	err = tx.QueryRowContext(ctx, `SELECT id,request_hash,created_by FROM finance_direct_movements WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&oldDirect, &oldHash, &oldCreator)
	if err == nil {
		if oldHash != hash || oldCreator != actor.UserID {
			return Receipt{}, ErrConflict
		}
		r, e := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptFields+receiptJoins+` WHERE a.workspace_id=$1 AND a.direct_id=$2`, workspace, oldDirect))
		if e != nil {
			return Receipt{}, e
		}
		if e = tx.Commit(); e != nil {
			return Receipt{}, e
		}
		return r, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, err
	}
	if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
		return Receipt{}, err
	}
	if err = requireStripeCollectionEvidence(ctx, tx, workspace, input.ReceivableID); err != nil {
		return Receipt{}, err
	}
	if archived || revision != revisionExpected || receivable.Status == "canceled" {
		return Receipt{}, ErrConflict
	}
	if currency != receivable.Currency || input.EffectiveOn < receivable.IssueOn || input.EffectiveOn < openingOn {
		return Receipt{}, ErrInvalidInput
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Receipt{}, err
	}
	if input.EffectiveOn < today && input.Reason == "" {
		return Receipt{}, ErrInvalidInput
	}
	outstanding, err := receiptOutstandingInTx(ctx, tx, workspace, input.ReceivableID, receivable.AmountMinor, today)
	if err != nil {
		return Receipt{}, err
	}
	if outstanding != expected {
		return Receipt{}, ErrConflict
	}
	var balance int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on<=$3`, workspace, input.AccountID, today).Scan(&balance); err != nil {
		return Receipt{}, err
	}
	if balance != balanceExpected {
		return Receipt{}, ErrConflict
	}
	var used bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
		return Receipt{}, err
	}
	if used {
		return Receipt{}, ErrConflict
	}
	if input.Reference != "" {
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_direct_movements WHERE workspace_id=$1 AND support_reference=$2)`, workspace, input.Reference).Scan(&used); err != nil {
			return Receipt{}, err
		}
		if used {
			return Receipt{}, ErrInvalidInput
		}
	}
	clientID := clients.ClientID(receivable.ClientID)
	entry, err := transactions.NewService(s.db, s.auth).CreateInTx(ctx, tx, actor, workspace, transactions.Input{Description: "Receivable receipt", Direction: "in", AmountMinor: amount, Currency: currency, PaymentMethod: input.PaymentMethod, OccurredOn: input.EffectiveOn, ClientID: &clientID})
	if err != nil {
		return Receipt{}, err
	}
	if entry.ID == 0 {
		return Receipt{}, identity.ErrForbidden
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var direct int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_direct_movements(workspace_id,account_id,transaction_id,operation_key,request_hash,counterparty,receipt_category,support_reference,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,'','Receivable receipt',$6,$7,$8,$9) RETURNING id`, workspace, input.AccountID, entry.ID, input.OperationKey, hash, input.Reference, input.Reason, actor.UserID, created).Scan(&direct)
	if err != nil {
		return Receipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO transactions_entry_links(workspace_id,entry_id,source_type,source_id) VALUES($1,$2,'direct',$3)`, workspace, entry.ID, strconv.FormatInt(direct, 10)); err != nil {
		return Receipt{}, err
	}
	var movement MovementID
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'direct',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, amount, input.EffectiveOn, strconv.FormatInt(direct, 10), actor.UserID, created, input.OperationKey).Scan(&movement)
	if err != nil {
		return Receipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_direct_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movement, workspace, direct); err != nil {
		return Receipt{}, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_receipt_allocations(workspace_id,receivable_id,direct_id,amount_minor,effective_on,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, workspace, input.ReceivableID, direct, amount, input.EffectiveOn, input.Reason, actor.UserID, created).Scan(&id)
	if err != nil {
		return Receipt{}, err
	}
	var overallocated bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on) AS applied FROM (
		SELECT effective_on, SUM(amount_minor) AS amount_minor FROM (
			SELECT effective_on, amount_minor FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2
			UNION ALL SELECT collected_on, amount_minor FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2
			UNION ALL SELECT f.effective_on, -f.amount_minor FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2
		) events GROUP BY effective_on
	) dates) amounts WHERE applied<0 OR applied>$3)`, workspace, input.ReceivableID, receivable.AmountMinor).Scan(&overallocated); err != nil {
		return Receipt{}, err
	}
	if overallocated {
		return Receipt{}, ErrInvalidInput
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
		return Receipt{}, err
	}
	if err = s.syncReceivableReminderTx(ctx, tx, workspace, input.ReceivableID); err != nil {
		return Receipt{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.receipt.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_receivable", TargetKey: int64(input.ReceivableID), Action: "finance.receipt.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Receipt{}, err
	}
	if err = tx.Commit(); err != nil {
		return Receipt{}, err
	}
	return Receipt{ID: id, ReceivableID: input.ReceivableID, AccountID: input.AccountID, TransactionID: entry.ID, MovementID: movement, AmountMinor: amount, Currency: currency, EffectiveOn: input.EffectiveOn, PaymentMethod: input.PaymentMethod, Reference: input.Reference, Reason: input.Reason, CreatedBy: actor.UserID, CreatedAt: created}, nil
}

func (s *Service) CorrectReceipt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceiptCorrection) (Receipt, error) {
	for attempt := 0; ; attempt++ {
		r, err := s.correctReceipt(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return r, err
		}
		if err = ctx.Err(); err != nil {
			return Receipt{}, err
		}
	}
}
func (s *Service) correctReceipt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceiptCorrection) (Receipt, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.ReceiptID <= 0 || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validReceivableDate(input.EffectiveOn) {
		return Receipt{}, ErrInvalidInput
	}
	expected, err := receiptNumber(input.ExpectedBalanceMinor, false)
	if err != nil {
		return Receipt{}, err
	}
	outstandingExpected, err := receiptNumber(input.ExpectedOutstandingMinor, false)
	if err != nil {
		return Receipt{}, err
	}
	revisionExpected, err := receiptNumber(input.ExpectedRevision, true)
	if err != nil {
		return Receipt{}, err
	}
	input.ExpectedBalanceMinor = strconv.FormatInt(expected, 10)
	input.ExpectedOutstandingMinor = strconv.FormatInt(outstandingExpected, 10)
	input.ExpectedRevision = strconv.FormatInt(revisionExpected, 10)
	hash, err := receiptHash(input)
	if err != nil {
		return Receipt{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Receipt{}, err
	}
	defer tx.Rollback()
	if err = s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
		return Receipt{}, err
	}
	for _, p := range []identity.Permission{"transactions:read", "transactions:void", "payment_methods:read"} {
		if err = s.authorize(ctx, tx, actor, workspace, p); err != nil {
			return Receipt{}, err
		}
	}
	original, err := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptFields+receiptJoins+` WHERE a.workspace_id=$1 AND a.id=$2`, workspace, input.ReceiptID))
	if err != nil {
		return Receipt{}, err
	}
	var revision int64
	var archived bool
	err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision,archived`, workspace, original.AccountID).Scan(&revision, &archived)
	if err != nil {
		return Receipt{}, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(original.AccountID)); err != nil {
		return Receipt{}, err
	}
	var lockID int64
	if err = tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, original.ReceivableID).Scan(&lockID); err != nil {
		return Receipt{}, err
	}
	receivable, err := s.receiptReceivable(ctx, tx, actor, workspace, original.ReceivableID)
	if err != nil {
		return Receipt{}, err
	}
	if err = s.receiptHistoryAccess(ctx, tx, actor, workspace, original.ReceivableID); err != nil {
		return Receipt{}, err
	}
	if err = s.receivableAccountSources(ctx, tx, actor, workspace, original.ReceivableID); err != nil {
		return Receipt{}, err
	}
	var oldDirect int64
	var oldHash string
	var oldCreator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT id,request_hash,created_by FROM finance_direct_movements WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&oldDirect, &oldHash, &oldCreator)
	if err == nil {
		if oldHash != hash || oldCreator != actor.UserID {
			return Receipt{}, ErrConflict
		}
		r, e := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptFields+receiptJoins+` WHERE a.workspace_id=$1 AND a.direct_id=$2`, workspace, oldDirect))
		if e != nil {
			return Receipt{}, e
		}
		if e = tx.Commit(); e != nil {
			return Receipt{}, e
		}
		return r, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, err
	}
	if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(original.AccountID)); err != nil {
		return Receipt{}, err
	}
	if err = requireStripeCollectionEvidence(ctx, tx, workspace, original.ReceivableID); err != nil {
		return Receipt{}, err
	}
	if original.CorrectionOf != nil || original.AmountMinor <= 0 || input.EffectiveOn < original.EffectiveOn {
		return Receipt{}, ErrInvalidInput
	}
	if archived || revision != revisionExpected {
		return Receipt{}, ErrConflict
	}
	var originalDirect int64
	var corrected bool
	if err = tx.QueryRowContext(ctx, `SELECT direct_id,EXISTS(SELECT 1 FROM finance_receipt_allocations c WHERE c.workspace_id=a.workspace_id AND c.correction_of=a.id) FROM finance_receipt_allocations a WHERE workspace_id=$1 AND id=$2`, workspace, input.ReceiptID).Scan(&originalDirect, &corrected); err != nil {
		return Receipt{}, err
	}
	if corrected {
		return Receipt{}, ErrConflict
	}
	var used bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
		return Receipt{}, err
	}
	if used {
		return Receipt{}, ErrConflict
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Receipt{}, err
	}
	outstanding, err := receiptOutstandingInTx(ctx, tx, workspace, original.ReceivableID, receivable.AmountMinor, today)
	if err != nil {
		return Receipt{}, err
	}
	if outstanding != outstandingExpected {
		return Receipt{}, ErrConflict
	}
	var balance int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on<=$3`, workspace, original.AccountID, today).Scan(&balance); err != nil {
		return Receipt{}, err
	}
	if balance != expected {
		return Receipt{}, ErrConflict
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var direct int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_direct_movements(workspace_id,account_id,transaction_id,operation_key,request_hash,counterparty,support_reference,correction_of,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,'','',$6,$7,$8,$9) RETURNING id`, workspace, original.AccountID, original.TransactionID, input.OperationKey, hash, originalDirect, input.Reason, actor.UserID, created).Scan(&direct)
	if err != nil {
		return Receipt{}, err
	}
	var movement MovementID
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'direct_correction',$5,$6,$7,$8) RETURNING id`, workspace, original.AccountID, -original.AmountMinor, input.EffectiveOn, strconv.FormatInt(direct, 10), actor.UserID, created, input.OperationKey).Scan(&movement)
	if err != nil {
		return Receipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_direct_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movement, workspace, direct); err != nil {
		return Receipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO transactions_entry_corrections(workspace_id,entry_id,effective_on,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6)`, workspace, original.TransactionID, input.EffectiveOn, input.Reason, actor.UserID, created); err != nil {
		return Receipt{}, err
	}
	var negative bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running<0)`, workspace, original.AccountID).Scan(&negative); err != nil {
		return Receipt{}, err
	}
	if negative {
		return Receipt{}, ErrInvalidInput
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_receipt_allocations(workspace_id,receivable_id,direct_id,amount_minor,effective_on,correction_of,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, workspace, original.ReceivableID, direct, -original.AmountMinor, input.EffectiveOn, original.ID, input.Reason, actor.UserID, created).Scan(&id)
	if err != nil {
		return Receipt{}, err
	}
	var overallocated bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision>1 AND (correction_on IS NULL OR correction_on='')) OR EXISTS(SELECT 1 FROM (SELECT effective_on, SUM(amount_minor) OVER (ORDER BY effective_on) AS applied FROM (
		SELECT effective_on, SUM(amount_minor) AS amount_minor FROM (
			SELECT effective_on, amount_minor FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2
			UNION ALL SELECT collected_on, amount_minor FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2
			UNION ALL SELECT f.effective_on, -f.amount_minor FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2
			UNION ALL SELECT correction_on, 0 FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision>1 AND correction_on IS NOT NULL AND correction_on<>''
		) events GROUP BY effective_on
	) dates) amounts WHERE applied<0 OR applied>COALESCE((SELECT CASE WHEN rev.canceled OR rev.issue_on>amounts.effective_on THEN 0 ELSE rev.amount_minor END FROM finance_receivable_revisions rev WHERE rev.workspace_id=$1 AND rev.receivable_id=$2 AND (rev.revision=1 OR rev.correction_on<=amounts.effective_on) ORDER BY rev.revision DESC LIMIT 1),0))`, workspace, original.ReceivableID).Scan(&overallocated); err != nil {
		return Receipt{}, err
	}
	if overallocated {
		return Receipt{}, ErrInvalidInput
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, original.AccountID); err != nil {
		return Receipt{}, err
	}
	if err = s.syncReceivableReminderTx(ctx, tx, workspace, original.ReceivableID); err != nil {
		return Receipt{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.receipt.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_receivable", TargetKey: int64(original.ReceivableID), Action: "finance.receipt.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Receipt{}, err
	}
	if err = tx.Commit(); err != nil {
		return Receipt{}, err
	}
	return Receipt{ID: id, ReceivableID: original.ReceivableID, AccountID: original.AccountID, TransactionID: original.TransactionID, MovementID: movement, AmountMinor: -original.AmountMinor, Currency: original.Currency, EffectiveOn: input.EffectiveOn, PaymentMethod: original.PaymentMethod, CorrectionOf: &original.ID, Reason: input.Reason, CreatedBy: actor.UserID, CreatedAt: created}, nil
}
