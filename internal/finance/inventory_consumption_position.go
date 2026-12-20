package finance

import (
	"context"
	"database/sql"
	"math"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type positionConsumption struct {
	id, entry, movement, quantity, category int64
	correction                              sql.NullInt64
	date, name, classification              string
}

func (s *Service) addInventoryConsumptionExpenses(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, asOf string, groups map[string]*PositionCurrency) error {
	var installed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "7d15de45-0427-4449-8000-000000000477").Scan(&installed); err != nil || !installed {
		return err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_consumptions WHERE workspace_id=$1)`, workspace).Scan(&exists); err != nil || !exists {
		return err
	}
	for _, permission := range []identity.Permission{"inventory:read", "catalog_entries:read", "transactions:read", "expense_categories:read", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	for _, feature := range []string{"catalog", "inventory"} {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
		if err != nil {
			return err
		}
		if !available {
			return identity.ErrForbidden
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.id,c.entry_id,c.movement_id,c.quantity,c.category_id,c.correction_of,c.effective_on,e.name,c.classification FROM inventory_consumptions c JOIN catalog_entries e ON e.workspace_id=c.workspace_id AND e.id=c.entry_id WHERE c.workspace_id=$1 AND c.effective_on<=$2 ORDER BY c.id`, workspace, asOf)
	if err != nil {
		return err
	}
	var records []positionConsumption
	for rows.Next() {
		var record positionConsumption
		if err = rows.Scan(&record.id, &record.entry, &record.movement, &record.quantity, &record.category, &record.correction, &record.date, &record.name, &record.classification); err != nil {
			rows.Close()
			return err
		}
		records = append(records, record)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, record := range records {
		amounts, err := consumptionPositionAmounts(ctx, tx, workspace, record)
		if err != nil {
			return err
		}
		for code, amount := range amounts {
			if record.correction.Valid {
				amount = -amount
			}
			group := groups[code]
			if group == nil {
				group = &PositionCurrency{Currency: code}
				groups[code] = group
			}
			index := -1
			for i := range group.Expenses {
				if group.Expenses[i].Classification == record.classification {
					index = i
					break
				}
			}
			if index < 0 {
				group.Expenses = append(group.Expenses, PositionExpense{Classification: record.classification, Sources: []PositionExpenseSource{}})
				index = len(group.Expenses) - 1
			}
			expense := &group.Expenses[index]
			expense.RegisteredMinor, err = positionAdd(expense.RegisteredMinor, amount)
			if err != nil {
				return err
			}
			expense.Sources = append(expense.Sources, PositionExpenseSource{ID: strconv.FormatInt(record.id, 10), Name: record.name, SourceType: "inventory_consumption", CatalogEntryID: id.EncodeKey(id.TypeCatalogEntry, record.entry), RegisteredMinor: amount})
		}
	}
	return nil
}

func consumptionPositionAmounts(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, record positionConsumption) (map[string]int64, error) {
	var movementQuantity int64
	var movementDate string
	if err := tx.QueryRowContext(ctx, `SELECT quantity,effective_on FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND id=$3`, workspace, record.entry, record.movement).Scan(&movementQuantity, &movementDate); err != nil {
		return nil, ErrPositionUnresolved
	}
	if record.quantity <= 0 || movementDate != record.date || (record.classification != "fixed" && record.classification != "variable") {
		return nil, ErrPositionUnresolved
	}
	query := `SELECT quantity,unit_cost_minor,currency FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3 AND source_type='consumption' AND source_id=$4`
	args := []any{workspace, record.entry, record.movement, record.id}
	if record.correction.Valid {
		var originalMovement, originalEntry, originalCategory, originalQuantity int64
		var originalDate, originalClassification string
		var parent sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT movement_id,entry_id,category_id,quantity,effective_on,classification,correction_of FROM inventory_consumptions WHERE workspace_id=$1 AND id=$2`, workspace, record.correction.Int64).Scan(&originalMovement, &originalEntry, &originalCategory, &originalQuantity, &originalDate, &originalClassification, &parent); err != nil || parent.Valid || originalEntry != record.entry || originalCategory != record.category || originalQuantity != record.quantity || originalClassification != record.classification || originalDate > record.date || movementQuantity != record.quantity {
			return nil, ErrPositionUnresolved
		}
		var incomplete bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_cost_allocations a WHERE a.workspace_id=$1 AND a.entry_id=$2 AND a.movement_id=$3 AND (COALESCE(a.source_type,'')<>'consumption' OR COALESCE(a.source_id,0)<>$6 OR NOT EXISTS(SELECT 1 FROM inventory_cost_returns r WHERE r.workspace_id=a.workspace_id AND r.entry_id=a.entry_id AND r.allocation_id=a.id AND r.movement_id=$4 AND r.quantity=a.quantity AND r.unit_cost_minor=a.unit_cost_minor AND r.currency=a.currency AND r.effective_on=$5 AND r.source_type='consumption' AND r.source_id=$7)))`, workspace, record.entry, originalMovement, record.movement, record.date, record.correction.Int64, record.id).Scan(&incomplete); err != nil {
			return nil, err
		}
		if incomplete {
			return nil, ErrPositionUnresolved
		}
		query = `SELECT r.quantity,r.unit_cost_minor,r.currency FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.entry_id=r.entry_id AND a.id=r.allocation_id WHERE r.workspace_id=$1 AND r.entry_id=$2 AND r.movement_id=$3 AND a.movement_id=$4 AND r.effective_on=$5 AND r.source_type='consumption' AND r.source_id=$6 AND a.source_type='consumption' AND a.source_id=$7`
		args = []any{workspace, record.entry, record.movement, originalMovement, record.date, record.id, record.correction.Int64}
	} else if movementQuantity != -record.quantity {
		return nil, ErrPositionUnresolved
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	calculated := map[string]int64{}
	var quantity int64
	for rows.Next() {
		var units, cost int64
		var code string
		if err = rows.Scan(&units, &cost, &code); err != nil {
			rows.Close()
			return nil, err
		}
		if units <= 0 || cost <= 0 || units > math.MaxInt64/cost || quantity > math.MaxInt64-units {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		quantity += units
		calculated[code], err = positionAdd(calculated[code], units*cost)
		if err != nil {
			rows.Close()
			return nil, err
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if quantity != record.quantity {
		return nil, ErrPositionUnresolved
	}
	rows, err = tx.QueryContext(ctx, `SELECT currency,amount_minor FROM inventory_consumption_amounts WHERE workspace_id=$1 AND consumption_id=$2`, workspace, record.id)
	if err != nil {
		return nil, err
	}
	seen := 0
	for rows.Next() {
		var code string
		var amount int64
		if err = rows.Scan(&code, &amount); err != nil {
			rows.Close()
			return nil, err
		}
		if amount <= 0 || calculated[code] != amount {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		seen++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if seen != len(calculated) || seen == 0 {
		return nil, ErrPositionUnresolved
	}
	return calculated, nil
}
