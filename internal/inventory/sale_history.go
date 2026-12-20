package inventory

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) CanSell(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "inventory:update", "catalog_entries:read", "prices:read", "currencies:read")
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Service) CanReceipt(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "inventory:update", "catalog_entries:read", "prices:read", "currencies:read")
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = finance.NewService(s.db, s.auth).AuthorizeInventorySaleReceiptInTx(ctx, tx, actor, workspace, 0)
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Service) SaleHistory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID) ([]Sale, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "prices:read", "currencies:read"); err != nil {
		return nil, err
	}
	if err = entryExists(ctx, tx, workspace, entry, false); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,movement_id,correction_of,price_id,quantity,listed_price_minor,agreed_price_minor,currency,effective_on,reason,support_reference FROM inventory_sales WHERE workspace_id=$1 AND entry_id=$2 ORDER BY id DESC`, workspace, entry)
	if err != nil {
		return nil, err
	}
	result := []Sale{}
	for rows.Next() {
		var sale Sale
		var correction, listed sql.NullInt64
		if err = rows.Scan(&sale.ID, &sale.MovementID, &correction, &sale.PriceID, &sale.Quantity, &listed, &sale.AgreedPriceMinor, &sale.Currency, &sale.EffectiveOn, &sale.Reason, &sale.SupportReference); err != nil {
			rows.Close()
			return nil, err
		}
		sale.EntryID = entry
		if correction.Valid {
			sale.CorrectionOf = correction.Int64
		}
		if listed.Valid {
			sale.ListedPriceMinor = &listed.Int64
		}
		result = append(result, sale)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	costs := map[int64][]SaleCost{}
	rows, err = tx.QueryContext(ctx, `SELECT c.sale_id,c.currency,c.amount_minor FROM inventory_sale_costs c JOIN inventory_sales s ON s.workspace_id=c.workspace_id AND s.id=c.sale_id WHERE c.workspace_id=$1 AND s.entry_id=$2 ORDER BY c.sale_id,c.currency`, workspace, entry)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var saleID int64
		var cost SaleCost
		if err = rows.Scan(&saleID, &cost.Currency, &cost.AmountMinor); err != nil {
			rows.Close()
			return nil, err
		}
		costs[saleID] = append(costs[saleID], cost)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	receipts, hasReceipts, err := s.loadSaleReceiptsForEntry(ctx, tx, actor, workspace, int64(entry))
	if err != nil {
		return nil, err
	}
	for i := range result {
		sale := &result[i]
		total, e := saleTotal(sale.AgreedPriceMinor, sale.Quantity)
		if e != nil {
			return nil, e
		}
		sale.TotalMinor = total
		sale.CostAmounts = costs[sale.ID]
		if sale.CostAmounts == nil {
			sale.CostAmounts = []SaleCost{}
		}
		sale.MarginMinor = saleMargin(total, sale.Currency, sale.CostAmounts)
		sale.HasReceipt = hasReceipts[sale.ID]
		if receipt, ok := receipts[sale.ID]; ok {
			copy := receipt
			sale.Receipt = &copy
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
