package inventory

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type allocationExport struct {
	ID               int64           `json:"id"`
	EntryID          catalog.EntryID `json:"entryId"`
	MovementID       int64           `json:"movementId"`
	SourceMovementID int64           `json:"sourceMovementId"`
	LotSource        string          `json:"lotSource"`
	LotID            int64           `json:"lotId"`
	Quantity         int64           `json:"quantity"`
	UnitCostMinor    int64           `json:"unitCostMinor,string"`
	Currency         string          `json:"currency"`
	EffectiveOn      string          `json:"effectiveOn"`
	RecordedOrder    int64           `json:"recordedOrder"`
}

type returnExport struct {
	ID            int64           `json:"id"`
	EntryID       catalog.EntryID `json:"entryId"`
	MovementID    int64           `json:"movementId"`
	AllocationID  int64           `json:"allocationId"`
	Quantity      int64           `json:"quantity"`
	UnitCostMinor int64           `json:"unitCostMinor,string"`
	Currency      string          `json:"currency"`
	EffectiveOn   string          `json:"effectiveOn"`
	original      int64
}

func (s *Service) movementExportSource(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, movement int64) (string, int64, error) {
	saleOriginal, sale, err := s.saleExportSource(ctx, tx, actor, workspace, entry, movement)
	if err != nil {
		return "", 0, err
	}
	consumptionOriginal, consumption, err := s.consumptionExportSource(ctx, tx, actor, workspace, entry, movement)
	if err != nil {
		return "", 0, err
	}
	if sale == consumption {
		return "", 0, identity.ErrForbidden
	}
	if sale {
		return "sale", saleOriginal, nil
	}
	return "consumption", consumptionOriginal, nil
}

func (s *Service) exportCostMovements(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	allocations := []allocationExport{}
	rows, err := tx.QueryContext(ctx, `SELECT id,entry_id,movement_id,source_movement_id,lot_source,lot_id,quantity,unit_cost_minor,currency,effective_on,recorded_order FROM inventory_cost_allocations WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var a allocationExport
		if err = rows.Scan(&a.ID, &a.EntryID, &a.MovementID, &a.SourceMovementID, &a.LotSource, &a.LotID, &a.Quantity, &a.UnitCostMinor, &a.Currency, &a.EffectiveOn, &a.RecordedOrder); err != nil {
			rows.Close()
			return nil, 0, err
		}
		allocations = append(allocations, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, a := range allocations {
		_, original, err := s.movementExportSource(ctx, tx, actor, workspace, a.EntryID, a.MovementID)
		if err != nil {
			return nil, 0, err
		}
		if original != 0 || !exportedAllocationLot(sections, a) {
			return nil, 0, identity.ErrForbidden
		}
	}
	count += len(allocations)
	if count >= limit {
		return nil, count, nil
	}
	returns := []returnExport{}
	rows, err = tx.QueryContext(ctx, `SELECT r.id,r.entry_id,r.movement_id,r.allocation_id,r.quantity,r.unit_cost_minor,r.currency,r.effective_on,a.movement_id FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.entry_id=r.entry_id AND a.id=r.allocation_id WHERE r.workspace_id=$1 ORDER BY r.id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var r returnExport
		if err = rows.Scan(&r.ID, &r.EntryID, &r.MovementID, &r.AllocationID, &r.Quantity, &r.UnitCostMinor, &r.Currency, &r.EffectiveOn, &r.original); err != nil {
			rows.Close()
			return nil, 0, err
		}
		returns = append(returns, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, r := range returns {
		kind, original, err := s.movementExportSource(ctx, tx, actor, workspace, r.EntryID, r.MovementID)
		if err != nil {
			return nil, 0, err
		}
		originalKind, ancestor, err := s.movementExportSource(ctx, tx, actor, workspace, r.EntryID, r.original)
		if err != nil {
			return nil, 0, err
		}
		if original != r.original || ancestor != 0 || originalKind != kind {
			return nil, 0, identity.ErrForbidden
		}
	}
	count += len(returns)
	if count >= limit {
		return nil, count, nil
	}
	sections["inventoryCostAllocations"] = allocations
	sections["inventoryCostReturns"] = returns
	sections, count, err = s.exportSales(ctx, tx, actor, workspace, sections, count, limit)
	if err != nil || sections == nil {
		return nil, count, err
	}
	return s.exportConsumptions(ctx, tx, actor, workspace, sections, count, limit)
}

func exportedAllocationLot(sections map[string]any, a allocationExport) bool {
	if a.LotSource == "purchase" {
		purchases, ok := sections["inventoryPurchases"].([]purchaseExport)
		if !ok {
			return false
		}
		lots, ok := sections["inventoryPurchaseLots"].([]purchaseLotExport)
		if !ok {
			return false
		}
		for _, p := range purchases {
			if p.ID != a.LotID || p.EntryID != a.EntryID || p.MovementID != a.SourceMovementID || p.UnitCostMinor != a.UnitCostMinor || p.Currency != a.Currency || p.EffectiveOn > a.EffectiveOn {
				continue
			}
			for _, lot := range lots {
				if lot.PurchaseID == p.ID && lot.EntryID == p.EntryID && lot.RecordedOrder == a.RecordedOrder && lot.UnitCostMinor == p.UnitCostMinor && lot.Currency == p.Currency && lot.EffectiveOn == p.EffectiveOn && lot.Quantity == p.Quantity {
					return true
				}
			}
		}
		return false
	}
	if a.LotSource != "explicit" {
		return false
	}
	lots, ok := sections["inventoryCostLots"].([]costLotExport)
	if !ok {
		return false
	}
	revisions, ok := sections["inventoryCostLotRevisions"].([]costLotRevisionExport)
	if !ok {
		return false
	}
	sources, ok := sections["inventoryCostLotSources"].([]costLotSourceExport)
	if !ok {
		return false
	}
	for _, lot := range lots {
		if lot.ID != a.LotID || lot.EntryID != a.EntryID || lot.RecordedOrder != a.RecordedOrder {
			continue
		}
		for _, revision := range revisions {
			if revision.LotID != lot.ID || revision.UnitCostMinor != a.UnitCostMinor || revision.Currency != a.Currency || revision.AcquiredOn > a.EffectiveOn {
				continue
			}
			for _, source := range sources {
				if source.LotID == lot.ID && source.Revision == revision.Revision && source.MovementID == a.SourceMovementID {
					return true
				}
			}
		}
	}
	return false
}
