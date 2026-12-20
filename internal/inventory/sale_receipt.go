package inventory

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type SaleCost struct {
	Currency    string
	AmountMinor int64
}

type SaleReceipt struct {
	ID               int64
	AccountID        finance.AccountID
	AccountName      string
	DirectID         int64
	MovementID       finance.MovementID
	TransactionID    transactions.EntryID
	AmountMinor      int64
	Currency         string
	EffectiveOn      string
	PaymentMethod    string
	SupportReference string
	CorrectionOf     int64
	CreatedBy        identity.UserID
	CreatedAt        string
}

type saleReceiptSnapshot struct {
	ID               int64
	AccountID        int64
	AccountName      string
	DirectID         int64
	MovementID       int64
	TransactionID    int64
	AmountMinor      int64
	Currency         string
	EffectiveOn      string
	PaymentMethod    string
	SupportReference string
	CorrectionOf     int64
	CreatedBy        identity.UserID
	CreatedAt        string
}

func (r SaleReceipt) snapshot() saleReceiptSnapshot {
	return saleReceiptSnapshot{ID: r.ID, AccountID: int64(r.AccountID), AccountName: r.AccountName, DirectID: r.DirectID, MovementID: int64(r.MovementID), TransactionID: int64(r.TransactionID), AmountMinor: r.AmountMinor, Currency: r.Currency, EffectiveOn: r.EffectiveOn, PaymentMethod: r.PaymentMethod, SupportReference: r.SupportReference, CorrectionOf: r.CorrectionOf, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt}
}

func (r saleReceiptSnapshot) receipt() SaleReceipt {
	return SaleReceipt{ID: r.ID, AccountID: finance.AccountID(r.AccountID), AccountName: r.AccountName, DirectID: r.DirectID, MovementID: finance.MovementID(r.MovementID), TransactionID: transactions.EntryID(r.TransactionID), AmountMinor: r.AmountMinor, Currency: r.Currency, EffectiveOn: r.EffectiveOn, PaymentMethod: r.PaymentMethod, SupportReference: r.SupportReference, CorrectionOf: r.CorrectionOf, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt}
}

func saleTotal(unitPrice, quantity int64) (int64, error) {
	if unitPrice < 0 || quantity <= 0 || (unitPrice > 0 && quantity > math.MaxInt64/unitPrice) {
		return 0, ErrInvalidInput
	}
	return unitPrice * quantity, nil
}

func saleCostAmounts(allocations []CostAllocation) ([]SaleCost, error) {
	totals := map[string]int64{}
	for _, allocation := range allocations {
		if allocation.Quantity <= 0 || allocation.UnitCostMinor <= 0 || allocation.Quantity > math.MaxInt64/allocation.UnitCostMinor {
			return nil, ErrInvalidInput
		}
		value := allocation.Quantity * allocation.UnitCostMinor
		if totals[allocation.Currency] > math.MaxInt64-value {
			return nil, ErrInvalidInput
		}
		totals[allocation.Currency] += value
	}
	costs := make([]SaleCost, 0, len(totals))
	for currency, amount := range totals {
		costs = append(costs, SaleCost{Currency: currency, AmountMinor: amount})
	}
	sort.Slice(costs, func(i, j int) bool { return costs[i].Currency < costs[j].Currency })
	return costs, nil
}

func saleMargin(total int64, currency string, costs []SaleCost) *int64 {
	if len(costs) == 0 {
		margin := total
		return &margin
	}
	if len(costs) != 1 || costs[0].Currency != currency {
		return nil
	}
	margin := total - costs[0].AmountMinor
	return &margin
}

func loadSaleCosts(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, saleID int64) ([]SaleCost, error) {
	rows, err := tx.QueryContext(ctx, `SELECT currency,amount_minor FROM inventory_sale_costs WHERE workspace_id=$1 AND sale_id=$2 ORDER BY currency`, workspace, saleID)
	if err != nil {
		return nil, err
	}
	costs := []SaleCost{}
	for rows.Next() {
		var cost SaleCost
		if err = rows.Scan(&cost.Currency, &cost.AmountMinor); err != nil {
			rows.Close()
			return nil, err
		}
		costs = append(costs, cost)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return costs, nil
}

func scanSaleReceipt(scan func(...any) error) (SaleReceipt, error) {
	var receipt SaleReceipt
	var accountID, directID, movementID, transactionID, correction int64
	if err := scan(&receipt.ID, &accountID, &receipt.AccountName, &directID, &movementID, &transactionID, &receipt.AmountMinor, &receipt.Currency, &receipt.EffectiveOn, &receipt.PaymentMethod, &receipt.SupportReference, &correction, &receipt.CreatedBy, &receipt.CreatedAt); err != nil {
		return receipt, err
	}
	receipt.AccountID = finance.AccountID(accountID)
	receipt.DirectID = directID
	receipt.MovementID = finance.MovementID(movementID)
	receipt.TransactionID = transactions.EntryID(transactionID)
	receipt.CorrectionOf = correction
	return receipt, nil
}

const saleReceiptSelect = `SELECT r.id,r.account_id,a.name,r.direct_id,r.movement_id,d.transaction_id,r.amount_minor,r.currency,r.effective_on,r.payment_method,r.support_reference,COALESCE(r.correction_of,0),r.created_by,r.created_at FROM inventory_sale_receipts r JOIN finance_accounts a ON a.workspace_id=r.workspace_id AND a.id=r.account_id JOIN finance_direct_movements d ON d.workspace_id=r.workspace_id AND d.id=r.direct_id`

func loadSaleReceipt(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, saleID int64) (*SaleReceipt, error) {
	receipt, err := scanSaleReceipt(tx.QueryRowContext(ctx, saleReceiptSelect+` WHERE r.workspace_id=$1 AND r.sale_id=$2`, workspace, saleID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (s *Service) loadSaleReceiptsForEntry(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entry int64) (map[int64]SaleReceipt, map[int64]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT r.sale_id,r.id,r.account_id,a.name,r.direct_id,r.movement_id,d.transaction_id,r.amount_minor,r.currency,r.effective_on,r.payment_method,r.support_reference,COALESCE(r.correction_of,0),r.created_by,r.created_at FROM inventory_sale_receipts r JOIN inventory_sales s ON s.workspace_id=r.workspace_id AND s.id=r.sale_id JOIN finance_accounts a ON a.workspace_id=r.workspace_id AND a.id=r.account_id JOIN finance_direct_movements d ON d.workspace_id=r.workspace_id AND d.id=r.direct_id WHERE r.workspace_id=$1 AND s.entry_id=$2 ORDER BY r.id`, workspace, entry)
	if err != nil {
		return nil, nil, err
	}
	type saleReceiptRow struct {
		saleID  int64
		receipt SaleReceipt
	}
	all := []saleReceiptRow{}
	for rows.Next() {
		var saleID int64
		var receipt SaleReceipt
		var accountID, directID, movementID, transactionID, correction int64
		if err = rows.Scan(&saleID, &receipt.ID, &accountID, &receipt.AccountName, &directID, &movementID, &transactionID, &receipt.AmountMinor, &receipt.Currency, &receipt.EffectiveOn, &receipt.PaymentMethod, &receipt.SupportReference, &correction, &receipt.CreatedBy, &receipt.CreatedAt); err != nil {
			rows.Close()
			return nil, nil, err
		}
		receipt.AccountID = finance.AccountID(accountID)
		receipt.DirectID = directID
		receipt.MovementID = finance.MovementID(movementID)
		receipt.TransactionID = transactions.EntryID(transactionID)
		receipt.CorrectionOf = correction
		all = append(all, saleReceiptRow{saleID: saleID, receipt: receipt})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	fs := finance.NewService(s.db, s.auth)
	readable := map[int64]SaleReceipt{}
	hasReceipt := map[int64]bool{}
	for _, item := range all {
		hasReceipt[item.saleID] = true
		ok, err := fs.InventorySaleReceiptReadableInTx(ctx, tx, actor, workspace, item.receipt.DirectID)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			readable[item.saleID] = item.receipt
		}
	}
	return readable, hasReceipt, nil
}
