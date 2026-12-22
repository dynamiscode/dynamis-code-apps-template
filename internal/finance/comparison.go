package finance

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	platformid "example.com/dynamis-code/apps-template/internal/platform/id"
)

// ComparisonSource identifies one effective-dated source contributing to a
// recognized-results or actual-cash-flow total. Amounts are signed so they sum
// to the row total; expenses are positive recognized costs and credits are negative.
type ComparisonSource struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Name           string `json:"name,omitempty"`
	EffectiveOn    string `json:"effectiveOn"`
	AmountMinor    int64  `json:"amountMinor,string"`
	Currency       string `json:"currency,omitempty"`
	Classification string `json:"classification,omitempty"`
	Reference      string `json:"reference,omitempty"`
	Reason         string `json:"reason,omitempty"`
	DocumentNumber string `json:"documentNumber,omitempty"`
	Corrected      bool   `json:"corrected,omitempty"`
	EntryID        string `json:"entryId,omitempty"`
	ParentID       string `json:"parentId,omitempty"`
	SourceID       string `json:"sourceId,omitempty"`
	AccountID      string `json:"accountId,omitempty"`
	MovementID     string `json:"movementId,omitempty"`
	TransactionID  string `json:"transactionId,omitempty"`
}

type ComparisonRow struct {
	AmountMinor int64              `json:"amountMinor,string"`
	Sources     []ComparisonSource `json:"sources"`
}

type ComparisonRecognized struct {
	Sales            ComparisonRow `json:"sales"`
	FixedExpenses    ComparisonRow `json:"fixedExpenses"`
	VariableExpenses ComparisonRow `json:"variableExpenses"`
	OtherCosts       ComparisonRow `json:"otherCosts"`
	TotalExpenses    ComparisonRow `json:"totalExpenses"`
	OperatingResult  ComparisonRow `json:"operatingResult"`
}

type ComparisonCashFlow struct {
	Receipts ComparisonRow `json:"receipts"`
	Payments ComparisonRow `json:"payments"`
	Net      ComparisonRow `json:"net"`
}

type ComparisonCurrency struct {
	Currency   string               `json:"currency"`
	Decimals   int                  `json:"decimals"`
	Recognized ComparisonRecognized `json:"recognized"`
	CashFlow   ComparisonCashFlow   `json:"cashFlow"`
}

type ComparisonReport struct {
	Status     string               `json:"status"`
	Period     string               `json:"period"`
	Start      string               `json:"start"`
	End        string               `json:"end"`
	Currency   string               `json:"currency,omitempty"`
	Currencies []ComparisonCurrency `json:"currencies"`
}

func newComparisonCurrency(code string, decimals int) ComparisonCurrency {
	row := func() ComparisonRow { return ComparisonRow{Sources: []ComparisonSource{}} }
	return ComparisonCurrency{
		Currency: code,
		Decimals: decimals,
		Recognized: ComparisonRecognized{
			Sales:            row(),
			FixedExpenses:    row(),
			VariableExpenses: row(),
			OtherCosts:       row(),
			TotalExpenses:    row(),
			OperatingResult:  row(),
		},
		CashFlow: ComparisonCashFlow{Receipts: row(), Payments: row(), Net: row()},
	}
}

func comparisonAdd(row *ComparisonRow, source ComparisonSource) error {
	amount, err := positionAdd(row.AmountMinor, source.AmountMinor)
	if err != nil {
		return ErrPositionUnresolved
	}
	row.AmountMinor = amount
	row.Sources = append(row.Sources, source)
	return nil
}

func comparisonSum(rows ...ComparisonRow) (ComparisonRow, error) {
	result := ComparisonRow{Sources: []ComparisonSource{}}
	for _, row := range rows {
		amount, err := positionAdd(result.AmountMinor, row.AmountMinor)
		if err != nil {
			return ComparisonRow{}, ErrPositionUnresolved
		}
		result.AmountMinor = amount
		result.Sources = append(result.Sources, row.Sources...)
	}
	return result, nil
}

func comparisonSort(row *ComparisonRow) {
	if row.Sources == nil {
		row.Sources = []ComparisonSource{}
	}
	sort.SliceStable(row.Sources, func(i, j int) bool {
		a, b := row.Sources[i], row.Sources[j]
		if a.EffectiveOn != b.EffectiveOn {
			return a.EffectiveOn < b.EffectiveOn
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Currency < b.Currency
	})
}

func comparisonMigrationInstalled(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	var installed bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, id).Scan(&installed)
	return installed, err
}

// Comparison reports effective-dated management results separately from actual
// account cash movement for identical inclusive workspace-local dates and currency.
// It is not a certified income statement, tax filing or audited financial statement.
func (s *Service) Comparison(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, period, start, end, currencyFilter string) (ComparisonReport, error) {
	ctx = withReadFeatureAccess(ctx)
	report := ComparisonReport{Period: period, Start: start, End: end, Currencies: []ComparisonCurrency{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return report, err
	}
	if end == "" {
		end, err = workspaceToday(ctx, tx, workspace)
		if err != nil {
			return report, err
		}
	}
	endDate, err := time.Parse("2006-01-02", end)
	if err != nil || endDate.Format("2006-01-02") != end {
		return report, ErrInvalidInput
	}
	switch period {
	case "day":
		start = end
	case "seven":
		start = endDate.AddDate(0, 0, -6).Format("2006-01-02")
	case "fifteen":
		start = endDate.AddDate(0, 0, -14).Format("2006-01-02")
	case "month":
		start = endDate.Format("2006-01") + "-01"
	case "custom":
	default:
		return report, ErrInvalidInput
	}
	startDate, err := time.Parse("2006-01-02", start)
	if err != nil || startDate.Format("2006-01-02") != start || start > end {
		return report, ErrInvalidInput
	}
	report.Start, report.End = start, end
	currencyFilter = strings.ToUpper(strings.TrimSpace(currencyFilter))
	currencies, err := s.comparisonInTx(ctx, tx, actor, workspace, start, end, currencyFilter)
	if err != nil {
		switch {
		case errors.Is(err, identity.ErrForbidden):
			report.Status = "restricted"
			return report, nil
		case errors.Is(err, ErrPositionUnresolved), errors.Is(err, ErrConflict):
			report.Status = "unresolved"
			return report, nil
		default:
			return report, err
		}
	}
	report.Status = "available"
	report.Currency = currencyFilter
	report.Currencies = currencies
	if err = tx.Commit(); err != nil {
		return report, err
	}
	return report, nil
}

func (s *Service) comparisonInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, start, end, filter string) ([]ComparisonCurrency, error) {
	// Position validation proves read access to every account, obligation, card,
	// debt and consumption source, including related-record and provider evidence.
	if _, err := s.reportInTx(ctx, tx, actor, workspace, end); err != nil {
		return nil, err
	}
	enabled, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return nil, err
	}
	decimals := make(map[string]int, len(enabled))
	for _, item := range enabled {
		decimals[item.Code] = item.Decimals
	}
	if filter != "" {
		if _, ok := decimals[filter]; !ok {
			return nil, ErrInvalidInput
		}
	}
	groups := map[string]*ComparisonCurrency{}
	group := func(code string) (*ComparisonCurrency, error) {
		if g, ok := groups[code]; ok {
			return g, nil
		}
		d, ok := decimals[code]
		if !ok {
			return nil, ErrPositionUnresolved
		}
		g := newComparisonCurrency(code, d)
		groups[code] = &g
		return &g, nil
	}
	addExpense := func(code, classification string, source ComparisonSource) error {
		g, err := group(code)
		if err != nil {
			return err
		}
		// Legacy supplier bills predate explicit classification; report them as
		// variable until classified rather than dropping recognized expense.
		if classification == "" {
			classification = "variable"
		}
		source.Classification = classification
		switch classification {
		case "fixed":
			return comparisonAdd(&g.Recognized.FixedExpenses, source)
		case "variable":
			return comparisonAdd(&g.Recognized.VariableExpenses, source)
		default:
			return ErrPositionUnresolved
		}
	}

	// Inventory purchase bills are assets until a sale cost or non-sale
	// consumption recognizes cost; never recognize the purchase as supplier expense.
	purchasePayables := map[int64]bool{}
	purchasesInstalled, err := comparisonMigrationInstalled(ctx, tx, "7d15de45-0427-4449-8000-000000000461")
	if err != nil {
		return nil, err
	}
	if purchasesInstalled {
		rows, err := tx.QueryContext(ctx, `SELECT payable_id FROM inventory_purchases WHERE workspace_id=$1 AND payable_id IS NOT NULL`, workspace)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			purchasePayables[id] = true
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err = rows.Close(); err != nil {
			return nil, err
		}
	}

	var unresolvedRevision bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND revision>1 AND correction_on IS NULL)`, workspace).Scan(&unresolvedRevision); err != nil {
		return nil, err
	}
	if unresolvedRevision {
		return nil, ErrPositionUnresolved
	}

	// Supplier bills: use the latest effective-dated revision visible at the
	// inclusive period end; a later correction restates only later cutoffs.
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.classification,p.document_number,v.amount_minor,v.currency,v.effective_on,v.canceled,COALESCE(s.name,'')
		FROM finance_payables p
		JOIN finance_payable_revisions v ON v.workspace_id=p.workspace_id AND v.payable_id=p.id
		LEFT JOIN suppliers s ON s.workspace_id=p.workspace_id AND s.id=p.supplier_id
		WHERE p.workspace_id=$1 AND v.revision=(SELECT x.revision FROM finance_payable_revisions x WHERE x.workspace_id=p.workspace_id AND x.payable_id=p.id AND (x.revision=1 OR x.correction_on<=$2) ORDER BY CASE WHEN x.revision=1 THEN '' ELSE x.correction_on END DESC,x.revision DESC LIMIT 1)
		ORDER BY p.id`, workspace, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, amount int64
		var classification, document, code, effective string
		var canceled bool
		var name string
		if err = rows.Scan(&id, &classification, &document, &amount, &code, &effective, &canceled, &name); err != nil {
			rows.Close()
			return nil, err
		}
		if canceled || purchasePayables[id] || effective < start || effective > end {
			continue
		}
		if amount <= 0 {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		if classification == "" {
			classification = "variable"
		} else if classification != "fixed" && classification != "variable" {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		if err = addExpense(code, classification, ComparisonSource{ID: strconv.FormatInt(id, 10), Kind: "supplier_bill", Name: name, EffectiveOn: effective, AmountMinor: amount, Currency: code, Classification: classification, DocumentNumber: document}); err != nil {
			rows.Close()
			return nil, err
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}

	// Applied supplier credits reduce recognized supplier expense on their
	// effective date; compensating credit corrections restore it on theirs.
	rows, err = tx.QueryContext(ctx, `SELECT c.id,c.payable_id,c.reference,c.amount_minor,c.currency,c.effective_on,c.correction_of,COALESCE(s.name,''),p.classification,
		EXISTS(SELECT 1 FROM finance_payable_credits x WHERE x.workspace_id=c.workspace_id AND x.correction_of=c.id)
		FROM finance_payable_credits c
		JOIN finance_payables p ON p.workspace_id=c.workspace_id AND p.id=c.payable_id
		LEFT JOIN suppliers s ON s.workspace_id=c.workspace_id AND s.id=c.supplier_id
		WHERE c.workspace_id=$1 AND c.status='applied' AND c.effective_on>=$2 AND c.effective_on<=$3
		ORDER BY c.effective_on,c.id`, workspace, start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, payableID, amount int64
		var reference, code, effective, name, classification string
		var correction sql.NullInt64
		var corrected bool
		if err = rows.Scan(&id, &payableID, &reference, &amount, &code, &effective, &correction, &name, &classification, &corrected); err != nil {
			rows.Close()
			return nil, err
		}
		if purchasePayables[payableID] {
			continue
		}
		if amount <= 0 {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		signed := -amount
		kind := "supplier_credit"
		if correction.Valid {
			signed = amount
			kind = "supplier_credit_correction"
		}
		if err = addExpense(code, classification, ComparisonSource{ID: strconv.FormatInt(id, 10), Kind: kind, Name: name, EffectiveOn: effective, AmountMinor: signed, Currency: code, Classification: classification, Reference: reference, Corrected: correction.Valid || corrected, ParentID: strconv.FormatInt(payableID, 10)}); err != nil {
			rows.Close()
			return nil, err
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}

	// Applied card-purchase credits reduce recognized expense without moving bank cash.
	rows, err = tx.QueryContext(ctx, `SELECT c.id,c.payable_id,c.reference,c.amount_minor,c.currency,c.effective_on,COALESCE(s.name,''),p.classification
		FROM finance_card_payable_credits c
		JOIN finance_payables p ON p.workspace_id=c.workspace_id AND p.id=c.payable_id
		LEFT JOIN suppliers s ON s.workspace_id=c.workspace_id AND s.id=c.supplier_id
		WHERE c.workspace_id=$1 AND c.status='applied' AND c.effective_on>=$2 AND c.effective_on<=$3
		ORDER BY c.effective_on,c.id`, workspace, start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, payableID, amount int64
		var reference, code, effective, name, classification string
		if err = rows.Scan(&id, &payableID, &reference, &amount, &code, &effective, &name, &classification); err != nil {
			rows.Close()
			return nil, err
		}
		if purchasePayables[payableID] {
			continue
		}
		if amount <= 0 {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		if err = addExpense(code, classification, ComparisonSource{ID: strconv.FormatInt(id, 10), Kind: "card_purchase_credit", Name: name, EffectiveOn: effective, AmountMinor: -amount, Currency: code, Classification: classification, Reference: reference, ParentID: strconv.FormatInt(payableID, 10)}); err != nil {
			rows.Close()
			return nil, err
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}

	// Actual card interest and fees are recognized on their effective dates.
	rows, err = tx.QueryContext(ctx, `SELECT a.id,a.card_id,c.name,c.currency,a.amount_minor,a.effective_on,a.adjustment_type,a.classification,COALESCE(ec.name,''),a.reason
		FROM finance_card_statement_adjustments a
		JOIN finance_cards c ON c.workspace_id=a.workspace_id AND c.id=a.card_id
		LEFT JOIN transactions_expense_categories ec ON ec.workspace_id=a.workspace_id AND ec.id=a.category_id
		WHERE a.workspace_id=$1 AND a.adjustment_type IN ('interest','fee') AND a.effective_on>=$2 AND a.effective_on<=$3
		ORDER BY a.effective_on,a.id`, workspace, start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, cardID, amount int64
		var cardName, code, effective, adjustment, classification, categoryName, reason string
		if err = rows.Scan(&id, &cardID, &cardName, &code, &amount, &effective, &adjustment, &classification, &categoryName, &reason); err != nil {
			rows.Close()
			return nil, err
		}
		if amount <= 0 || categoryName == "" {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		if err = addExpense(code, classification, ComparisonSource{ID: strconv.FormatInt(id, 10), Kind: "card_" + adjustment, Name: cardName + " · " + categoryName, EffectiveOn: effective, AmountMinor: amount, Currency: code, Classification: classification, Reference: reason, ParentID: strconv.FormatInt(cardID, 10)}); err != nil {
			rows.Close()
			return nil, err
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}

	// Actual provider settlement fees are recognized on the settlement effective date.
	rows, err = tx.QueryContext(ctx, `SELECT l.id,l.settlement_id,l.amount_minor,l.classification,l.reference,s.settled_on,s.currency,COALESCE(ec.name,'')
		FROM finance_provider_settlement_lines l
		JOIN finance_provider_settlements s ON s.workspace_id=l.workspace_id AND s.id=l.settlement_id
		LEFT JOIN transactions_expense_categories ec ON ec.workspace_id=l.workspace_id AND ec.id=l.category_id
		WHERE l.workspace_id=$1 AND l.kind='fee' AND s.settled_on>=$2 AND s.settled_on<=$3
		ORDER BY s.settled_on,l.id`, workspace, start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, settlementID, amount int64
		var classification, reference, effective, code, categoryName string
		if err = rows.Scan(&id, &settlementID, &amount, &classification, &reference, &effective, &code, &categoryName); err != nil {
			rows.Close()
			return nil, err
		}
		if amount <= 0 || categoryName == "" {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		if err = addExpense(code, classification, ComparisonSource{ID: strconv.FormatInt(id, 10), Kind: "provider_fee", Name: categoryName, EffectiveOn: effective, AmountMinor: amount, Currency: code, Classification: classification, Reference: reference, ParentID: strconv.FormatInt(settlementID, 10)}); err != nil {
			rows.Close()
			return nil, err
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}

	// Non-sale inventory consumption recognizes FIFO cost on its effective date.
	consumptionsInstalled, err := comparisonMigrationInstalled(ctx, tx, "7d15de45-0427-4449-8000-000000000477")
	if err != nil {
		return nil, err
	}
	if consumptionsInstalled {
		rows, err = tx.QueryContext(ctx, `SELECT c.id,c.entry_id,c.movement_id,c.quantity,c.category_id,c.correction_of,c.effective_on,e.name,c.classification,c.reason
			FROM inventory_consumptions c
			JOIN catalog_entries e ON e.workspace_id=c.workspace_id AND e.id=c.entry_id
			WHERE c.workspace_id=$1 AND c.effective_on>=$2 AND c.effective_on<=$3
			ORDER BY c.effective_on,c.id`, workspace, start, end)
		if err != nil {
			return nil, err
		}
		var records []positionConsumption
		var reasons []string
		for rows.Next() {
			var record positionConsumption
			var reason string
			if err = rows.Scan(&record.id, &record.entry, &record.movement, &record.quantity, &record.category, &record.correction, &record.date, &record.name, &record.classification, &reason); err != nil {
				rows.Close()
				return nil, err
			}
			records = append(records, record)
			reasons = append(reasons, reason)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err = rows.Close(); err != nil {
			return nil, err
		}
		for index, record := range records {
			amounts, err := consumptionPositionAmounts(ctx, tx, workspace, record)
			if err != nil {
				return nil, err
			}
			entryID := platformid.EncodeKey(platformid.TypeCatalogEntry, record.entry)
			if entryID == "" {
				return nil, ErrPositionUnresolved
			}
			for code, amount := range amounts {
				if amount <= 0 {
					return nil, ErrPositionUnresolved
				}
				signed := amount
				kind := "inventory_consumption"
				if record.correction.Valid {
					signed = -amount
					kind = "inventory_consumption_correction"
				}
				if err = addExpense(code, record.classification, ComparisonSource{ID: strconv.FormatInt(record.id, 10), Kind: kind, Name: record.name, EffectiveOn: record.date, AmountMinor: signed, Currency: code, Classification: record.classification, Reference: reasons[index], Corrected: record.correction.Valid, EntryID: entryID}); err != nil {
					return nil, err
				}
			}
		}
	}

	// Inventory sales recognize revenue and FIFO cost at sale date; a compensating
	// sale correction reverses both on its own effective date.
	salesInstalled, err := comparisonMigrationInstalled(ctx, tx, "7d15de45-0427-4449-8000-000000000450")
	if err != nil {
		return nil, err
	}
	saleCostsInstalled, err := comparisonMigrationInstalled(ctx, tx, "7d15de45-0427-4449-8000-000000000462")
	if err != nil {
		return nil, err
	}
	if salesInstalled {
		var hasSales bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_sales WHERE workspace_id=$1)`, workspace).Scan(&hasSales); err != nil {
			return nil, err
		}
		if hasSales {
			if err = s.comparisonSalesAccess(ctx, tx, actor, workspace); err != nil {
				return nil, err
			}
			if !saleCostsInstalled {
				return nil, ErrPositionUnresolved
			}
			rows, err = tx.QueryContext(ctx, `SELECT s.id,s.entry_id,e.name,s.correction_of,s.quantity,s.agreed_price_minor,s.currency,s.effective_on,s.reason,s.support_reference
				FROM inventory_sales s
				JOIN catalog_entries e ON e.workspace_id=s.workspace_id AND e.id=s.entry_id
				WHERE s.workspace_id=$1 AND s.effective_on>=$2 AND s.effective_on<=$3
				ORDER BY s.effective_on,s.id`, workspace, start, end)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var id, entry, quantity, agreed int64
				var name, code, effective, reason, support string
				var correction sql.NullInt64
				if err = rows.Scan(&id, &entry, &name, &correction, &quantity, &agreed, &code, &effective, &reason, &support); err != nil {
					rows.Close()
					return nil, err
				}
				if quantity <= 0 || agreed < 0 || (agreed > 0 && quantity > math.MaxInt64/agreed) {
					rows.Close()
					return nil, ErrPositionUnresolved
				}
				total := agreed * quantity
				signed := total
				kind := "inventory_sale"
				if correction.Valid {
					if total == math.MinInt64 {
						rows.Close()
						return nil, ErrPositionUnresolved
					}
					signed = -total
					kind = "inventory_sale_correction"
				}
				entryID := platformid.EncodeKey(platformid.TypeCatalogEntry, entry)
				if entryID == "" {
					rows.Close()
					return nil, ErrPositionUnresolved
				}
				g, err := group(code)
				if err != nil {
					rows.Close()
					return nil, err
				}
				if err = comparisonAdd(&g.Recognized.Sales, ComparisonSource{ID: strconv.FormatInt(id, 10), Kind: kind, Name: name, EffectiveOn: effective, AmountMinor: signed, Currency: code, Reference: support, Reason: reason, Corrected: correction.Valid, EntryID: entryID}); err != nil {
					rows.Close()
					return nil, err
				}
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			if err = rows.Close(); err != nil {
				return nil, err
			}
			rows, err = tx.QueryContext(ctx, `SELECT c.sale_id,c.currency,c.amount_minor,s.correction_of,s.effective_on,s.entry_id,e.name,s.reason
				FROM inventory_sale_costs c
				JOIN inventory_sales s ON s.workspace_id=c.workspace_id AND s.id=c.sale_id
				JOIN catalog_entries e ON e.workspace_id=s.workspace_id AND e.id=s.entry_id
				WHERE c.workspace_id=$1 AND s.effective_on>=$2 AND s.effective_on<=$3
				ORDER BY s.effective_on,c.sale_id,c.currency`, workspace, start, end)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var saleID, amount, entry int64
				var code, effective, name, reason string
				var correction sql.NullInt64
				if err = rows.Scan(&saleID, &code, &amount, &correction, &effective, &entry, &name, &reason); err != nil {
					rows.Close()
					return nil, err
				}
				if amount <= 0 {
					rows.Close()
					return nil, ErrPositionUnresolved
				}
				signed := amount
				kind := "inventory_sale_cost"
				if correction.Valid {
					signed = -amount
					kind = "inventory_sale_cost_correction"
				}
				entryID := platformid.EncodeKey(platformid.TypeCatalogEntry, entry)
				if entryID == "" {
					rows.Close()
					return nil, ErrPositionUnresolved
				}
				g, err := group(code)
				if err != nil {
					rows.Close()
					return nil, err
				}
				if err = comparisonAdd(&g.Recognized.OtherCosts, ComparisonSource{ID: strconv.FormatInt(saleID, 10), Kind: kind, Name: name, EffectiveOn: effective, AmountMinor: signed, Currency: code, Reference: reason, Corrected: correction.Valid, EntryID: entryID}); err != nil {
					rows.Close()
					return nil, err
				}
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			if err = rows.Close(); err != nil {
				return nil, err
			}
		}
	}

	// Actual cash movement: signed account movements in the period, excluding
	// opening balances and internal transfers (which are not external cash flow).
	rows, err = tx.QueryContext(ctx, `SELECT m.id,m.account_id,a.name,a.currency,m.amount_minor,m.effective_on,m.source_type,m.source_id,
		COALESCE(d.support_reference,''),COALESCE(e.description,p.reason,''),COALESCE(e.id,0)
		FROM finance_account_movements m
		JOIN finance_accounts a ON a.workspace_id=m.workspace_id AND a.id=m.account_id
		LEFT JOIN finance_direct_movements d ON d.workspace_id=m.workspace_id AND CAST(d.id AS TEXT)=m.source_id AND m.source_type IN ('direct','direct_correction')
		LEFT JOIN finance_payable_payments p ON p.workspace_id=m.workspace_id AND CAST(p.id AS TEXT)=m.source_id AND m.source_type IN ('payable_payment','payable_payment_correction')
		LEFT JOIN transactions_entries e ON e.workspace_id=m.workspace_id AND e.id=COALESCE(d.transaction_id,p.transaction_id)
		WHERE m.workspace_id=$1 AND m.effective_on>=$2 AND m.effective_on<=$3 AND m.source_type NOT IN ('opening','transfer','transfer_correction')
		ORDER BY m.effective_on,m.id`, workspace, start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, accountID, amount, transactionID int64
		var accountName, code, effective, sourceType, sourceID, reference, reason string
		if err = rows.Scan(&id, &accountID, &accountName, &code, &amount, &effective, &sourceType, &sourceID, &reference, &reason, &transactionID); err != nil {
			rows.Close()
			return nil, err
		}
		if amount == 0 {
			rows.Close()
			return nil, ErrPositionUnresolved
		}
		g, err := group(code)
		if err != nil {
			rows.Close()
			return nil, err
		}
		source := ComparisonSource{ID: strconv.FormatInt(id, 10), Kind: sourceType, Name: accountName, EffectiveOn: effective, AmountMinor: amount, Currency: code, Reference: reference, Reason: reason, SourceID: sourceID, AccountID: AccountID(accountID).String(), MovementID: MovementID(id).String()}
		if transactionID > 0 {
			source.TransactionID = platformid.EncodeKey(platformid.TypeTransactionsEntry, transactionID)
		}
		if amount > 0 {
			if err = comparisonAdd(&g.CashFlow.Receipts, source); err != nil {
				rows.Close()
				return nil, err
			}
		} else {
			if err = comparisonAdd(&g.CashFlow.Payments, source); err != nil {
				rows.Close()
				return nil, err
			}
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}

	if filter != "" {
		if _, ok := groups[filter]; !ok {
			g := newComparisonCurrency(filter, decimals[filter])
			groups[filter] = &g
		}
	}
	for _, g := range groups {
		total, err := comparisonSum(g.Recognized.FixedExpenses, g.Recognized.VariableExpenses, g.Recognized.OtherCosts)
		if err != nil {
			return nil, err
		}
		g.Recognized.TotalExpenses = total
		if total.AmountMinor == math.MinInt64 {
			return nil, ErrPositionUnresolved
		}
		operatingSources := append([]ComparisonSource{}, g.Recognized.Sales.Sources...)
		for _, source := range total.Sources {
			if source.AmountMinor == math.MinInt64 {
				return nil, ErrPositionUnresolved
			}
			source.AmountMinor = -source.AmountMinor
			operatingSources = append(operatingSources, source)
		}
		operating, err := positionAdd(g.Recognized.Sales.AmountMinor, -total.AmountMinor)
		if err != nil {
			return nil, ErrPositionUnresolved
		}
		g.Recognized.OperatingResult = ComparisonRow{AmountMinor: operating, Sources: operatingSources}
		net, err := comparisonSum(g.CashFlow.Receipts, g.CashFlow.Payments)
		if err != nil {
			return nil, err
		}
		g.CashFlow.Net = net
		comparisonSort(&g.Recognized.Sales)
		comparisonSort(&g.Recognized.FixedExpenses)
		comparisonSort(&g.Recognized.VariableExpenses)
		comparisonSort(&g.Recognized.OtherCosts)
		comparisonSort(&g.Recognized.TotalExpenses)
		comparisonSort(&g.Recognized.OperatingResult)
		comparisonSort(&g.CashFlow.Receipts)
		comparisonSort(&g.CashFlow.Payments)
		comparisonSort(&g.CashFlow.Net)
	}
	codes := make([]string, 0, len(groups))
	for code, g := range groups {
		if filter != "" && code != filter {
			continue
		}
		if filter == "" && !comparisonActive(g) {
			continue
		}
		codes = append(codes, code)
	}
	sort.Strings(codes)
	out := make([]ComparisonCurrency, 0, len(codes))
	for _, code := range codes {
		out = append(out, *groups[code])
	}
	return out, nil
}

func comparisonActive(g *ComparisonCurrency) bool {
	return len(g.Recognized.Sales.Sources) > 0 || len(g.Recognized.FixedExpenses.Sources) > 0 ||
		len(g.Recognized.VariableExpenses.Sources) > 0 || len(g.Recognized.OtherCosts.Sources) > 0 ||
		len(g.CashFlow.Receipts.Sources) > 0 || len(g.CashFlow.Payments.Sources) > 0
}

func (s *Service) comparisonSalesAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	for _, feature := range []string{"catalog", "transactions", "finance", "inventory"} {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
		if err != nil {
			return err
		}
		if !available {
			return identity.ErrForbidden
		}
	}
	for _, permission := range []identity.Permission{"inventory:read", "catalog_entries:read", "prices:read", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	return nil
}
