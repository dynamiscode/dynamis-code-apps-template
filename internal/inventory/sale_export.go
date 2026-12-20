package inventory

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type saleExport struct {
	ID, MovementID, PriceID, Quantity int64
	CorrectionOf                      *int64          `json:"correctionOf,omitempty"`
	EntryID                           catalog.EntryID `json:"entryId"`
	ListedPriceMinor                  *int64          `json:"listedPriceMinor,omitempty"`
	AgreedPriceMinor                  int64           `json:"agreedPriceMinor,string"`
	Currency, EffectiveOn, Reason     string
	CreatedBy                         identity.UserID `json:"createdBy"`
	CreatedAt                         string          `json:"createdAt"`
}

// saleExportSource recognizes only explicit, same-workspace sale movement links.
func (s *Service) saleExportSource(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, movementID int64) (int64, bool, error) {
	var correction sql.NullInt64
	var originalMovement sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT s.correction_of,o.movement_id FROM inventory_sales s LEFT JOIN inventory_sales o ON o.workspace_id=s.workspace_id AND o.entry_id=s.entry_id AND o.id=s.correction_of AND o.correction_of IS NULL WHERE s.workspace_id=$1 AND s.entry_id=$2 AND s.movement_id=$3`, workspace, entry, movementID).Scan(&correction, &originalMovement)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if correction.Valid && !originalMovement.Valid {
		return 0, false, identity.ErrForbidden
	}
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "prices:read", "currencies:read", "members:read"); err != nil {
		return 0, false, err
	}
	if correction.Valid {
		return originalMovement.Int64, true, nil
	}
	return 0, true, nil
}

func (s *Service) exportSales(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	var invalid bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM inventory_sales s
		JOIN inventory_movements m ON m.workspace_id=s.workspace_id AND m.entry_id=s.entry_id AND m.id=s.movement_id
		LEFT JOIN inventory_sales o ON o.workspace_id=s.workspace_id AND o.entry_id=s.entry_id AND o.id=s.correction_of AND o.correction_of IS NULL
		WHERE s.workspace_id=$1 AND (
			(s.correction_of IS NULL AND (m.quantity<>-s.quantity OR s.quantity<>(SELECT COALESCE(SUM(a.quantity),0) FROM inventory_cost_allocations a WHERE a.workspace_id=s.workspace_id AND a.entry_id=s.entry_id AND a.movement_id=s.movement_id)))
			OR (s.correction_of IS NOT NULL AND (o.id IS NULL OR m.quantity<>s.quantity OR s.quantity<>(SELECT COALESCE(SUM(r.quantity),0) FROM inventory_cost_returns r WHERE r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id) OR EXISTS (SELECT 1 FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.entry_id=r.entry_id AND a.id=r.allocation_id WHERE r.workspace_id=s.workspace_id AND r.entry_id=s.entry_id AND r.movement_id=s.movement_id AND a.movement_id<>o.movement_id)))
		))`, workspace).Scan(&invalid)
	if err != nil {
		return nil, 0, err
	}
	if invalid {
		return nil, 0, identity.ErrForbidden
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,entry_id,movement_id,correction_of,price_id,quantity,listed_price_minor,agreed_price_minor,currency,effective_on,reason,created_by,created_at FROM inventory_sales WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	sales := []saleExport{}
	for rows.Next() {
		var v saleExport
		if err = rows.Scan(&v.ID, &v.EntryID, &v.MovementID, &v.CorrectionOf, &v.PriceID, &v.Quantity, &v.ListedPriceMinor, &v.AgreedPriceMinor, &v.Currency, &v.EffectiveOn, &v.Reason, &v.CreatedBy, &v.CreatedAt); err != nil {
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
	sections["inventorySales"] = sales
	return sections, count, nil
}
