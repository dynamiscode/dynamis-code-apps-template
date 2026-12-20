package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/reporting"
)

// CurrentInventoryReport returns current stock units, exact FIFO cost and catalog price data.
// It is deliberately not date-filtered: the report always describes current stock.
func (s *Service) CurrentInventoryReport(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, order string) (reporting.Table, error) {
	switch order {
	case "", "name_asc", "name_desc", "quantity_asc", "quantity_desc", "total_cost_asc", "total_cost_desc":
	default:
		return reporting.Table{}, fmt.Errorf("%w: %w", ErrInvalidInput, reporting.ErrInvalid)
	}
	if order == "" {
		order = "name_asc"
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return reporting.Table{}, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "prices:read", "currencies:read"); err != nil {
		return reporting.Table{}, err
	}
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	currencies, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	decimals := make(map[string]int, len(currencies))
	for _, item := range currencies {
		decimals[item.Code] = item.Decimals
	}
	type stockRow struct {
		entryID   catalog.EntryID
		name      string
		unit      string
		threshold *int64
		quantity  int64
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.entry_id,e.name,s.unit,s.threshold
		FROM inventory_stock s
		JOIN catalog_entries e ON e.workspace_id=s.workspace_id AND e.id=s.entry_id
		WHERE s.workspace_id=$1
		ORDER BY e.name,s.entry_id`, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	var stocks []stockRow
	for rows.Next() {
		var item stockRow
		if err = rows.Scan(&item.entryID, &item.name, &item.unit, &item.threshold); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(quantity),0) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND effective_on<=$3`, workspace, item.entryID, day).Scan(&item.quantity); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		stocks = append(stocks, item)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return reporting.Table{}, err
	}
	if err = rows.Close(); err != nil {
		return reporting.Table{}, err
	}
	columns := []reporting.Column{
		{Key: "entryId", Kind: reporting.Identifier},
		{Key: "name", Kind: reporting.Text},
		{Key: "unit", Kind: reporting.Text},
		{Key: "quantity", Kind: reporting.Number},
		{Key: "threshold", Kind: reporting.Number},
		{Key: "lowStock", Kind: reporting.Text},
		{Key: "currency", Kind: reporting.Text},
		{Key: "unitCost", Kind: reporting.Number},
		{Key: "totalCost", Kind: reporting.Number},
		{Key: "costStatus", Kind: reporting.Text},
		{Key: "price", Kind: reporting.Number},
		{Key: "priceMode", Kind: reporting.Text},
		{Key: "priceCurrency", Kind: reporting.Text},
		{Key: "priceVariant", Kind: reporting.Text},
	}
	var allRows [][]string
	for _, item := range stocks {
		thresholdText := ""
		lowStock := ""
		if item.threshold != nil {
			thresholdText = strconv.FormatInt(*item.threshold, 10)
			if item.quantity <= *item.threshold {
				lowStock = "yes"
			} else {
				lowStock = "no"
			}
		}
		var price, priceMode, priceCurrency, priceVariant string
		err = tx.QueryRowContext(ctx, `SELECT p.mode,COALESCE(p.amount,''),p.currency,p.variant
			FROM catalog_prices p
			JOIN catalog_entries e ON e.id=p.entry_id
			WHERE e.workspace_id=$1 AND p.entry_id=$2
			ORDER BY CASE WHEN p.mode='fixed' AND p.amount IS NOT NULL THEN 0 ELSE 1 END,p.id LIMIT 1`, workspace, item.entryID).Scan(&priceMode, &price, &priceCurrency, &priceVariant)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return reporting.Table{}, err
		}
		// FIFO lots describe the current on-hand cost. Uncosted or unresolved stock is labeled, never inferred as zero.
		lots, costErr := FIFOCostLotsInTx(ctx, tx, workspace, item.entryID, day)
		costStatus := "valued"
		if errors.Is(costErr, ErrUncostedStock) || errors.Is(costErr, ErrConflict) {
			costStatus = "unavailable"
			lots = nil
		} else if costErr != nil {
			return reporting.Table{}, fmt.Errorf("%w: %w", costErr, reporting.ErrUnresolved)
		}
		type currencyCost struct {
			quantity      int64
			totalMinor    *big.Int
			unitCostMinor int64
			uniform       bool
		}
		byCurrency := map[string]*currencyCost{}
		if costStatus == "valued" {
			for _, lot := range lots {
				entry := byCurrency[lot.Currency]
				if entry == nil {
					entry = &currencyCost{totalMinor: new(big.Int), unitCostMinor: lot.UnitCostMinor, uniform: true}
					byCurrency[lot.Currency] = entry
				}
				entry.quantity += lot.Quantity
				term := new(big.Int).Mul(big.NewInt(lot.Quantity), big.NewInt(lot.UnitCostMinor))
				entry.totalMinor.Add(entry.totalMinor, term)
				if entry.unitCostMinor != lot.UnitCostMinor {
					entry.uniform = false
				}
			}
		}
		codes := make([]string, 0, len(byCurrency))
		for code := range byCurrency {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		if len(codes) == 0 {
			costStatus := costStatus
			allRows = append(allRows, []string{item.entryID.String(), item.name, item.unit, strconv.FormatInt(item.quantity, 10), thresholdText, lowStock, "", "", "", costStatus, price, priceMode, priceCurrency, priceVariant})
			continue
		}
		for _, code := range codes {
			cost := byCurrency[code]
			scale, ok := decimals[code]
			if !ok {
				return reporting.Table{}, fmt.Errorf("%w: %w", ErrConflict, reporting.ErrUnresolved)
			}
			unitCost := "mixed"
			if cost.uniform {
				unitCost = reporting.MinorDecimal(cost.unitCostMinor, scale)
			}
			totalCost := reporting.BigMinorDecimal(cost.totalMinor, scale)
			allRows = append(allRows, []string{item.entryID.String(), item.name, item.unit, strconv.FormatInt(item.quantity, 10), thresholdText, lowStock, code, unitCost, totalCost, costStatus, price, priceMode, priceCurrency, priceVariant})
		}
	}
	if len(allRows) > reporting.MaxRows {
		return reporting.Table{}, reporting.ErrTooManyRows
	}
	switch order {
	case "name_desc":
		reporting.SortRows(allRows, []int{1, 0, 6}, []bool{false, false, false}, []bool{true, true, true})
	case "quantity_desc":
		reporting.SortRows(allRows, []int{3, 1}, []bool{true, false}, []bool{true, false})
	case "quantity_asc":
		reporting.SortRows(allRows, []int{3, 1}, []bool{true, false}, []bool{false, false})
	case "total_cost_desc":
		reporting.SortRows(allRows, []int{8, 1}, []bool{true, false}, []bool{true, false})
	case "total_cost_asc":
		reporting.SortRows(allRows, []int{8, 1}, []bool{true, false}, []bool{false, false})
	default:
		reporting.SortRows(allRows, []int{1, 0, 6}, []bool{false, false, false}, []bool{false, false, false})
	}
	if allRows == nil {
		allRows = [][]string{}
	}
	table := reporting.Table{
		Report:      "current-inventory",
		Title:       "Current inventory",
		Role:        string(actor.Role),
		Actor:       strconv.FormatInt(int64(actor.UserID), 10),
		Scope:       "Current inventory · Current stock as of " + day + " (not a historical date-filtered report) · Order: " + order,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Columns:     columns,
		Rows:        allRows,
	}
	if err = table.Validate(); err != nil {
		return reporting.Table{}, err
	}
	if err = tx.Commit(); err != nil {
		return reporting.Table{}, err
	}
	return table, nil
}
