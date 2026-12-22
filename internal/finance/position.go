package finance

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

// ErrPositionUnresolved means the historical position cannot be established safely.
var ErrPositionUnresolved = errors.New("financial position requires resolution")

type PositionSource struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Date           string `json:"date,omitempty"`
	AmountMinor    int64  `json:"amountMinor,string"`
	Direction      string `json:"direction,omitempty"`
	DocumentNumber string `json:"documentNumber,omitempty"`
	Classification string `json:"classification,omitempty"`
}

type PositionRow struct {
	AmountMinor int64            `json:"amountMinor,string"`
	Sources     []PositionSource `json:"sources"`
}

type PositionExpenseSource struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	SourceType       string `json:"sourceType,omitempty"`
	SettlementID     string `json:"settlementId,omitempty"`
	CatalogEntryID   string `json:"catalogEntryId,omitempty"`
	DocumentNumber   string `json:"documentNumber"`
	RegisteredMinor  int64  `json:"registeredMinor,string"`
	PaidMinor        int64  `json:"paidMinor,string"`
	OutstandingMinor int64  `json:"outstandingMinor,string"`
}

type PositionExpense struct {
	Classification   string                  `json:"classification"`
	RegisteredMinor  int64                   `json:"registeredMinor,string"`
	PaidMinor        int64                   `json:"paidMinor,string"`
	OutstandingMinor int64                   `json:"outstandingMinor,string"`
	Sources          []PositionExpenseSource `json:"sources"`
}

type PositionCardExpense struct {
	ID             string `json:"id"`
	CardID         string `json:"cardId"`
	CardName       string `json:"cardName"`
	CategoryID     string `json:"categoryId"`
	CategoryName   string `json:"categoryName"`
	Classification string `json:"classification"`
	AdjustmentType string `json:"adjustmentType"`
	EffectiveOn    string `json:"effectiveOn"`
	AmountMinor    int64  `json:"amountMinor,string"`
}

type PositionCurrency struct {
	Currency     string                `json:"currency"`
	Decimals     int                   `json:"decimals"`
	Accounts     PositionRow           `json:"accounts"`
	Receivables  PositionRow           `json:"receivables"`
	Payables     PositionRow           `json:"payables"`
	Cards        PositionRow           `json:"cards"`
	Debts        PositionRow           `json:"debts"`
	Expenses     []PositionExpense     `json:"expenses"`
	CardExpenses []PositionCardExpense `json:"cardExpenses"`
}

type PositionReport struct {
	AsOf       string             `json:"asOf"`
	Currencies []PositionCurrency `json:"currencies"`
}

func positionAdd(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, ErrPositionUnresolved
	}
	return a + b, nil
}

// Report returns no partial report when any necessary source is inaccessible or ambiguous.
// Debt amounts are positive for money owed to the workspace and negative for money it owes.
func (s *Service) Report(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, asOf string) (PositionReport, error) {
	ctx = withReadFeatureAccess(ctx)
	var report PositionReport
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	report, err = s.reportInTx(ctx, tx, actor, workspace, asOf)
	if err != nil {
		return PositionReport{}, err
	}
	if err = tx.Commit(); err != nil {
		return PositionReport{}, err
	}
	return report, nil
}

func (s *Service) reportInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, asOf string) (PositionReport, error) {
	var report PositionReport
	var err error
	if err = s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return report, err
	}
	asOf, err = receivableAsOf(ctx, tx, workspace, asOf)
	if err != nil {
		return report, err
	}
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return report, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
		return report, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return report, err
	}
	var hidden bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receivables r WHERE r.workspace_id=$1 AND NOT (`+receivableVisible+`))`, scope...).Scan(&hidden); err != nil {
		return report, err
	}
	if hidden {
		return report, identity.ErrForbidden
	}
	if err = s.receivableAccountSources(ctx, tx, actor, workspace, 0); err != nil {
		return report, err
	}
	all, own, err := s.receivableTransactionScope(ctx, tx, actor, workspace)
	if err != nil {
		return report, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receipt_allocations a LEFT JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id LEFT JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id WHERE a.workspace_id=$1 AND (e.id IS NULL OR NOT ($2 OR ($3 AND e.created_by=$4)))) OR EXISTS(SELECT 1 FROM finance_provider_collections c WHERE c.workspace_id=$1 AND NOT ($2 OR ($3 AND c.created_by=$4))) OR EXISTS(SELECT 1 FROM finance_provider_refunds f WHERE f.workspace_id=$1 AND NOT ($2 OR ($3 AND f.created_by=$4)))`, workspace, all, own, actor.UserID).Scan(&hidden); err != nil {
		return report, err
	}
	if hidden {
		return report, identity.ErrForbidden
	}
	heldRows, err := tx.QueryContext(ctx, `SELECT DISTINCT receivable_id FROM finance_provider_collections WHERE workspace_id=$1`, workspace)
	if err != nil {
		return report, err
	}
	var heldIDs []ReceivableID
	for heldRows.Next() {
		var id ReceivableID
		if err = heldRows.Scan(&id); err != nil {
			heldRows.Close()
			return report, err
		}
		heldIDs = append(heldIDs, id)
	}
	if err = heldRows.Err(); err != nil {
		heldRows.Close()
		return report, err
	}
	if err = heldRows.Close(); err != nil {
		return report, err
	}
	for _, id := range heldIDs {
		if err = requireStripeCollectionEvidence(ctx, tx, workspace, id); err != nil {
			return report, err
		}
	}
	authRows, err := tx.QueryContext(ctx, `SELECT id FROM finance_payables WHERE workspace_id=$1 ORDER BY id`, workspace)
	if err != nil {
		return report, err
	}
	var payableIDs []int64
	for authRows.Next() {
		var id int64
		if err = authRows.Scan(&id); err != nil {
			authRows.Close()
			return report, err
		}
		payableIDs = append(payableIDs, id)
	}
	if err = authRows.Err(); err != nil {
		authRows.Close()
		return report, err
	}
	if err = authRows.Close(); err != nil {
		return report, err
	}
	for _, id := range payableIDs {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
			return report, err
		}
	}
	var purchasesInstalled bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "7d15de45-0427-4449-8000-000000000461").Scan(&purchasesInstalled); err != nil {
		return report, err
	}
	purchasePayables := map[int64]bool{}
	if purchasesInstalled {
		authRows, err = tx.QueryContext(ctx, `SELECT payable_id FROM inventory_purchases WHERE workspace_id=$1 AND payable_id IS NOT NULL`, workspace)
		if err != nil {
			return report, err
		}
		for authRows.Next() {
			var id int64
			if err = authRows.Scan(&id); err != nil {
				authRows.Close()
				return report, err
			}
			purchasePayables[id] = true
		}
		if err = authRows.Err(); err != nil {
			authRows.Close()
			return report, err
		}
		if err = authRows.Close(); err != nil {
			return report, err
		}
	}
	authRows, err = tx.QueryContext(ctx, `SELECT `+debtFields+` FROM finance_debts d WHERE d.workspace_id=$1 ORDER BY d.id`, workspace)
	if err != nil {
		return report, err
	}
	var debts []Debt
	for authRows.Next() {
		d, e := scanDebt(authRows)
		if e != nil {
			authRows.Close()
			return report, e
		}
		debts = append(debts, d)
	}
	if err = authRows.Err(); err != nil {
		authRows.Close()
		return report, err
	}
	if err = authRows.Close(); err != nil {
		return report, err
	}
	for _, d := range debts {
		visible, e := s.debtVisible(ctx, tx, actor, workspace, d)
		if e != nil {
			return report, e
		}
		if !visible {
			return report, identity.ErrForbidden
		}
		if err = s.requireDebtMovements(ctx, tx, actor, workspace, d.ID); err != nil {
			return report, err
		}
	}
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receivable_revisions WHERE workspace_id=$1 AND revision>1 AND (correction_on IS NULL OR correction_on='')) OR EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND revision>1 AND (correction_on IS NULL OR correction_on=''))`, workspace).Scan(&hidden); err != nil {
		return report, err
	}
	if hidden {
		return report, ErrPositionUnresolved
	}
	if err = tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM finance_receivables r WHERE r.workspace_id=$1 AND NOT EXISTS(SELECT 1 FROM finance_receivable_revisions v WHERE v.workspace_id=r.workspace_id AND v.receivable_id=r.id AND v.revision=1))
		OR EXISTS(SELECT 1 FROM finance_payables p WHERE p.workspace_id=$1 AND NOT EXISTS(SELECT 1 FROM finance_payable_revisions v WHERE v.workspace_id=p.workspace_id AND v.payable_id=p.id AND v.revision=1))
		OR EXISTS(SELECT 1 FROM finance_receipt_allocations a WHERE a.workspace_id=$1 AND NOT EXISTS(SELECT 1 FROM finance_direct_movements d JOIN finance_account_movements m ON m.workspace_id=d.workspace_id AND m.id=d.movement_id WHERE d.workspace_id=a.workspace_id AND d.id=a.direct_id))
		OR EXISTS(SELECT 1 FROM finance_payable_payments p WHERE p.workspace_id=$1 AND NOT EXISTS(SELECT 1 FROM finance_account_movements m WHERE m.workspace_id=p.workspace_id AND m.id=p.movement_id))
		OR EXISTS(SELECT 1 FROM finance_debt_repayment_reversals x JOIN finance_debt_repayments r ON r.workspace_id=x.workspace_id AND r.id=x.repayment_id WHERE x.workspace_id=$1 AND NOT EXISTS(SELECT 1 FROM finance_principal_movements c JOIN finance_principal_movements o ON o.workspace_id=c.workspace_id AND o.id=c.correction_of WHERE c.workspace_id=x.workspace_id AND c.movement_id=x.correction_movement_id AND o.movement_id=r.movement_id AND c.effective_on=x.effective_on AND x.effective_on>=r.effective_on))`, workspace).Scan(&hidden); err != nil {
		return report, err
	}
	if hidden {
		return report, ErrPositionUnresolved
	}

	groups := map[string]*PositionCurrency{}
	add := func(code, kind string, source PositionSource) error {
		g := groups[code]
		if g == nil {
			g = &PositionCurrency{Currency: code}
			groups[code] = g
		}
		var row *PositionRow
		switch kind {
		case "account":
			row = &g.Accounts
		case "receivable":
			row = &g.Receivables
		case "payable":
			row = &g.Payables
		case "card":
			row = &g.Cards
		case "debt":
			row = &g.Debts
		}
		var err error
		row.AmountMinor, err = positionAdd(row.AmountMinor, source.AmountMinor)
		if err != nil {
			return err
		}
		row.Sources = append(row.Sources, source)
		return nil
	}
	// Only individually authorized and verified movements are read; never sum unchecked SQL rows.
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.currency,a.name,m.amount_minor FROM finance_accounts a JOIN finance_account_movements m ON m.workspace_id=a.workspace_id AND m.account_id=a.id WHERE a.workspace_id=$1 AND a.opening_on<=$2 AND m.effective_on<=$2 ORDER BY a.id,m.id`, workspace, asOf)
	if err != nil {
		return report, err
	}
	type account struct {
		id     int64
		code   string
		name   string
		amount int64
	}
	var accounts []account
	for rows.Next() {
		var id, amount int64
		var code, name string
		if err = rows.Scan(&id, &code, &name, &amount); err != nil {
			rows.Close()
			return report, err
		}
		if len(accounts) == 0 || accounts[len(accounts)-1].id != id {
			accounts = append(accounts, account{id: id, code: code, name: name})
		}
		a := &accounts[len(accounts)-1]
		a.amount, err = positionAdd(a.amount, amount)
		if err != nil {
			rows.Close()
			return report, err
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return report, err
	}
	if err = rows.Close(); err != nil {
		return report, err
	}
	for _, a := range accounts {
		if err = add(a.code, "account", PositionSource{ID: AccountID(a.id).String(), Name: a.name, AmountMinor: a.amount}); err != nil {
			return PositionReport{}, err
		}
	}

	rows, err = tx.QueryContext(ctx, `SELECT id,name,currency,opening_on,opening_amount_minor FROM finance_cards WHERE workspace_id=$1 AND opening_on<=$2 ORDER BY id`, workspace, asOf)
	if err != nil {
		return report, err
	}
	type positionCard struct {
		id, amount           int64
		name, currency, date string
	}
	var cards []positionCard
	for rows.Next() {
		var card positionCard
		if err = rows.Scan(&card.id, &card.name, &card.currency, &card.date, &card.amount); err != nil {
			rows.Close()
			return report, err
		}
		cards = append(cards, card)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return report, err
	}
	if err = rows.Close(); err != nil {
		return report, err
	}
	for _, card := range cards {
		if err = s.cardPurchaseReadAccess(ctx, tx, actor, workspace, card.id); err != nil {
			return report, err
		}
		if err = s.cardLiabilityRelatedAccess(ctx, tx, actor, workspace, card.id); err != nil {
			return report, err
		}
		rows, err = tx.QueryContext(ctx, `SELECT a.id,a.category_id,c.name,a.classification,a.adjustment_type,a.effective_on,a.amount_minor FROM finance_card_statement_adjustments a JOIN transactions_expense_categories c ON c.workspace_id=a.workspace_id AND c.id=a.category_id WHERE a.workspace_id=$1 AND a.card_id=$2 AND a.effective_on<=$3 AND a.adjustment_type IN ('interest','fee') ORDER BY a.effective_on,a.id`, workspace, card.id, asOf)
		if err != nil {
			return report, err
		}
		var cardExpenses []PositionCardExpense
		for rows.Next() {
			var item PositionCardExpense
			var id, categoryID int64
			if err = rows.Scan(&id, &categoryID, &item.CategoryName, &item.Classification, &item.AdjustmentType, &item.EffectiveOn, &item.AmountMinor); err != nil {
				rows.Close()
				return report, err
			}
			item.ID = strconv.FormatInt(id, 10)
			item.CardID = strconv.FormatInt(card.id, 10)
			item.CardName = card.name
			item.CategoryID = transactions.CategoryID(categoryID).String()
			cardExpenses = append(cardExpenses, item)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return report, err
		}
		if err = rows.Close(); err != nil {
			return report, err
		}
		if len(cardExpenses) > 0 {
			g := groups[card.currency]
			if g == nil {
				g = &PositionCurrency{Currency: card.currency}
				groups[card.currency] = g
			}
			g.CardExpenses = append(g.CardExpenses, cardExpenses...)
		}
		rows, err = tx.QueryContext(ctx, `SELECT amount FROM (SELECT amount_minor AS amount FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT amount_minor FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3) events`, workspace, card.id, asOf)
		if err != nil {
			return report, err
		}
		for rows.Next() {
			var amount int64
			if err = rows.Scan(&amount); err != nil {
				rows.Close()
				return report, err
			}
			card.amount, err = positionAdd(card.amount, amount)
			if err != nil {
				rows.Close()
				return report, err
			}
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return report, err
		}
		if err = rows.Close(); err != nil {
			return report, err
		}
		if card.amount < 0 {
			return report, ErrPositionUnresolved
		}
		if err = add(card.currency, "card", PositionSource{ID: strconv.FormatInt(card.id, 10), Name: card.name, Date: card.date, AmountMinor: card.amount}); err != nil {
			return report, err
		}
	}

	for _, q := range []struct{ kind, query string }{
		{"receivable", `SELECT r.id,v.currency,v.amount_minor,v.issue_on,v.canceled,'','',(SELECT c.display_name FROM clients c WHERE c.workspace_id=r.workspace_id AND c.id=r.client_id) FROM finance_receivables r JOIN finance_receivable_revisions v ON v.workspace_id=r.workspace_id AND v.receivable_id=r.id AND v.revision=(SELECT x.revision FROM finance_receivable_revisions x WHERE x.workspace_id=r.workspace_id AND x.receivable_id=r.id AND (x.revision=1 OR x.correction_on<=$2) ORDER BY CASE WHEN x.revision=1 THEN '' ELSE x.correction_on END DESC,x.revision DESC LIMIT 1) WHERE r.workspace_id=$1 ORDER BY r.id`},
		{"payable", `SELECT p.id,v.currency,v.amount_minor,v.effective_on,v.canceled,p.document_number,p.classification,(SELECT s.name FROM suppliers s WHERE s.workspace_id=p.workspace_id AND s.id=p.supplier_id) FROM finance_payables p JOIN finance_payable_revisions v ON v.workspace_id=p.workspace_id AND v.payable_id=p.id AND v.revision=(SELECT x.revision FROM finance_payable_revisions x WHERE x.workspace_id=p.workspace_id AND x.payable_id=p.id AND (x.revision=1 OR x.correction_on<=$2) ORDER BY CASE WHEN x.revision=1 THEN '' ELSE x.correction_on END DESC,x.revision DESC LIMIT 1) WHERE p.workspace_id=$1 ORDER BY p.id`},
	} {
		rows, err = tx.QueryContext(ctx, q.query, workspace, asOf)
		if err != nil {
			return PositionReport{}, err
		}
		type obligation struct {
			id, amount                     int64
			code, date, name               string
			canceled                       bool
			documentNumber, classification string
		}
		var obligations []obligation
		for rows.Next() {
			var o obligation
			if err = rows.Scan(&o.id, &o.code, &o.amount, &o.date, &o.canceled, &o.documentNumber, &o.classification, &o.name); err != nil {
				rows.Close()
				return PositionReport{}, err
			}
			obligations = append(obligations, o)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return PositionReport{}, err
		}
		if err = rows.Close(); err != nil {
			return PositionReport{}, err
		}
		for _, o := range obligations {
			if o.date > asOf || o.canceled {
				continue
			}
			registered := o.amount
			query := `SELECT amount_minor,FALSE FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2 AND effective_on<=$3 UNION ALL SELECT amount_minor,FALSE FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2 AND collected_on<=$3 UNION ALL SELECT -f.amount_minor,FALSE FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2 AND f.effective_on<=$3`
			if q.kind == "payable" {
				query = `SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END,FALSE FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2 AND effective_on<=$3 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END,TRUE FROM finance_payable_credits WHERE workspace_id=$1 AND payable_id=$2 AND status='applied' AND effective_on<=$3 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END,FALSE FROM finance_card_payable_purchases WHERE workspace_id=$1 AND payable_id=$2 AND effective_on<=$3`
			}
			rows, err = tx.QueryContext(ctx, query, workspace, o.id, asOf)
			if err != nil {
				return PositionReport{}, err
			}
			for rows.Next() {
				var n int64
				var credit bool
				if err = rows.Scan(&n, &credit); err != nil {
					rows.Close()
					return PositionReport{}, err
				}
				if n == math.MinInt64 {
					rows.Close()
					return PositionReport{}, ErrPositionUnresolved
				}
				if credit {
					registered, err = positionAdd(registered, -n)
					if err != nil {
						rows.Close()
						return PositionReport{}, err
					}
				}
				o.amount, err = positionAdd(o.amount, -n)
				if err != nil {
					rows.Close()
					return PositionReport{}, err
				}
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return PositionReport{}, err
			}
			if err = rows.Close(); err != nil {
				return PositionReport{}, err
			}
			if o.amount < 0 {
				return PositionReport{}, ErrPositionUnresolved
			}
			if q.kind == "payable" && !purchasePayables[o.id] && (o.classification == "fixed" || o.classification == "variable") {
				var cardCredits int64
				if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(c.amount_minor),0) FROM finance_card_payable_credits c JOIN finance_card_payable_purchases p ON p.workspace_id=c.workspace_id AND p.id=c.purchase_id WHERE c.workspace_id=$1 AND p.payable_id=$2 AND c.status='applied' AND c.effective_on<=$3`, workspace, o.id, asOf).Scan(&cardCredits); err != nil {
					return PositionReport{}, err
				}
				registered, err = positionAdd(registered, -cardCredits)
				if err != nil {
					return PositionReport{}, err
				}
				if registered < 0 || o.amount > registered {
					return PositionReport{}, ErrPositionUnresolved
				}
				g := groups[o.code]
				if g == nil {
					g = &PositionCurrency{Currency: o.code}
					groups[o.code] = g
				}
				index := -1
				for i := range g.Expenses {
					if g.Expenses[i].Classification == o.classification {
						index = i
						break
					}
				}
				if index == -1 {
					g.Expenses = append(g.Expenses, PositionExpense{Classification: o.classification, Sources: []PositionExpenseSource{}})
					index = len(g.Expenses) - 1
				}
				expense := &g.Expenses[index]
				paid := registered - o.amount
				if expense.RegisteredMinor, err = positionAdd(expense.RegisteredMinor, registered); err != nil {
					return PositionReport{}, err
				}
				if expense.PaidMinor, err = positionAdd(expense.PaidMinor, paid); err != nil {
					return PositionReport{}, err
				}
				if expense.OutstandingMinor, err = positionAdd(expense.OutstandingMinor, o.amount); err != nil {
					return PositionReport{}, err
				}
				expense.Sources = append(expense.Sources, PositionExpenseSource{ID: strconv.FormatInt(o.id, 10), Name: o.name, DocumentNumber: o.documentNumber, RegisteredMinor: registered, PaidMinor: paid, OutstandingMinor: o.amount})
			}
			if o.amount > 0 {
				if err = add(o.code, q.kind, PositionSource{ID: strconv.FormatInt(o.id, 10), Name: o.name, Date: o.date, AmountMinor: o.amount, DocumentNumber: o.documentNumber, Classification: o.classification}); err != nil {
					return PositionReport{}, err
				}
			}
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT s.id,l.id,s.currency,l.amount_minor,l.classification,s.reference FROM finance_provider_settlements s JOIN finance_provider_settlement_lines l ON l.workspace_id=s.workspace_id AND l.settlement_id=s.id WHERE s.workspace_id=$1 AND s.settled_on<=$2 AND l.kind='fee' ORDER BY s.id,l.id`, workspace, asOf)
	if err != nil {
		return PositionReport{}, err
	}
	for rows.Next() {
		var settlementID, lineID, amount int64
		var code, classification, reference string
		if err = rows.Scan(&settlementID, &lineID, &code, &amount, &classification, &reference); err != nil {
			rows.Close()
			return PositionReport{}, err
		}
		g := groups[code]
		if g == nil {
			g = &PositionCurrency{Currency: code}
			groups[code] = g
		}
		index := -1
		for i := range g.Expenses {
			if g.Expenses[i].Classification == classification {
				index = i
				break
			}
		}
		if index == -1 {
			g.Expenses = append(g.Expenses, PositionExpense{Classification: classification, Sources: []PositionExpenseSource{}})
			index = len(g.Expenses) - 1
		}
		expense := &g.Expenses[index]
		if expense.RegisteredMinor, err = positionAdd(expense.RegisteredMinor, amount); err != nil {
			rows.Close()
			return PositionReport{}, err
		}
		if expense.PaidMinor, err = positionAdd(expense.PaidMinor, amount); err != nil {
			rows.Close()
			return PositionReport{}, err
		}
		expense.Sources = append(expense.Sources, PositionExpenseSource{ID: strconv.FormatInt(lineID, 10), Name: reference, SourceType: "provider_settlement", SettlementID: strconv.FormatInt(settlementID, 10), DocumentNumber: reference, RegisteredMinor: amount, PaidMinor: amount})
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return PositionReport{}, err
	}
	if err = rows.Close(); err != nil {
		return PositionReport{}, err
	}
	if err = s.addInventoryConsumptionExpenses(ctx, tx, actor, workspace, asOf, groups); err != nil {
		return PositionReport{}, err
	}
	for _, d := range debts {
		if d.StartOn > asOf {
			continue
		}
		rows, err = tx.QueryContext(ctx, `SELECT r.amount_minor FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 AND r.effective_on<=$3 AND NOT EXISTS(SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id AND x.effective_on<=$3) ORDER BY r.id`, workspace, d.ID, asOf)
		if err != nil {
			return PositionReport{}, err
		}
		amount := d.PrincipalMinor
		for rows.Next() {
			var n int64
			if err = rows.Scan(&n); err != nil {
				rows.Close()
				return PositionReport{}, err
			}
			amount, err = positionAdd(amount, -n)
			if err != nil {
				rows.Close()
				return PositionReport{}, err
			}
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return PositionReport{}, err
		}
		if err = rows.Close(); err != nil {
			return PositionReport{}, err
		}
		if amount < 0 {
			return PositionReport{}, ErrPositionUnresolved
		}
		if amount == 0 {
			continue
		}
		if d.Direction == "owe" {
			amount = -amount
		}
		if err = debtCounterpartyName(ctx, tx, workspace, &d); err != nil {
			return PositionReport{}, err
		}
		if err = add(d.Currency, "debt", PositionSource{ID: strconv.FormatInt(d.ID, 10), Name: d.CounterpartyName, Date: d.StartOn, AmountMinor: amount, Direction: d.Direction}); err != nil {
			return PositionReport{}, err
		}
	}
	currencies, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return PositionReport{}, err
	}
	precision := make(map[string]int, len(currencies))
	for _, c := range currencies {
		precision[c.Code] = c.Decimals
	}
	report.AsOf = asOf
	for _, g := range groups {
		decimals, ok := precision[g.Currency]
		if !ok {
			return PositionReport{}, ErrPositionUnresolved
		}
		g.Decimals = decimals
		if g.Expenses == nil {
			g.Expenses = []PositionExpense{}
		}
		sort.Slice(g.Expenses, func(i, j int) bool { return g.Expenses[i].Classification < g.Expenses[j].Classification })
		report.Currencies = append(report.Currencies, *g)
	}
	sort.Slice(report.Currencies, func(i, j int) bool { return report.Currencies[i].Currency < report.Currencies[j].Currency })
	return report, nil
}
