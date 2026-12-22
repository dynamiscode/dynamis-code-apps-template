package inventory

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

var ErrUncostedStock = errors.New("inventory contains units with unknown acquisition age or cost")

type FIFOLot struct {
	Source                                        string
	ID, SourceMovementID, Quantity, UnitCostMinor int64
	Currency, AcquiredOn                          string
	RecordedOrder                                 int64
}

// FIFOCostLotsInTx requires an authorized caller and locks the stock revision.
// It returns lots only when every unit at cutoff has known cost and age.
func FIFOCostLotsInTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, cutoff string) ([]FIFOLot, error) {
	if !validDate(cutoff) {
		return nil, ErrInvalidInput
	}
	var revision int64
	err := tx.QueryRowContext(ctx, `UPDATE inventory_stock SET revision=revision WHERE workspace_id=$1 AND entry_id=$2 RETURNING revision`, workspace, entry).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotTracked
	}
	if err != nil {
		return nil, err
	}
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return nil, err
	}
	if cutoff > day {
		return nil, ErrInvalidInput
	}
	var uncertain bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.quantity<0 AND m.effective_on<=$3
		AND -m.quantity<>COALESCE((SELECT SUM(a.quantity) FROM inventory_cost_allocations a WHERE a.workspace_id=m.workspace_id AND a.entry_id=m.entry_id AND a.movement_id=m.id),0))
		OR EXISTS(SELECT 1 FROM inventory_purchase_lots p WHERE p.workspace_id=$1 AND p.entry_id=$2 AND p.consumed_quantity<>(
			SELECT COALESCE(SUM(a.quantity-COALESCE((SELECT SUM(ret.quantity) FROM inventory_cost_returns ret WHERE ret.workspace_id=a.workspace_id AND ret.allocation_id=a.id),0)),0)
			FROM inventory_cost_allocations a WHERE a.workspace_id=p.workspace_id AND a.entry_id=p.entry_id AND a.lot_source='purchase' AND a.lot_id=p.purchase_id))
		OR EXISTS(SELECT 1 FROM inventory_cost_lots l WHERE l.workspace_id=$1 AND l.entry_id=$2 AND l.consumed_quantity<>(
			SELECT COALESCE(SUM(a.quantity-COALESCE((SELECT SUM(ret.quantity) FROM inventory_cost_returns ret WHERE ret.workspace_id=a.workspace_id AND ret.allocation_id=a.id),0)),0)
			FROM inventory_cost_allocations a WHERE a.workspace_id=l.workspace_id AND a.entry_id=l.entry_id AND a.lot_source='explicit' AND a.lot_id=l.id))`, workspace, entry, cutoff).Scan(&uncertain)
	if err != nil {
		return nil, err
	}
	if uncertain {
		return nil, ErrConflict
	}
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements m
		JOIN inventory_cost_lot_sources s ON s.workspace_id=m.workspace_id AND s.movement_id=m.id
		JOIN inventory_cost_lots l ON l.workspace_id=s.workspace_id AND l.id=s.lot_id AND l.entry_id=m.entry_id
		WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on<=$3 AND s.revision=(
			SELECT MAX(r.revision) FROM inventory_cost_lot_revisions r WHERE r.workspace_id=l.workspace_id AND r.lot_id=l.id
			AND ((r.revision=1 AND r.acquired_on<=$3) OR (r.revision>1 AND r.effective_on<=$3)))
		GROUP BY m.id,m.quantity HAVING SUM(s.quantity)>m.quantity)`, workspace, entry, cutoff).Scan(&uncertain)
	if err != nil {
		return nil, err
	}
	if uncertain {
		return nil, ErrConflict
	}
	var quantity int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(quantity),0) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND effective_on<=$3`, workspace, entry, cutoff).Scan(&quantity); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT source,id,source_movement_id,original_quantity-COALESCE((
		SELECT SUM(a.quantity-COALESCE((SELECT SUM(ret.quantity) FROM inventory_cost_returns ret WHERE ret.workspace_id=a.workspace_id AND ret.allocation_id=a.id AND ret.effective_on<=$3),0))
		FROM inventory_cost_allocations a WHERE a.workspace_id=$1 AND a.entry_id=$2 AND a.lot_source=base.source AND a.lot_id=base.id
		AND a.source_movement_id=base.source_movement_id AND a.effective_on<=$3),0),unit_cost_minor,currency,acquired_on,recorded_order FROM (
		SELECT 'purchase' AS source,p.purchase_id AS id,pur.movement_id AS source_movement_id,p.quantity AS original_quantity,p.unit_cost_minor,p.currency,p.effective_on AS acquired_on,o.id AS recorded_order
		FROM inventory_purchase_lots p JOIN inventory_purchases pur ON pur.workspace_id=p.workspace_id AND pur.id=p.purchase_id
		JOIN inventory_cost_lot_order o ON o.workspace_id=p.workspace_id AND o.entry_id=p.entry_id AND o.source='purchase' AND o.source_id=p.purchase_id
		WHERE p.workspace_id=$1 AND p.entry_id=$2 AND p.effective_on<=$3
		UNION ALL
		SELECT 'explicit',l.id,s.movement_id,s.quantity,r.unit_cost_minor,r.currency,r.acquired_on,o.id
		FROM inventory_cost_lots l JOIN inventory_cost_lot_order o ON o.workspace_id=l.workspace_id AND o.entry_id=l.entry_id AND o.source='explicit' AND o.source_id=l.id
		JOIN inventory_cost_lot_revisions r ON r.workspace_id=l.workspace_id AND r.lot_id=l.id AND r.revision=(
			SELECT MAX(r2.revision) FROM inventory_cost_lot_revisions r2 WHERE r2.workspace_id=l.workspace_id AND r2.lot_id=l.id
			AND ((r2.revision=1 AND r2.acquired_on<=$3) OR (r2.revision>1 AND r2.effective_on<=$3)))
		JOIN inventory_cost_lot_sources s ON s.workspace_id=r.workspace_id AND s.lot_id=r.lot_id AND s.revision=r.revision
		JOIN inventory_movements m ON m.workspace_id=s.workspace_id AND m.id=s.movement_id AND m.entry_id=l.entry_id
		WHERE l.workspace_id=$1 AND l.entry_id=$2 AND r.acquired_on<=$3 AND m.effective_on<=$3
	) base ORDER BY acquired_on,recorded_order,source,id,source_movement_id`, workspace, entry, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lots := []FIFOLot{}
	var total int64
	for rows.Next() {
		var lot FIFOLot
		if err = rows.Scan(&lot.Source, &lot.ID, &lot.SourceMovementID, &lot.Quantity, &lot.UnitCostMinor, &lot.Currency, &lot.AcquiredOn, &lot.RecordedOrder); err != nil {
			return nil, err
		}
		if lot.Quantity < 0 || lot.Quantity > math.MaxInt64-total {
			return nil, ErrConflict
		}
		total += lot.Quantity
		if lot.Quantity > 0 {
			lots = append(lots, lot)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if total != quantity {
		return nil, ErrUncostedStock
	}
	return lots, nil
}
