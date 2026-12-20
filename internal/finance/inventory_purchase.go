package finance

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

var ErrInsufficientFunds = errors.New("insufficient account funds")

type InventoryPurchaseInput struct {
	SupplierID    SupplierID
	AccountID     AccountID
	CategoryID    string
	PaymentMethod string
	Currency      string
	AmountMinor   int64
	EffectiveOn   string
	DueOn         string
	Reason        string
	OperationKey  string
}

func (s *Service) AuthorizeInventoryHistoryInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, payable int64) error {
	if err := s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return err
	}
	if payable != 0 {
		return s.payableRelatedAccess(ctx, tx, actor, workspace, payable)
	}
	return nil
}

func (s *Service) AuthorizeInventoryPurchaseInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, account AccountID, payable int64) error {
	if err := s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return err
	}
	if payable != 0 {
		if err := s.payableRelatedAccess(ctx, tx, actor, workspace, payable); err != nil {
			return err
		}
	}
	if account == 0 {
		return nil
	}
	for _, permission := range []identity.Permission{"finance_accounts:update", "payment_methods:read"} {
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
	return s.requireKnownSources(ctx, tx, actor, workspace, int64(account))
}

// CreateInventoryPayableInTx records the supplier obligation and optional immediate payment in the caller's transaction.
func (s *Service) CreateInventoryPayableInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, in InventoryPurchaseInput) (int64, int64, error) {
	if err := s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return 0, 0, err
	}
	category, err := transactions.ParseCategoryID(in.CategoryID)
	if err != nil || in.AmountMinor <= 0 || in.SupplierID <= 0 || !validReceivableDate(in.EffectiveOn) || !validReceivableDate(in.DueOn) || in.DueOn < in.EffectiveOn {
		return 0, 0, ErrInvalidInput
	}
	var archived bool
	if err = tx.QueryRowContext(ctx, `SELECT archived FROM suppliers WHERE workspace_id=$1 AND id=$2`, workspace, in.SupplierID).Scan(&archived); errors.Is(err, sql.ErrNoRows) {
		return 0, 0, identity.ErrNotFound
	} else if err != nil {
		return 0, 0, err
	}
	if archived {
		return 0, 0, ErrConflict
	}
	var active bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2 AND archived=FALSE)`, workspace, category).Scan(&active); err != nil {
		return 0, 0, err
	}
	if !active {
		return 0, 0, ErrInvalidInput
	}
	if err = enabledReceivableCurrency(ctx, tx, workspace, in.Currency); err != nil {
		return 0, 0, err
	}
	day, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return 0, 0, err
	}
	if in.EffectiveOn < day && in.Reason == "" {
		return 0, 0, ErrInvalidInput
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var payableID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_payables(workspace_id,supplier_id,category_id,amount_minor,currency,effective_on,due_on,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, workspace, in.SupplierID, category, in.AmountMinor, in.Currency, in.EffectiveOn, in.DueOn, actor.UserID, created).Scan(&payableID)
	if err != nil {
		return 0, 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_payable_revisions(workspace_id,payable_id,revision,category_id,amount_minor,currency,effective_on,due_on,canceled,reason,created_by,created_at) VALUES($1,$2,1,$3,$4,$5,$6,$7,FALSE,$8,$9,$10)`, workspace, payableID, category, in.AmountMinor, in.Currency, in.EffectiveOn, in.DueOn, in.Reason, actor.UserID, created)
	if err != nil {
		return 0, 0, err
	}
	if err = payableAudit(ctx, s, tx, actor, workspace, payableID, "created", now); err != nil {
		return 0, 0, err
	}
	if in.AccountID == 0 {
		return payableID, 0, nil
	}
	for _, permission := range []identity.Permission{"finance_accounts:update", "payment_methods:read"} {
		if err = s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return 0, 0, err
		}
	}
	for _, permission := range []identity.Permission{"transactions:read", "transactions:create"} {
		plan, e := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if e != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
			return 0, 0, identity.ErrForbidden
		}
	}
	var accountCurrency string
	if err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,archived`, workspace, in.AccountID).Scan(&accountCurrency, &archived); errors.Is(err, sql.ErrNoRows) {
		return 0, 0, identity.ErrNotFound
	} else if err != nil {
		return 0, 0, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(in.AccountID)); err != nil {
		return 0, 0, err
	}
	if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(in.AccountID)); err != nil {
		return 0, 0, err
	}
	if archived || accountCurrency != in.Currency {
		return 0, 0, ErrConflict
	}
	entry, err := transactions.NewService(s.db, s.auth).CreateInTx(ctx, tx, actor, workspace, transactions.Input{Description: "Inventory purchase", Direction: "out", AmountMinor: in.AmountMinor, Currency: in.Currency, PaymentMethod: in.PaymentMethod, OccurredOn: in.EffectiveOn, CategoryID: &category})
	if err != nil {
		return 0, 0, err
	}
	if entry.ID == 0 {
		return 0, 0, identity.ErrForbidden
	}
	var paymentID, movementID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_payable_payments(workspace_id,payable_id,account_id,transaction_id,amount_minor,effective_on,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, workspace, payableID, in.AccountID, entry.ID, in.AmountMinor, in.EffectiveOn, in.Reason, actor.UserID, created).Scan(&paymentID)
	if err != nil {
		return 0, 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO transactions_entry_links(workspace_id,entry_id,source_type,source_id) VALUES($1,$2,'payable_payment',$3)`, workspace, entry.ID, strconv.FormatInt(paymentID, 10))
	if err != nil {
		return 0, 0, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'payable_payment',$5,$6,$7,$8) RETURNING id`, workspace, in.AccountID, -in.AmountMinor, in.EffectiveOn, strconv.FormatInt(paymentID, 10), actor.UserID, created, in.OperationKey).Scan(&movementID)
	if err != nil {
		return 0, 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_payable_payments SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movementID, workspace, paymentID); err != nil {
		return 0, 0, err
	}
	var negative bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS UNBOUNDED PRECEDING) AS balance FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE balance<0)`, workspace, in.AccountID).Scan(&negative)
	if err != nil {
		return 0, 0, err
	}
	if negative {
		return 0, 0, ErrInsufficientFunds
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, in.AccountID); err != nil {
		return 0, 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_payables SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, payableID); err != nil {
		return 0, 0, err
	}
	if err = payableAudit(ctx, s, tx, actor, workspace, payableID, "paid", now); err != nil {
		return 0, 0, err
	}
	return payableID, movementID, nil
}

func inventoryPurchasePayable(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, payableID int64) (bool, error) {
	var installed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id='7d15de45-0427-4449-8000-000000000461')`).Scan(&installed); err != nil {
		return false, err
	}
	if !installed {
		return false, nil
	}
	var linked bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_purchases WHERE workspace_id=$1 AND payable_id=$2)`, workspace, payableID).Scan(&linked)
	return linked, err
}
