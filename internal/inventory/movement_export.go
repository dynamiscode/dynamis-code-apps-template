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
	SourceType       string          `json:"sourceType"`
	SourceID         int64           `json:"sourceId"`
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
	ID                   int64           `json:"id"`
	EntryID              catalog.EntryID `json:"entryId"`
	MovementID           int64           `json:"movementId"`
	AllocationID         int64           `json:"allocationId"`
	SourceType           string          `json:"sourceType"`
	SourceID             int64           `json:"sourceId"`
	Quantity             int64           `json:"quantity"`
	UnitCostMinor        int64           `json:"unitCostMinor,string"`
	Currency             string          `json:"currency"`
	EffectiveOn          string          `json:"effectiveOn"`
	original             int64
	allocationSourceType string
	allocationSourceID   int64
}

type costSourceLink struct {
	kind               string
	id                 int64
	movementID         int64
	originalID         int64
	originalMovementID int64
}

func (s *Service) costExportSource(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, sourceType string, sourceID int64) (costSourceLink, error) {
	if sourceID <= 0 {
		return costSourceLink{}, identity.ErrForbidden
	}
	var link costSourceLink
	var found bool
	var err error
	switch sourceType {
	case "sale":
		link, found, err = s.saleExportSource(ctx, tx, actor, workspace, entry, sourceID)
	case "consumption":
		link, found, err = s.consumptionExportSource(ctx, tx, actor, workspace, entry, sourceID)
	default:
		return costSourceLink{}, identity.ErrForbidden
	}
	if err != nil {
		return costSourceLink{}, err
	}
	if !found {
		return costSourceLink{}, identity.ErrForbidden
	}
	return link, nil
}

func (s *Service) exportCostMovements(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	allocations := []allocationExport{}
	rows, err := tx.QueryContext(ctx, `SELECT id,entry_id,movement_id,source_movement_id,lot_source,lot_id,quantity,unit_cost_minor,currency,effective_on,recorded_order,COALESCE(source_type,''),COALESCE(source_id,0) FROM inventory_cost_allocations WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var a allocationExport
		if err = rows.Scan(&a.ID, &a.EntryID, &a.MovementID, &a.SourceMovementID, &a.LotSource, &a.LotID, &a.Quantity, &a.UnitCostMinor, &a.Currency, &a.EffectiveOn, &a.RecordedOrder, &a.SourceType, &a.SourceID); err != nil {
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
		source, err := s.costExportSource(ctx, tx, actor, workspace, a.EntryID, a.SourceType, a.SourceID)
		if err != nil {
			return nil, 0, err
		}
		if source.kind != a.SourceType || source.id != a.SourceID || source.movementID != a.MovementID || source.originalID != 0 || source.originalMovementID != 0 || !exportedAllocationLot(sections, a) {
			return nil, 0, identity.ErrForbidden
		}
	}
	count += len(allocations)
	if count >= limit {
		return nil, count, nil
	}
	returns := []returnExport{}
	rows, err = tx.QueryContext(ctx, `SELECT r.id,r.entry_id,r.movement_id,r.allocation_id,r.quantity,r.unit_cost_minor,r.currency,r.effective_on,COALESCE(r.source_type,''),COALESCE(r.source_id,0),a.movement_id,COALESCE(a.source_type,''),COALESCE(a.source_id,0) FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.entry_id=r.entry_id AND a.id=r.allocation_id WHERE r.workspace_id=$1 ORDER BY r.id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var r returnExport
		if err = rows.Scan(&r.ID, &r.EntryID, &r.MovementID, &r.AllocationID, &r.Quantity, &r.UnitCostMinor, &r.Currency, &r.EffectiveOn, &r.SourceType, &r.SourceID, &r.original, &r.allocationSourceType, &r.allocationSourceID); err != nil {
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
		source, err := s.costExportSource(ctx, tx, actor, workspace, r.EntryID, r.SourceType, r.SourceID)
		if err != nil {
			return nil, 0, err
		}
		if source.kind != r.SourceType || source.id != r.SourceID || source.movementID != r.MovementID || source.originalID == 0 || source.originalMovementID != r.original {
			return nil, 0, identity.ErrForbidden
		}
		allocationSource, err := s.costExportSource(ctx, tx, actor, workspace, r.EntryID, r.allocationSourceType, r.allocationSourceID)
		if err != nil {
			return nil, 0, err
		}
		if allocationSource.kind != source.kind || allocationSource.id != source.originalID || allocationSource.movementID != r.original || allocationSource.originalID != 0 || allocationSource.originalMovementID != 0 {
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
