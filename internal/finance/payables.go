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

type Payable struct {
	ID                int64                   `json:"id"`
	SupplierID        SupplierID              `json:"supplierId"`
	CategoryID        transactions.CategoryID `json:"categoryId"`
	AmountMinor       int64                   `json:"amountMinor,string"`
	Currency          string                  `json:"currency"`
	EffectiveOn       string                  `json:"effectiveOn"`
	DueOn             string                  `json:"dueOn"`
	DocumentNumber    string                  `json:"documentNumber"`
	Classification    string                  `json:"classification"`
	Status            string                  `json:"status"`
	OutstandingMinor  int64                   `json:"outstandingMinor,string"`
	Revision          int64                   `json:"revision"`
	InventoryPurchase bool                    `json:"-"`
}
type PayableInput struct {
	SupplierID                                                                                     SupplierID
	Amount, Currency, Locale, EffectiveOn, DueOn, Reason, OperationKey, CategoryID, Classification string
	DocumentNumber                                                                                 string `json:",omitempty"`
}
type PayablePaymentInput struct {
	PayableID                                                                                                                                                         int64
	AccountID                                                                                                                                                         AccountID
	Amount, Currency, Locale, EffectiveOn, CategoryID, MethodID, Reason, OperationKey, ExpectedOutstandingMinor, ExpectedAccountBalanceMinor, ExpectedAccountRevision string
}
type PayableCorrection struct {
	Amount, Currency, Locale, EffectiveOn, DueOn, CorrectionOn, Reason, OperationKey, CategoryID string
	Cancel                                                                                       bool
	ExpectedRevision                                                                             int64
}
type PayablePaymentCorrection struct{ EffectiveOn, Reason, OperationKey, ExpectedOutstandingMinor, ExpectedAccountBalanceMinor, ExpectedAccountRevision string }
type PayablePayment struct {
	ID            int64                `json:"id"`
	AccountID     AccountID            `json:"accountId"`
	TransactionID transactions.EntryID `json:"transactionId"`
	MovementID    MovementID           `json:"movementId"`
	AmountMinor   int64                `json:"amountMinor,string"`
	EffectiveOn   string               `json:"effectiveOn"`
	AccountName   string               `json:"accountName"`
	CorrectionOn  string               `json:"correctionOn,omitempty"`
	ReversalID    MovementID           `json:"reversalId,omitempty"`
	Corrected     bool                 `json:"corrected"`
	Reason        string               `json:"reason"`
	CreatedAt     string               `json:"createdAt"`
}
type PayableRevision struct {
	Revision     int64   `json:"revision"`
	AmountMinor  int64   `json:"amountMinor,string"`
	Currency     string  `json:"currency"`
	EffectiveOn  string  `json:"effectiveOn"`
	CorrectionOn *string `json:"correctionOn"`
	DueOn        string  `json:"dueOn"`
	Canceled     bool    `json:"canceled"`
	Reason       string  `json:"reason"`
	CreatedAt    string  `json:"createdAt"`
}

func payableRetry(ctx context.Context, f func() (Payable, error)) (Payable, error) {
	for i := 0; ; i++ {
		p, err := f()
		var state interface{ SQLState() string }
		if i == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return p, err
		}
		if err = ctx.Err(); err != nil {
			return Payable{}, err
		}
	}
}
func (s *Service) payableAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission) error {
	for _, p := range []identity.Permission{permission, "payables:read", "finance_accounts:read", "suppliers:read", "currencies:read", "expense_categories:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, p); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) payableRelatedAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT e.created_by, p.account_id FROM finance_payable_payments p JOIN transactions_entries e ON e.workspace_id=p.workspace_id AND e.id=p.transaction_id WHERE p.workspace_id=$1 AND p.payable_id=$2`, workspace, id)
	if err != nil {
		return err
	}
	type related struct {
		creator identity.UserID
		account int64
	}
	var all []related
	for rows.Next() {
		var r related
		if err = rows.Scan(&r.creator, &r.account); err != nil {
			rows.Close()
			return err
		}
		all = append(all, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if err = s.cardPurchaseRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
		return err
	}
	if len(all) == 0 {
		return nil
	}
	for _, p := range []identity.Permission{"finance_accounts:read", "transactions:read", "expense_categories:read", "payment_methods:read"} {
		if err = s.authorize(ctx, tx, actor, workspace, p); err != nil {
			return err
		}
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if err != nil {
		return identity.ErrForbidden
	}
	for _, r := range all {
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: r.creator}) {
			return identity.ErrForbidden
		}
		if err = s.requireKnownSources(ctx, tx, actor, workspace, r.account); err != nil {
			return err
		}
	}
	return nil
}
func payableRead(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, id int64, today string) (Payable, error) {
	var p Payable
	var canceled bool
	err := tx.QueryRowContext(ctx, `SELECT p.id,p.supplier_id,p.category_id,p.amount_minor,p.currency,p.effective_on,p.due_on,p.document_number,p.classification,p.canceled,p.revision,p.amount_minor-COALESCE((SELECT SUM(CASE WHEN x.correction_of IS NULL THEN x.amount_minor ELSE -x.amount_minor END) FROM finance_payable_payments x WHERE x.workspace_id=p.workspace_id AND x.payable_id=p.id AND x.effective_on <= $3),0)-COALESCE((SELECT SUM(CASE WHEN x.correction_of IS NULL THEN x.amount_minor ELSE -x.amount_minor END) FROM finance_payable_credits x WHERE x.workspace_id=p.workspace_id AND x.payable_id=p.id AND x.status='applied' AND x.effective_on <= $3),0)-COALESCE((SELECT SUM(CASE WHEN x.correction_of IS NULL THEN x.amount_minor ELSE -x.amount_minor END) FROM finance_card_payable_purchases x WHERE x.workspace_id=p.workspace_id AND x.payable_id=p.id AND x.effective_on <= $3),0) FROM finance_payables p WHERE p.workspace_id=$1 AND p.id=$2`, workspace, id, today).Scan(&p.ID, &p.SupplierID, &p.CategoryID, &p.AmountMinor, &p.Currency, &p.EffectiveOn, &p.DueOn, &p.DocumentNumber, &p.Classification, &canceled, &p.Revision, &p.OutstandingMinor)
	if errors.Is(err, sql.ErrNoRows) {
		return p, identity.ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Status = "open"
	if canceled {
		p.Status = "canceled"
	} else if p.OutstandingMinor == 0 {
		p.Status = "paid"
	} else if p.DueOn < today {
		p.Status = "overdue"
	} else if p.OutstandingMinor < p.AmountMinor {
		p.Status = "partial"
	}
	return p, nil
}
func payableHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func payableOperation(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, key, hash string) (Payable, bool, error) {
	var old, body string
	var by identity.UserID
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT request_hash,result_json,created_by,payable_id FROM finance_payable_operations WHERE workspace_id=$1 AND operation_key=$2`, workspace, key).Scan(&old, &body, &by, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return Payable{}, false, nil
	}
	if err != nil {
		return Payable{}, false, err
	}
	if old != hash || by != actor.UserID {
		return Payable{}, false, ErrConflict
	}
	var p Payable
	snapshot := struct {
		*Payable
		SupplierID int64 `json:"supplierId"`
	}{Payable: &p}
	err = json.Unmarshal([]byte(body), &snapshot)
	p.SupplierID = SupplierID(snapshot.SupplierID)
	return p, true, err
}
func payableSaveOperation(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, key, hash string, p Payable) error {
	b, err := json.Marshal(struct {
		*Payable
		SupplierID int64 `json:"supplierId"`
	}{&p, int64(p.SupplierID)})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_payable_operations(workspace_id,operation_key,request_hash,payable_id,result_json,created_by) VALUES($1,$2,$3,$4,$5,$6)`, workspace, key, hash, p.ID, string(b), actor.UserID)
	return err
}
func payableAudit(ctx context.Context, s *Service, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id int64, action string, now time.Time) error {
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.payable." + action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_payable", TargetKey: id, Action: "finance.payable." + action, Outcome: "success", Metadata: "{}", CreatedAt: now})
}
func (s *Service) CreatePayable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PayableInput) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) { return s.createPayable(ctx, actor, workspace, input) })
}
func (s *Service) createPayable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PayableInput) (Payable, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	input.Classification = strings.TrimSpace(input.Classification)
	input.DocumentNumber = strings.TrimSpace(input.DocumentNumber)
	if input.Classification != "" && input.Classification != "fixed" && input.Classification != "variable" {
		return Payable{}, ErrInvalidInput
	}
	amount, err := validateReceivable(input.Amount, input.Currency, input.Locale, input.EffectiveOn, input.DueOn, input.OperationKey)
	category, categoryErr := transactions.ParseCategoryID(input.CategoryID)
	if err != nil || categoryErr != nil || input.DueOn == "" || input.SupplierID <= 0 || !validText(input.DocumentNumber, 200) || !validText(input.Reason, 1000) {
		return Payable{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	hash := payableHash(struct {
		Kind  string
		Input PayableInput
	}{"create", input})
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Payable{}, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return Payable{}, err
	}
	if err = s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
		return Payable{}, err
	}
	var archived bool
	err = tx.QueryRowContext(ctx, `SELECT archived FROM suppliers WHERE workspace_id=$1 AND id=$2`, workspace, input.SupplierID).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return Payable{}, identity.ErrNotFound
	}
	if err != nil {
		return Payable{}, err
	}
	old, found, err := payableOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
	if err != nil {
		return Payable{}, err
	}
	if found {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, old.ID); err != nil {
			return Payable{}, err
		}
		return old, tx.Commit()
	}
	if archived {
		return Payable{}, ErrConflict
	}
	var categoryActive bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2 AND archived=FALSE)`, workspace, category).Scan(&categoryActive); err != nil {
		return Payable{}, err
	}
	if !categoryActive {
		return Payable{}, ErrInvalidInput
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Payable{}, err
	}
	if input.EffectiveOn < today && input.Reason == "" {
		return Payable{}, ErrInvalidInput
	}
	if err = enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return Payable{}, err
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_payables(workspace_id,supplier_id,category_id,amount_minor,currency,effective_on,due_on,document_number,classification,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, input.SupplierID, category, amount, input.Currency, input.EffectiveOn, input.DueOn, input.DocumentNumber, input.Classification, actor.UserID, created).Scan(&id)
	if err != nil {
		return Payable{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_payable_revisions(workspace_id,payable_id,revision,category_id,amount_minor,currency,effective_on,due_on,canceled,reason,created_by,created_at) VALUES($1,$2,1,$3,$4,$5,$6,$7,FALSE,$8,$9,$10)`, workspace, id, category, amount, input.Currency, input.EffectiveOn, input.DueOn, input.Reason, actor.UserID, created)
	if err != nil {
		return Payable{}, err
	}
	p, err := payableRead(ctx, tx, workspace, id, today)
	if err != nil {
		return p, err
	}
	if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
		return p, err
	}
	if err = payableAudit(ctx, s, tx, actor, workspace, id, "created", now); err != nil {
		return p, err
	}
	return p, tx.Commit()
}
func (s *Service) ListPayables(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]Payable, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return nil, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM finance_payables WHERE workspace_id=$1 ORDER BY id`, workspace)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []Payable{}
	for _, id := range ids {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); errors.Is(err, identity.ErrForbidden) {
			continue
		} else if err != nil {
			return nil, err
		}
		p, e := payableRead(ctx, tx, workspace, id, today)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, tx.Commit()
}
func (s *Service) PayPayable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PayablePaymentInput) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) { return s.payPayable(ctx, actor, workspace, input) })
}
func (s *Service) payPayable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PayablePaymentInput) (Payable, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Reason = strings.TrimSpace(input.Reason)
	amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
	expected, e := strconv.ParseInt(input.ExpectedOutstandingMinor, 10, 64)
	balance, be := strconv.ParseInt(input.ExpectedAccountBalanceMinor, 10, 64)
	revision, re := strconv.ParseInt(input.ExpectedAccountRevision, 10, 64)
	category, e2 := transactions.ParseCategoryID(input.CategoryID)
	if err != nil || amount <= 0 || e != nil || expected < 0 || be != nil || balance < 0 || re != nil || revision < 1 || e2 != nil || input.AccountID <= 0 || input.PayableID <= 0 || !validReceivableDate(input.EffectiveOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validText(input.Reason, 1000) {
		return Payable{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	input.ExpectedOutstandingMinor = strconv.FormatInt(expected, 10)
	hash := payableHash(struct {
		Kind  string
		Input PayablePaymentInput
	}{"payment", input})
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Payable{}, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return Payable{}, err
	}
	for _, permission := range []identity.Permission{"finance_accounts:update", "expense_categories:read", "payment_methods:read"} {
		if err = s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return Payable{}, err
		}
	}
	for _, permission := range []identity.Permission{"transactions:read", "transactions:create"} {
		plan, e := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if e != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
			return Payable{}, identity.ErrForbidden
		}
	}
	var accountCurrency string
	var archived bool
	var accountRevision int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,archived,revision`, workspace, input.AccountID).Scan(&accountCurrency, &archived, &accountRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return Payable{}, identity.ErrNotFound
	}
	if err != nil {
		return Payable{}, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
		return Payable{}, err
	}
	var ignored int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, input.PayableID).Scan(&ignored)
	if errors.Is(err, sql.ErrNoRows) {
		return Payable{}, identity.ErrNotFound
	}
	if err != nil {
		return Payable{}, err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, input.PayableID); err != nil {
		return Payable{}, err
	}
	old, found, err := payableOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
	if err != nil {
		return Payable{}, err
	}
	if found {
		return old, tx.Commit()
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Payable{}, err
	}
	p, err := payableRead(ctx, tx, workspace, input.PayableID, today)
	if err != nil {
		return p, err
	}
	if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
		return Payable{}, err
	}
	var currentBalance int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on<=$3`, workspace, input.AccountID, today).Scan(&currentBalance); err != nil {
		return Payable{}, err
	}
	if accountRevision != revision || currentBalance != balance || archived || p.Status == "canceled" || p.Currency != input.Currency || accountCurrency != p.Currency || category != p.CategoryID || input.EffectiveOn < p.EffectiveOn || p.OutstandingMinor != expected || amount > expected {
		return Payable{}, ErrConflict
	}
	var allocated int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM (SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END AS amount FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_payable_credits WHERE workspace_id=$1 AND payable_id=$2 AND status='applied' UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND payable_id=$2) allocations`, workspace, p.ID).Scan(&allocated); err != nil {
		return Payable{}, err
	}
	if amount > p.AmountMinor-allocated {
		return Payable{}, ErrConflict
	}
	if input.EffectiveOn < today && input.Reason == "" {
		return Payable{}, ErrInvalidInput
	}
	var used bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
		return Payable{}, err
	}
	if used {
		return Payable{}, ErrConflict
	}
	entry, err := transactions.NewService(s.db, s.auth).CreateInTx(ctx, tx, actor, workspace, transactions.Input{Description: "Supplier payment", Direction: "out", AmountMinor: amount, Currency: p.Currency, PaymentMethod: input.MethodID, OccurredOn: input.EffectiveOn, CategoryID: &category})
	if err != nil {
		return Payable{}, err
	}
	if entry.ID == 0 {
		return Payable{}, identity.ErrForbidden
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var paymentID, movementID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_payable_payments(workspace_id,payable_id,account_id,transaction_id,amount_minor,effective_on,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, workspace, p.ID, input.AccountID, entry.ID, amount, input.EffectiveOn, input.Reason, actor.UserID, created).Scan(&paymentID)
	if err != nil {
		return Payable{}, err
	}
	if err = validatePayableTimeline(ctx, tx, workspace, p.ID); err != nil {
		return Payable{}, err
	}
	var overallocated bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT SUM(CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS allocated FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2) totals WHERE allocated<0 OR allocated>$3)`, workspace, p.ID, p.AmountMinor).Scan(&overallocated); err != nil {
		return Payable{}, err
	}
	if overallocated {
		return Payable{}, ErrConflict
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO transactions_entry_links(workspace_id,entry_id,source_type,source_id) VALUES($1,$2,'payable_payment',$3)`, workspace, entry.ID, strconv.FormatInt(paymentID, 10))
	if err != nil {
		return Payable{}, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'payable_payment',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, -amount, input.EffectiveOn, strconv.FormatInt(paymentID, 10), actor.UserID, created, input.OperationKey).Scan(&movementID)
	if err != nil {
		return Payable{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_payable_payments SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movementID, workspace, paymentID); err != nil {
		return Payable{}, err
	}
	var negative bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running<0)`, workspace, input.AccountID).Scan(&negative)
	if err != nil {
		return Payable{}, err
	}
	if negative {
		return Payable{}, ErrInvalidInput
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
		return Payable{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_payables SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, p.ID); err != nil {
		return Payable{}, err
	}
	p, err = payableRead(ctx, tx, workspace, p.ID, today)
	if err != nil {
		return p, err
	}
	if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
		return p, err
	}
	if err = payableAudit(ctx, s, tx, actor, workspace, p.ID, "paid", now); err != nil {
		return p, err
	}
	return p, tx.Commit()
}
func (s *Service) CorrectPayable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input PayableCorrection) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) {
		input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
		input.Reason = strings.TrimSpace(input.Reason)
		input.OperationKey = strings.TrimSpace(input.OperationKey)
		amount, err := validateReceivable(input.Amount, input.Currency, input.Locale, input.EffectiveOn, input.DueOn, input.OperationKey)
		category, ce := transactions.ParseCategoryID(input.CategoryID)
		if err != nil || ce != nil || !validReceivableDate(input.CorrectionOn) || input.DueOn == "" || input.Reason == "" || !validText(input.Reason, 1000) || id <= 0 || input.ExpectedRevision < 1 {
			return Payable{}, ErrInvalidInput
		}
		input.Amount = strconv.FormatInt(amount, 10)
		input.Locale = ""
		hash := payableHash(struct {
			Kind  string
			ID    int64
			Input PayableCorrection
		}{"correction", id, input})
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return Payable{}, err
		}
		defer tx.Rollback()
		if err = s.payableAccess(ctx, tx, actor, workspace, "payables:update"); err != nil {
			return Payable{}, err
		}
		if err = s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
			return Payable{}, err
		}
		if err = s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
			return Payable{}, err
		}
		var ignored int64
		err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, id).Scan(&ignored)
		if errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		}
		if err != nil {
			return Payable{}, err
		}
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
			return Payable{}, err
		}
		old, found, err := payableOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
		if err != nil {
			return Payable{}, err
		}
		if found {
			return old, tx.Commit()
		}
		today, err := workspaceToday(ctx, tx, workspace)
		if err != nil {
			return Payable{}, err
		}
		p, err := payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		linked, err := inventoryPurchasePayable(ctx, tx, workspace, id)
		if err != nil {
			return Payable{}, err
		}
		if linked {
			return Payable{}, ErrConflict
		}
		var invalidDate bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND (effective_on>$3 OR (revision>1 AND (correction_on IS NULL OR correction_on>$3))))`, workspace, id, input.CorrectionOn).Scan(&invalidDate); err != nil {
			return Payable{}, err
		}
		if invalidDate || input.CorrectionOn < input.EffectiveOn || input.CorrectionOn > today {
			return Payable{}, ErrInvalidInput
		}
		var paid int64
		if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(allocated),0) FROM (SELECT SUM(amount) OVER (ORDER BY effective_on ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS allocated FROM (SELECT effective_on,SUM(amount) AS amount FROM (SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END AS amount FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2 UNION ALL SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_payable_credits WHERE workspace_id=$1 AND payable_id=$2 AND status='applied' UNION ALL SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND payable_id=$2) events GROUP BY effective_on) daily) totals`, workspace, id).Scan(&paid); err != nil {
			return Payable{}, err
		}
		if p.Revision != input.ExpectedRevision || p.Status == "canceled" || amount < paid || (input.Cancel && paid != 0) || (paid > 0 && (input.Currency != p.Currency || input.EffectiveOn != p.EffectiveOn)) {
			return Payable{}, ErrConflict
		}
		if err = enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
			return Payable{}, err
		}
		var active bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2 AND archived=FALSE)`, workspace, category).Scan(&active); err != nil {
			return Payable{}, err
		}
		if !active {
			return Payable{}, ErrInvalidInput
		}
		now := time.Now().UTC()
		created := now.Format(time.RFC3339Nano)
		_, err = tx.ExecContext(ctx, `UPDATE finance_payables SET category_id=$1,amount_minor=$2,currency=$3,effective_on=$4,due_on=$5,canceled=$6,revision=revision+1 WHERE workspace_id=$7 AND id=$8`, category, amount, input.Currency, input.EffectiveOn, input.DueOn, input.Cancel, workspace, id)
		if err != nil {
			return Payable{}, err
		}
		p, err = payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_payable_revisions(workspace_id,payable_id,revision,category_id,amount_minor,currency,effective_on,due_on,canceled,reason,created_by,created_at,correction_on) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, workspace, id, p.Revision, category, amount, input.Currency, input.EffectiveOn, input.DueOn, input.Cancel, input.Reason, actor.UserID, created, input.CorrectionOn)
		if err != nil {
			return Payable{}, err
		}
		if err = validatePayableTimeline(ctx, tx, workspace, id); err != nil {
			return Payable{}, err
		}
		if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
			return p, err
		}
		if err = payableAudit(ctx, s, tx, actor, workspace, id, "corrected", now); err != nil {
			return p, err
		}
		return p, tx.Commit()
	})
}
func (s *Service) CorrectPayablePayment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id, paymentID int64, input PayablePaymentCorrection) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) {
		input.Reason = strings.TrimSpace(input.Reason)
		input.OperationKey = strings.TrimSpace(input.OperationKey)
		expected, err := strconv.ParseInt(input.ExpectedOutstandingMinor, 10, 64)
		balance, be := strconv.ParseInt(input.ExpectedAccountBalanceMinor, 10, 64)
		revision, re := strconv.ParseInt(input.ExpectedAccountRevision, 10, 64)
		if err != nil || expected < 0 || be != nil || balance < 0 || re != nil || revision < 1 || id <= 0 || paymentID <= 0 || !validReceivableDate(input.EffectiveOn) || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
			return Payable{}, ErrInvalidInput
		}
		input.ExpectedOutstandingMinor = strconv.FormatInt(expected, 10)
		hash := payableHash(struct {
			Kind          string
			ID, PaymentID int64
			Input         PayablePaymentCorrection
		}{"payment_correction", id, paymentID, input})
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return Payable{}, err
		}
		defer tx.Rollback()
		if err = s.payableAccess(ctx, tx, actor, workspace, "payables:update"); err != nil {
			return Payable{}, err
		}
		if err = s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
			return Payable{}, err
		}
		if err = s.authorize(ctx, tx, actor, workspace, "transactions:void"); err != nil {
			return Payable{}, err
		}
		var accountID int64
		err = tx.QueryRowContext(ctx, `SELECT account_id FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2 AND id=$3 AND correction_of IS NULL`, workspace, id, paymentID).Scan(&accountID)
		if errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		}
		if err != nil {
			return Payable{}, err
		}
		var ignored, accountRevision int64
		err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id,revision`, workspace, accountID).Scan(&ignored, &accountRevision)
		if err != nil {
			return Payable{}, err
		}
		if err = s.requireKnownSources(ctx, tx, actor, workspace, accountID); err != nil {
			return Payable{}, err
		}
		err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, id).Scan(&ignored)
		if err != nil {
			return Payable{}, err
		}
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
			return Payable{}, err
		}
		old, found, err := payableOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
		if err != nil {
			return Payable{}, err
		}
		if found {
			return old, tx.Commit()
		}
		today, err := workspaceToday(ctx, tx, workspace)
		if err != nil {
			return Payable{}, err
		}
		p, err := payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		if err = requireAccountStripeEvidence(ctx, tx, workspace, accountID); err != nil {
			return Payable{}, err
		}
		var currentBalance int64
		if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on<=$3`, workspace, accountID, today).Scan(&currentBalance); err != nil {
			return Payable{}, err
		}
		if p.OutstandingMinor != expected || p.Status == "canceled" || accountRevision != revision || currentBalance != balance {
			return Payable{}, ErrConflict
		}
		var amount, transactionID int64
		var originalDate string
		var corrected bool
		err = tx.QueryRowContext(ctx, `SELECT amount_minor,transaction_id,effective_on,EXISTS(SELECT 1 FROM finance_payable_payments c WHERE c.workspace_id=p.workspace_id AND c.correction_of=p.id) FROM finance_payable_payments p WHERE workspace_id=$1 AND id=$2`, workspace, paymentID).Scan(&amount, &transactionID, &originalDate, &corrected)
		if err != nil {
			return Payable{}, err
		}
		if corrected {
			return Payable{}, ErrConflict
		}
		if input.EffectiveOn < originalDate {
			return Payable{}, ErrInvalidInput
		}
		var used bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
			return Payable{}, err
		}
		if used {
			return Payable{}, ErrConflict
		}
		now := time.Now().UTC()
		created := now.Format(time.RFC3339Nano)
		var correctionID, movementID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO finance_payable_payments(workspace_id,payable_id,account_id,transaction_id,amount_minor,effective_on,correction_of,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, workspace, id, accountID, transactionID, amount, input.EffectiveOn, paymentID, input.Reason, actor.UserID, created).Scan(&correctionID)
		if err != nil {
			return Payable{}, err
		}
		if err = validatePayableTimeline(ctx, tx, workspace, id); err != nil {
			return Payable{}, err
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'payable_payment_correction',$5,$6,$7,$8) RETURNING id`, workspace, accountID, amount, input.EffectiveOn, strconv.FormatInt(correctionID, 10), actor.UserID, created, input.OperationKey).Scan(&movementID)
		if err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_payable_payments SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movementID, workspace, correctionID); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO transactions_entry_corrections(workspace_id,entry_id,effective_on,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6)`, workspace, transactionID, input.EffectiveOn, input.Reason, actor.UserID, created); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, accountID); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_payables SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
			return Payable{}, err
		}
		p, err = payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
			return p, err
		}
		if err = payableAudit(ctx, s, tx, actor, workspace, id, "payment_corrected", now); err != nil {
			return p, err
		}
		return p, tx.Commit()
	})
}
func validatePayableTimeline(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, id int64) error {
	var unresolved, invalid bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND revision>1 AND correction_on IS NULL)`, workspace, id).Scan(&unresolved); err != nil {
		return err
	}
	if unresolved {
		return nil
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT effective_on,SUM(amount) OVER (ORDER BY effective_on ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) allocated FROM (SELECT effective_on,SUM(amount) amount FROM (SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END amount FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2 UNION ALL SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_payable_credits WHERE workspace_id=$1 AND payable_id=$2 AND status='applied' UNION ALL SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND payable_id=$2) events GROUP BY effective_on) daily) p WHERE p.allocated<0 OR NOT EXISTS(SELECT 1 FROM finance_payable_revisions r WHERE r.workspace_id=$1 AND r.payable_id=$2 AND r.revision=(SELECT MAX(v.revision) FROM finance_payable_revisions v WHERE v.workspace_id=$1 AND v.payable_id=$2 AND (v.revision=1 OR v.correction_on<=p.effective_on)) AND r.effective_on<=p.effective_on AND r.canceled=FALSE AND r.amount_minor>=p.allocated))`, workspace, id).Scan(&invalid); err != nil {
		return err
	}
	if invalid {
		return ErrConflict
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions r WHERE r.workspace_id=$1 AND r.payable_id=$2 AND r.revision>1 AND ((SELECT COALESCE(SUM(CASE WHEN p.correction_of IS NULL THEN p.amount_minor ELSE -p.amount_minor END),0) FROM finance_payable_payments p WHERE p.workspace_id=r.workspace_id AND p.payable_id=r.payable_id AND p.effective_on<=r.correction_on)+(SELECT COALESCE(SUM(CASE WHEN c.correction_of IS NULL THEN c.amount_minor ELSE -c.amount_minor END),0) FROM finance_payable_credits c WHERE c.workspace_id=r.workspace_id AND c.payable_id=r.payable_id AND c.status='applied' AND c.effective_on<=r.correction_on)+(SELECT COALESCE(SUM(CASE WHEN c.correction_of IS NULL THEN c.amount_minor ELSE -c.amount_minor END),0) FROM finance_card_payable_purchases c WHERE c.workspace_id=r.workspace_id AND c.payable_id=r.payable_id AND c.effective_on<=r.correction_on)>CASE WHEN r.canceled THEN 0 ELSE r.amount_minor END))`, workspace, id).Scan(&invalid); err != nil {
		return err
	}
	if invalid {
		return ErrConflict
	}
	return nil
}

func (s *Service) ResolvePayableCorrectionDate(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id, revision int64, date, reason, operationKey string) error {
	reason = strings.TrimSpace(reason)
	operationKey = strings.TrimSpace(operationKey)
	if id <= 0 || revision <= 1 || !validReceivableDate(date) || reason == "" || !validText(reason, 1000) || operationKey == "" || !validText(operationKey, 200) {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:update"); err != nil {
		return err
	}
	if err = s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
		return err
	}
	var ignored int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, id).Scan(&ignored)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
		return err
	}
	hash := payableHash(struct {
		Kind         string
		ID, Revision int64
		Date, Reason string
	}{"resolve_correction_date", id, revision, date, reason})
	_, found, err := payableOperation(ctx, tx, actor, workspace, operationKey, hash)
	if err != nil {
		return err
	}
	if found {
		return tx.Commit()
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return err
	}
	var current sql.NullString
	var effective string
	err = tx.QueryRowContext(ctx, `SELECT correction_on,effective_on FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND revision=$3`, workspace, id, revision).Scan(&current, &effective)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	if current.Valid {
		return ErrConflict
	}
	var invalid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND ((revision<$3 AND (effective_on>$4 OR (correction_on IS NOT NULL AND correction_on>$4))) OR (revision>$3 AND correction_on IS NOT NULL AND correction_on<$4)))`, workspace, id, revision, date).Scan(&invalid)
	if err != nil {
		return err
	}
	if invalid || date < effective || date > today {
		return ErrInvalidInput
	}
	result, err := tx.ExecContext(ctx, `UPDATE finance_payable_revisions SET correction_on=$1 WHERE workspace_id=$2 AND payable_id=$3 AND revision=$4 AND correction_on IS NULL`, date, workspace, id, revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	if err = validatePayableTimeline(ctx, tx, workspace, id); err != nil {
		return err
	}
	metadata, err := json.Marshal(map[string]any{"revision": revision, "correctionOn": date, "reason": reason})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.payable.correction_date_resolved", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_payable", TargetKey: id, Action: "finance.payable.correction_date_resolved", Outcome: "success", Metadata: string(metadata), CreatedAt: now}); err != nil {
		return err
	}
	p, err := payableRead(ctx, tx, workspace, id, today)
	if err != nil {
		return err
	}
	if err = payableSaveOperation(ctx, tx, actor, workspace, operationKey, hash, p); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) PayableHistory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) ([]PayableRevision, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return nil, err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT revision,amount_minor,currency,effective_on,due_on,canceled,reason,created_at,correction_on FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 ORDER BY revision`, workspace, id)
	if err != nil {
		return nil, err
	}
	result := []PayableRevision{}
	for rows.Next() {
		var r PayableRevision
		if err = rows.Scan(&r.Revision, &r.AmountMinor, &r.Currency, &r.EffectiveOn, &r.DueOn, &r.Canceled, &r.Reason, &r.CreatedAt, &r.CorrectionOn); err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}
func (s *Service) GetPayable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) (Payable, []PayablePayment, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Payable{}, nil, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return Payable{}, nil, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Payable{}, nil, err
	}
	p, err := payableRead(ctx, tx, workspace, id, today)
	if err != nil {
		return p, nil, err
	}
	if p.InventoryPurchase, err = inventoryPurchasePayable(ctx, tx, workspace, id); err != nil {
		return Payable{}, nil, err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
		return Payable{}, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT x.id,x.account_id,COALESCE(x.transaction_id,0),COALESCE(x.movement_id,0),x.amount_minor,x.effective_on,c.id IS NOT NULL,COALESCE(c.reason,''),x.created_at,COALESCE(c.effective_on,''),COALESCE(c.movement_id,0),COALESCE(a.name,'')
		FROM finance_payable_payments x
		LEFT JOIN finance_payable_payments c ON c.workspace_id=x.workspace_id AND c.payable_id=x.payable_id AND c.correction_of=x.id
		LEFT JOIN transactions_entries e ON e.workspace_id=x.workspace_id AND e.id=x.transaction_id
		LEFT JOIN finance_accounts a ON a.workspace_id=e.workspace_id AND a.id=x.account_id
		WHERE x.workspace_id=$1 AND x.payable_id=$2 AND x.correction_of IS NULL ORDER BY x.id`, workspace, id)
	if err != nil {
		return Payable{}, nil, err
	}
	out := []PayablePayment{}
	for rows.Next() {
		var v PayablePayment
		if err = rows.Scan(&v.ID, &v.AccountID, &v.TransactionID, &v.MovementID, &v.AmountMinor, &v.EffectiveOn, &v.Corrected, &v.Reason, &v.CreatedAt, &v.CorrectionOn, &v.ReversalID, &v.AccountName); err != nil {
			rows.Close()
			return Payable{}, nil, err
		}
		out = append(out, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return Payable{}, nil, err
	}
	return p, out, tx.Commit()
}
