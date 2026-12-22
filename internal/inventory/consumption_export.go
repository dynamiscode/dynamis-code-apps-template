package inventory

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func (s *Service) consumptionExportSource(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, consumptionID int64) (costSourceLink, bool, error) {
	var link costSourceLink
	var correction, originalMovement, originalCorrection, originalEntry sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT c.movement_id,c.correction_of,o.movement_id,o.correction_of,o.entry_id
		FROM inventory_consumptions c LEFT JOIN inventory_consumptions o ON o.workspace_id=c.workspace_id AND o.id=c.correction_of
		WHERE c.workspace_id=$1 AND c.entry_id=$2 AND c.id=$3`, workspace, entry, consumptionID).Scan(&link.movementID, &correction, &originalMovement, &originalCorrection, &originalEntry)
	if errors.Is(err, sql.ErrNoRows) {
		return costSourceLink{}, false, nil
	}
	if err != nil {
		return costSourceLink{}, false, err
	}
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "transactions:read", "expense_categories:read", "currencies:read"); err != nil {
		return costSourceLink{}, false, err
	}
	link.kind = "consumption"
	link.id = consumptionID
	if correction.Valid {
		if !originalMovement.Valid || originalMovement.Int64 <= 0 || originalCorrection.Valid || !originalEntry.Valid || originalEntry.Int64 != int64(entry) {
			return costSourceLink{}, false, identity.ErrForbidden
		}
		link.originalID = correction.Int64
		link.originalMovementID = originalMovement.Int64
	}
	return link, true, nil
}

type consumptionExport struct {
	ID             int64                   `json:"id"`
	EntryID        catalog.EntryID         `json:"entryId"`
	MovementID     int64                   `json:"movementId"`
	CorrectionOf   *int64                  `json:"correctionOf"`
	Quantity       int64                   `json:"quantity"`
	EffectiveOn    string                  `json:"effectiveOn"`
	Reason         string                  `json:"reason"`
	CategoryID     transactions.CategoryID `json:"categoryId"`
	Classification string                  `json:"classification"`
	CreatedAt      string                  `json:"createdAt"`
}

type consumptionAmountExport struct {
	ConsumptionID int64  `json:"consumptionId"`
	Currency      string `json:"currency"`
	AmountMinor   int64  `json:"amountMinor,string"`
}

func (s *Service) exportConsumptions(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	records := []consumptionExport{}
	rows, err := tx.QueryContext(ctx, `SELECT id,entry_id,movement_id,correction_of,quantity,effective_on,reason,category_id,classification,created_at FROM inventory_consumptions WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var record consumptionExport
		if err = rows.Scan(&record.ID, &record.EntryID, &record.MovementID, &record.CorrectionOf, &record.Quantity, &record.EffectiveOn, &record.Reason, &record.CategoryID, &record.Classification, &record.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		records = append(records, record)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	if len(records) > 0 {
		if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "transactions:read", "expense_categories:read", "currencies:read"); err != nil {
			return nil, 0, err
		}
	}
	count += len(records)
	if count >= limit {
		return nil, count, nil
	}
	amounts := []consumptionAmountExport{}
	rows, err = tx.QueryContext(ctx, `SELECT consumption_id,currency,amount_minor FROM inventory_consumption_amounts WHERE workspace_id=$1 ORDER BY consumption_id,currency LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var amount consumptionAmountExport
		if err = rows.Scan(&amount.ConsumptionID, &amount.Currency, &amount.AmountMinor); err != nil {
			rows.Close()
			return nil, 0, err
		}
		amounts = append(amounts, amount)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	count += len(amounts)
	if count >= limit {
		return nil, count, nil
	}
	if err = validateConsumptionExports(ctx, tx, workspace, sections, records, amounts); err != nil {
		return nil, 0, err
	}
	sections["inventoryConsumptions"] = records
	sections["inventoryConsumptionAmounts"] = amounts
	return sections, count, nil
}

func validateConsumptionExports(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, sections map[string]any, records []consumptionExport, amounts []consumptionAmountExport) error {
	allocations, allocationsOK := sections["inventoryCostAllocations"].([]allocationExport)
	returns, returnsOK := sections["inventoryCostReturns"].([]returnExport)
	if !allocationsOK || !returnsOK {
		return identity.ErrForbidden
	}
	for _, record := range records {
		var movementQuantity int64
		var movementDate string
		if err := tx.QueryRowContext(ctx, `SELECT quantity,effective_on FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND id=$3`, workspace, record.EntryID, record.MovementID).Scan(&movementQuantity, &movementDate); err != nil {
			return identity.ErrForbidden
		}
		if record.Quantity <= 0 || movementDate != record.EffectiveOn {
			return identity.ErrForbidden
		}
		correction := record.CorrectionOf != nil
		if correction {
			found := false
			for _, original := range records {
				if original.ID == *record.CorrectionOf && original.CorrectionOf == nil && original.EntryID == record.EntryID && original.Quantity == record.Quantity && original.CategoryID == record.CategoryID && original.Classification == record.Classification && original.EffectiveOn <= record.EffectiveOn {
					found = true
					break
				}
			}
			if !found || movementQuantity != record.Quantity {
				return identity.ErrForbidden
			}
		} else if movementQuantity != -record.Quantity {
			return identity.ErrForbidden
		}
		totals := map[string]int64{}
		var quantity int64
		add := func(units, unitCost int64, code string) bool {
			if units <= 0 || unitCost <= 0 || units > math.MaxInt64/unitCost || quantity > math.MaxInt64-units {
				return false
			}
			value := units * unitCost
			if totals[code] > math.MaxInt64-value {
				return false
			}
			quantity += units
			totals[code] += value
			return true
		}
		if correction {
			for _, r := range returns {
				if r.MovementID == record.MovementID && (r.EntryID != record.EntryID || r.EffectiveOn != record.EffectiveOn || r.SourceType != "consumption" || r.SourceID != record.ID || r.allocationSourceType != "consumption" || r.allocationSourceID != *record.CorrectionOf || !add(r.Quantity, r.UnitCostMinor, r.Currency)) {
					return identity.ErrForbidden
				}
			}
		} else {
			for _, a := range allocations {
				if a.MovementID == record.MovementID && (a.EntryID != record.EntryID || a.EffectiveOn != record.EffectiveOn || a.SourceType != "consumption" || a.SourceID != record.ID || !add(a.Quantity, a.UnitCostMinor, a.Currency)) {
					return identity.ErrForbidden
				}
			}
		}
		if quantity != record.Quantity {
			return identity.ErrForbidden
		}
		seen := 0
		for _, amount := range amounts {
			if amount.ConsumptionID == record.ID {
				if amount.AmountMinor <= 0 || totals[amount.Currency] != amount.AmountMinor {
					return identity.ErrForbidden
				}
				seen++
			}
		}
		if seen != len(totals) || seen == 0 {
			return identity.ErrForbidden
		}
	}
	return nil
}
