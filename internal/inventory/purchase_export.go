package inventory

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type purchaseExport struct {
	ID                int64               `json:"id"`
	EntryID           catalog.EntryID     `json:"entryId"`
	SupplierID        finance.SupplierID  `json:"supplierId"`
	Quantity          int64               `json:"quantity"`
	UnitCostMinor     int64               `json:"unitCostMinor,string"`
	Currency          string              `json:"currency"`
	EffectiveOn       string              `json:"effectiveOn"`
	DueOn             string              `json:"dueOn"`
	Reference         string              `json:"reference"`
	PayableID         int64               `json:"payableId"`
	AccountMovementID *finance.MovementID `json:"accountMovementId"`
	MovementID        int64               `json:"movementId"`
	CreatedBy         identity.UserID     `json:"createdBy"`
	CreatedAt         string              `json:"createdAt"`
}

type purchaseLotExport struct {
	PurchaseID    int64           `json:"purchaseId"`
	EntryID       catalog.EntryID `json:"entryId"`
	Quantity      int64           `json:"quantity"`
	UnitCostMinor int64           `json:"unitCostMinor,string"`
	Currency      string          `json:"currency"`
	EffectiveOn   string          `json:"effectiveOn"`
	RecordedOrder int64           `json:"recordedOrder"`
}

func (s *Service) exportPurchases(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	purchases := []purchaseExport{}
	rows, err := tx.QueryContext(ctx, `SELECT id,entry_id,supplier_id,quantity,unit_cost_minor,currency,effective_on,due_on,reference,payable_id,account_movement_id,movement_id,created_by,created_at FROM inventory_purchases WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	immediate := false
	for rows.Next() {
		var v purchaseExport
		if err := rows.Scan(&v.ID, &v.EntryID, &v.SupplierID, &v.Quantity, &v.UnitCostMinor, &v.Currency, &v.EffectiveOn, &v.DueOn, &v.Reference, &v.PayableID, &v.AccountMovementID, &v.MovementID, &v.CreatedBy, &v.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		immediate = immediate || v.AccountMovementID != nil
		purchases = append(purchases, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	if len(purchases) != 0 {
		if err := s.authorize(ctx, tx, actor, workspace, "suppliers:read", "currencies:read", "members:read", "payables:read", "finance_accounts:read", "expense_categories:read"); err != nil {
			return nil, 0, err
		}
		if immediate {
			if err := s.authorize(ctx, tx, actor, workspace, "transactions:read", "payment_methods:read"); err != nil {
				return nil, 0, err
			}
		}
	}
	count += len(purchases)
	if count >= limit {
		return nil, count, nil
	}
	lots := []purchaseLotExport{}
	rows, err = tx.QueryContext(ctx, `SELECT l.purchase_id,l.entry_id,l.quantity,l.unit_cost_minor,l.currency,l.effective_on,o.id FROM inventory_purchase_lots l JOIN inventory_cost_lot_order o ON o.workspace_id=l.workspace_id AND o.entry_id=l.entry_id AND o.source='purchase' AND o.source_id=l.purchase_id WHERE l.workspace_id=$1 ORDER BY l.purchase_id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var v purchaseLotExport
		if err := rows.Scan(&v.PurchaseID, &v.EntryID, &v.Quantity, &v.UnitCostMinor, &v.Currency, &v.EffectiveOn, &v.RecordedOrder); err != nil {
			rows.Close()
			return nil, 0, err
		}
		lots = append(lots, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	count += len(lots)
	if count >= limit {
		return nil, count, nil
	}
	sections["inventoryPurchases"] = purchases
	sections["inventoryPurchaseLots"] = lots
	return s.exportCostLots(ctx, tx, actor, workspace, sections, count, limit)
}
