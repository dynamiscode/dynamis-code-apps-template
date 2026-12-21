package inventory

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type saleExport struct {
	ID, MovementID, PriceID, Quantity int64
	CorrectionOf                      *int64          `json:"correctionOf,omitempty"`
	EntryID                           catalog.EntryID `json:"entryId"`
	ListedPriceMinor                  *int64          `json:"listedPriceMinor,omitempty"`
	AgreedPriceMinor                  int64           `json:"agreedPriceMinor,string"`
	Currency, EffectiveOn, Reason     string
	SupportReference                  string          `json:"supportReference"`
	CreatedBy                         identity.UserID `json:"createdBy"`
	CreatedAt                         string          `json:"createdAt"`
}

type saleCostExport struct {
	SaleID      int64  `json:"saleId"`
	Currency    string `json:"currency"`
	AmountMinor int64  `json:"amountMinor,string"`
}

type saleReceiptExport struct {
	ID               int64                `json:"id"`
	SaleID           int64                `json:"saleId"`
	AccountID        finance.AccountID    `json:"accountId"`
	DirectID         int64                `json:"directId"`
	MovementID       finance.MovementID   `json:"movementId"`
	TransactionID    transactions.EntryID `json:"transactionId"`
	AmountMinor      int64                `json:"amountMinor,string"`
	Currency         string               `json:"currency"`
	EffectiveOn      string               `json:"effectiveOn"`
	PaymentMethod    string               `json:"paymentMethod"`
	SupportReference string               `json:"supportReference"`
	CorrectionOf     *int64               `json:"correctionOf,omitempty"`
	CreatedBy        identity.UserID      `json:"createdBy"`
	CreatedAt        string               `json:"createdAt"`
}

// saleExportSource reads a sale by its explicit persisted source link.
func (s *Service) saleExportSource(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, saleID int64) (costSourceLink, bool, error) {
	var link costSourceLink
	var correction sql.NullInt64
	var originalMovement sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT s.movement_id,s.correction_of,o.movement_id FROM inventory_sales s LEFT JOIN inventory_sales o ON o.workspace_id=s.workspace_id AND o.entry_id=s.entry_id AND o.id=s.correction_of AND o.correction_of IS NULL WHERE s.workspace_id=$1 AND s.entry_id=$2 AND s.id=$3`, workspace, entry, saleID).Scan(&link.movementID, &correction, &originalMovement)
	if errors.Is(err, sql.ErrNoRows) {
		return costSourceLink{}, false, nil
	}
	if err != nil {
		return costSourceLink{}, false, err
	}
	if correction.Valid && !originalMovement.Valid {
		return costSourceLink{}, false, identity.ErrForbidden
	}
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "prices:read", "currencies:read", "members:read"); err != nil {
		return costSourceLink{}, false, err
	}
	link.kind = "sale"
	link.id = saleID
	if correction.Valid {
		link.originalID = correction.Int64
		link.originalMovementID = originalMovement.Int64
	}
	return link, true, nil
}

func validateSaleExportRows(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) error {
	var invalid bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM inventory_sales s
		JOIN inventory_movements m ON m.workspace_id=s.workspace_id AND m.entry_id=s.entry_id AND m.id=s.movement_id
		LEFT JOIN inventory_sales o ON o.workspace_id=s.workspace_id AND o.entry_id=s.entry_id AND o.id=s.correction_of AND o.correction_of IS NULL
		WHERE s.workspace_id=$1 AND (
			(s.correction_of IS NULL AND (m.quantity<>-s.quantity OR s.quantity<>(SELECT COALESCE(SUM(a.quantity),0) FROM inventory_cost_allocations a WHERE a.workspace_id=s.workspace_id AND a.entry_id=s.entry_id AND a.movement_id=s.movement_id) OR EXISTS (SELECT 1 FROM inventory_cost_allocations a WHERE a.workspace_id=s.workspace_id AND a.entry_id=s.entry_id AND a.movement_id=s.movement_id AND (COALESCE(a.source_type,'')<>'sale' OR COALESCE(a.source_id,0)<>s.id))))
			OR (s.correction_of IS NOT NULL AND (o.id IS NULL OR m.quantity<>s.quantity OR s.quantity<>(SELECT COALESCE(SUM(r.quantity),0) FROM inventory_cost_returns r WHERE r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id) OR EXISTS (SELECT 1 FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.entry_id=r.entry_id AND a.id=r.allocation_id WHERE r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id AND (a.movement_id<>o.movement_id OR COALESCE(a.source_type,'')<>'sale' OR COALESCE(a.source_id,0)<>s.correction_of)) OR EXISTS (SELECT 1 FROM inventory_cost_returns r WHERE r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id AND (COALESCE(r.source_type,'')<>'sale' OR COALESCE(r.source_id,0)<>s.id))))
			OR (SELECT COUNT(*) FROM inventory_sale_costs c WHERE c.workspace_id=s.workspace_id AND c.sale_id=s.id) <> (
				SELECT COUNT(*) FROM (
					SELECT a.currency FROM inventory_cost_allocations a WHERE s.correction_of IS NULL AND a.workspace_id=s.workspace_id AND a.entry_id=s.entry_id AND a.movement_id=s.movement_id GROUP BY a.currency
					UNION ALL
					SELECT r.currency FROM inventory_cost_returns r WHERE s.correction_of IS NOT NULL AND r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id GROUP BY r.currency
				) expected
			)
			OR EXISTS (
				SELECT 1 FROM inventory_sale_costs c
				WHERE c.workspace_id=s.workspace_id AND c.sale_id=s.id AND c.amount_minor <> COALESCE((
					SELECT SUM(a.quantity*a.unit_cost_minor) FROM inventory_cost_allocations a WHERE s.correction_of IS NULL AND a.workspace_id=s.workspace_id AND a.entry_id=s.entry_id AND a.movement_id=s.movement_id AND a.currency=c.currency
				),0) + COALESCE((
					SELECT SUM(r.quantity*r.unit_cost_minor) FROM inventory_cost_returns r WHERE s.correction_of IS NOT NULL AND r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id AND r.currency=c.currency
				),0)
			)
		)
	) OR EXISTS(
		SELECT 1 FROM inventory_sale_receipts r
		JOIN inventory_sales s ON s.workspace_id=r.workspace_id AND s.id=r.sale_id
		JOIN finance_accounts a ON a.workspace_id=r.workspace_id AND a.id=r.account_id
		JOIN finance_direct_movements d ON d.workspace_id=r.workspace_id AND d.id=r.direct_id
		JOIN finance_account_movements m ON m.workspace_id=r.workspace_id AND m.id=r.movement_id
		LEFT JOIN inventory_sale_receipts orig ON orig.workspace_id=r.workspace_id AND orig.id=r.correction_of
		LEFT JOIN finance_direct_movements od ON od.workspace_id=orig.workspace_id AND od.id=orig.direct_id
		WHERE r.workspace_id=$1 AND (
			a.currency<>r.currency OR r.currency<>s.currency OR r.effective_on<>s.effective_on
			OR d.account_id<>r.account_id OR d.movement_id<>r.movement_id OR m.account_id<>r.account_id
			OR m.amount_minor<>r.amount_minor OR m.effective_on<>r.effective_on OR m.source_id<>CAST(d.id AS TEXT)
			OR NOT EXISTS (SELECT 1 FROM transactions_entry_links l WHERE l.workspace_id=r.workspace_id AND l.entry_id=d.transaction_id AND l.source_type='direct' AND l.source_id=CASE WHEN r.correction_of IS NULL THEN CAST(d.id AS TEXT) ELSE CAST(orig.direct_id AS TEXT) END)
			OR (r.correction_of IS NULL AND (r.amount_minor<=0 OR d.correction_of IS NOT NULL OR m.source_type<>'direct' OR r.amount_minor<>s.agreed_price_minor*s.quantity))
			OR (r.correction_of IS NOT NULL AND (r.amount_minor>=0 OR orig.id IS NULL OR orig.correction_of IS NOT NULL OR m.source_type<>'direct_correction' OR d.correction_of IS NULL OR d.correction_of<>orig.direct_id OR od.transaction_id IS NULL OR d.transaction_id<>od.transaction_id OR orig.amount_minor<>-r.amount_minor OR orig.account_id<>r.account_id OR orig.currency<>r.currency OR s.correction_of IS NULL OR orig.sale_id<>s.correction_of))
		)
	)`, workspace).Scan(&invalid)
	if err != nil {
		return err
	}
	if invalid {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) exportSales(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	if err := validateSaleExportRows(ctx, tx, workspace); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,entry_id,movement_id,correction_of,price_id,quantity,listed_price_minor,agreed_price_minor,currency,effective_on,reason,support_reference,created_by,created_at FROM inventory_sales WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	sales := []saleExport{}
	for rows.Next() {
		var v saleExport
		if err = rows.Scan(&v.ID, &v.EntryID, &v.MovementID, &v.CorrectionOf, &v.PriceID, &v.Quantity, &v.ListedPriceMinor, &v.AgreedPriceMinor, &v.Currency, &v.EffectiveOn, &v.Reason, &v.SupportReference, &v.CreatedBy, &v.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		sales = append(sales, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	if len(sales) > 0 {
		if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "prices:read", "currencies:read", "members:read"); err != nil {
			return nil, 0, err
		}
	}
	count += len(sales)
	if count >= limit {
		return nil, count, nil
	}
	costs := []saleCostExport{}
	rows, err = tx.QueryContext(ctx, `SELECT sale_id,currency,amount_minor FROM inventory_sale_costs WHERE workspace_id=$1 ORDER BY sale_id,currency LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var v saleCostExport
		if err = rows.Scan(&v.SaleID, &v.Currency, &v.AmountMinor); err != nil {
			rows.Close()
			return nil, 0, err
		}
		costs = append(costs, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	if len(costs) > 0 {
		if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "prices:read", "currencies:read", "members:read"); err != nil {
			return nil, 0, err
		}
	}
	count += len(costs)
	if count >= limit {
		return nil, count, nil
	}
	receipts := []saleReceiptExport{}
	rows, err = tx.QueryContext(ctx, `SELECT r.id,r.sale_id,r.account_id,r.direct_id,r.movement_id,d.transaction_id,r.amount_minor,r.currency,r.effective_on,r.payment_method,r.support_reference,r.correction_of,r.created_by,r.created_at FROM inventory_sale_receipts r JOIN finance_direct_movements d ON d.workspace_id=r.workspace_id AND d.id=r.direct_id WHERE r.workspace_id=$1 ORDER BY r.id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var v saleReceiptExport
		if err = rows.Scan(&v.ID, &v.SaleID, &v.AccountID, &v.DirectID, &v.MovementID, &v.TransactionID, &v.AmountMinor, &v.Currency, &v.EffectiveOn, &v.PaymentMethod, &v.SupportReference, &v.CorrectionOf, &v.CreatedBy, &v.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		receipts = append(receipts, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, receipt := range receipts {
		readable, e := finance.NewService(s.db, s.auth).InventorySaleReceiptReadableInTx(ctx, tx, actor, workspace, receipt.DirectID)
		if e != nil {
			return nil, 0, e
		}
		if !readable {
			return nil, 0, identity.ErrForbidden
		}
	}
	count += len(receipts)
	if count >= limit {
		return nil, count, nil
	}
	sections["inventorySales"] = sales
	sections["inventorySaleCosts"] = costs
	sections["inventorySaleReceipts"] = receipts
	return sections, count, nil
}
