package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/reporting"
)

// Report kinds exported by the finance report views.
const (
	ReportPayments            = "payments"
	ReportExpenses            = "expenses"
	ReportUpcomingObligations = "upcoming-obligations"
	ReportSupplierBills       = "supplier-bills"
	ReportLedgerMovements     = "ledger-movements"
	ReportCashClosing         = "cash-closing"
	ReportCurrentInventory    = "current-inventory"
)

// ReportRequest carries the applicable inclusive filters and ordering for a report.
type ReportRequest struct {
	From, To           string
	AccountID          AccountID
	Cutoff             string
	Period, Start, End string
	Support            string
	Order              string
}

type reportRow []string

func reportDate(value string) bool {
	parsed, err := time.Parse("2006-01-02", value)
	return err == nil && parsed.Format("2006-01-02") == value
}

func validateReportRange(from, to string) error {
	if from != "" && !reportDate(from) {
		return ErrInvalidInput
	}
	if to != "" && !reportDate(to) {
		return ErrInvalidInput
	}
	if from != "" && to != "" && from > to {
		return ErrInvalidInput
	}
	return nil
}

func reportRangeScope(from, to string) string {
	switch {
	case from != "" && to != "":
		return "from " + from + " to " + to
	case from != "":
		return "from " + from
	case to != "":
		return "to " + to
	default:
		return "all dates"
	}
}

func reportOrder(requested, fallback string, allowed ...string) (string, error) {
	if requested == "" {
		return fallback, nil
	}
	for _, order := range allowed {
		if requested == order {
			return requested, nil
		}
	}
	return "", ErrInvalidInput
}

func reportRole(actor identity.Principal) string {
	if actor.Role == "" {
		return "unknown"
	}
	return string(actor.Role)
}

func reportTable(kind, title string, actor identity.Principal, scope string, columns []reporting.Column, rows [][]string) (reporting.Table, error) {
	if rows == nil {
		rows = [][]string{}
	}
	table := reporting.Table{
		Report:      kind,
		Title:       title,
		Role:        reportRole(actor),
		Actor:       strconv.FormatInt(int64(actor.UserID), 10),
		Scope:       scope,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Columns:     columns,
		Rows:        rows,
	}
	if err := table.Validate(); err != nil {
		return reporting.Table{}, err
	}
	return table, nil
}

func reportCurrencies(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) (map[string]int, error) {
	items, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return nil, err
	}
	precision := make(map[string]int, len(items))
	for _, item := range items {
		precision[item.Code] = item.Decimals
	}
	return precision, nil
}

func reportDecimals(precision map[string]int, code string) (int, error) {
	decimals, ok := precision[code]
	if !ok {
		return 0, ErrPositionUnresolved
	}
	return decimals, nil
}

func reportMinor(precision map[string]int, code string, minor int64) (string, error) {
	decimals, err := reportDecimals(precision, code)
	if err != nil {
		return "", err
	}
	return reporting.MinorDecimal(minor, decimals), nil
}

func (s *Service) reportAccountExists(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, account AccountID) (string, error) {
	var name string
	err := tx.QueryRowContext(ctx, `SELECT name FROM finance_accounts WHERE workspace_id=$1 AND id=$2`, workspace, account).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", identity.ErrNotFound
	}
	return name, err
}

func (s *Service) reportPayableAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	for _, permission := range []identity.Permission{"payables:read", "suppliers:read", "currencies:read", "expense_categories:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reportAllows(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permissions ...identity.Permission) (bool, error) {
	for _, permission := range permissions {
		if err := s.authorize(ctx, tx, actor, workspace, permission); errors.Is(err, identity.ErrForbidden) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *Service) ensureReportAccount(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, account AccountID) (string, error) {
	if account < 0 {
		return "", ErrInvalidInput
	}
	if account == 0 {
		if err := s.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
			return "", err
		}
		if err := requireAccountStripeEvidence(ctx, tx, workspace, 0); err != nil {
			if errors.Is(err, ErrConflict) {
				return "", ErrPositionUnresolved
			}
			return "", err
		}
		return "", nil
	}
	name, err := s.reportAccountExists(ctx, tx, workspace, account)
	if err != nil {
		return "", err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(account)); err != nil {
		return "", err
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(account)); err != nil {
		if errors.Is(err, ErrConflict) {
			return "", ErrPositionUnresolved
		}
		return "", err
	}
	return name, nil
}

// ReportView builds one authorized finance report table using the same
// authorization and filters for display and CSV export.
func (s *Service) ReportView(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, kind string, request ReportRequest) (reporting.Table, error) {
	ctx = withReadFeatureAccess(ctx)
	switch kind {
	case ReportPayments:
		return s.paymentsReport(ctx, actor, workspace, request)
	case ReportExpenses:
		return s.expensesReport(ctx, actor, workspace, request)
	case ReportUpcomingObligations:
		return s.upcomingObligationsReport(ctx, actor, workspace, request)
	case ReportSupplierBills:
		return s.supplierBillsReport(ctx, actor, workspace, request)
	case ReportLedgerMovements:
		return s.ledgerMovementsReport(ctx, actor, workspace, request)
	case ReportCashClosing:
		return s.cashClosingReport(ctx, actor, workspace, request)
	default:
		return reporting.Table{}, ErrInvalidInput
	}
}

type paymentReportRow struct {
	date, kind, sourceID, accountID, currency, amount, status, reference, method, createdAt string
	sortID                                                                                  int64
}

func (s *Service) paymentsReport(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request ReportRequest) (reporting.Table, error) {
	if err := validateReportRange(request.From, request.To); err != nil {
		return reporting.Table{}, err
	}
	order, err := reportOrder(request.Order, "date_asc", "date_asc", "date_desc", "amount_asc", "amount_desc", "source_asc")
	if err != nil {
		return reporting.Table{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return reporting.Table{}, err
	}
	defer tx.Rollback()
	if err = s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return reporting.Table{}, err
	}
	accountName, err := s.ensureReportAccount(ctx, tx, actor, workspace, request.AccountID)
	if err != nil {
		return reporting.Table{}, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	txPlan, txPlanErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if txPlanErr != nil && !errors.Is(txPlanErr, identity.ErrForbidden) {
		return reporting.Table{}, txPlanErr
	}
	allTransactions, ownTransactions, err := s.receivableTransactionScope(ctx, tx, actor, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	precision, err := reportCurrencies(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	var rows []paymentReportRow
	// Recorded receipts and receipt corrections. Later provider settlement is never added as a second payment row.
	receiptRows, err := tx.QueryContext(ctx, `SELECT a.id,a.effective_on,a.receivable_id,a.amount_minor,a.correction_of,a.created_at,d.account_id,d.support_reference,e.payment_method,e.created_by,r.client_id,r.engagement_id,e.currency
		FROM finance_receipt_allocations a
		JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id
		JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id
		JOIN finance_receivables r ON r.workspace_id=a.workspace_id AND r.id=a.receivable_id
		WHERE a.workspace_id=$1 AND ($2='' OR a.effective_on>=$2) AND ($3='' OR a.effective_on<=$3) AND ($4=0 OR d.account_id=$4)
		ORDER BY a.id`, workspace, request.From, request.To, int64(request.AccountID))
	if err != nil {
		return reporting.Table{}, err
	}
	type receiptReportRecord struct {
		id, receivableID, clientID                    int64
		engagementID, correction                      sql.NullInt64
		effectiveOn, createdAt, support, method, code string
		amount                                        int64
		account                                       AccountID
		createdBy                                     identity.UserID
	}
	var receipts []receiptReportRecord
	for receiptRows.Next() {
		var rec receiptReportRecord
		if err = receiptRows.Scan(&rec.id, &rec.effectiveOn, &rec.receivableID, &rec.amount, &rec.correction, &rec.createdAt, &rec.account, &rec.support, &rec.method, &rec.createdBy, &rec.clientID, &rec.engagementID, &rec.code); err != nil {
			receiptRows.Close()
			return reporting.Table{}, err
		}
		receipts = append(receipts, rec)
	}
	if err = receiptRows.Err(); err != nil {
		receiptRows.Close()
		return reporting.Table{}, err
	}
	if err = receiptRows.Close(); err != nil {
		return reporting.Table{}, err
	}
	for _, rec := range receipts {
		if txPlanErr != nil || !txPlan.Allows(identity.ResourceAttributes{CreatedBy: rec.createdBy}) {
			continue
		}
		var engagement *int64
		if rec.engagementID.Valid {
			value := rec.engagementID.Int64
			engagement = &value
		}
		visible, e := receivableRelatedVisible(ctx, tx, scope, rec.clientID, engagement)
		if e != nil {
			return reporting.Table{}, e
		}
		if !visible {
			continue
		}
		kind := "receipt"
		if rec.correction.Valid {
			kind = "receipt_reversal"
		}
		amountText, e := reportMinor(precision, rec.code, rec.amount)
		if e != nil {
			return reporting.Table{}, e
		}
		rows = append(rows, paymentReportRow{date: rec.effectiveOn, kind: kind, sourceID: ReceivableID(rec.receivableID).String(), accountID: accountLabel(rec.account), currency: rec.code, amount: amountText, status: "recorded", reference: rec.support, method: rec.method, createdAt: rec.createdAt, sortID: rec.id})
		if len(rows) > reporting.MaxRows {
			return reporting.Table{}, reporting.ErrTooManyRows
		}
	}
	// Provider collections, including settled ones, are one row each.
	collectionRows, err := tx.QueryContext(ctx, `SELECT c.id,c.collected_on,c.receivable_id,c.amount_minor,c.currency,c.provider,c.provider_reference,c.settlement_id,c.created_by,c.created_at,COALESCE(s.account_id,0),r.client_id,r.engagement_id
		FROM finance_provider_collections c
		JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id
		LEFT JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id
		WHERE c.workspace_id=$1 AND ($2='' OR c.collected_on>=$2) AND ($3='' OR c.collected_on<=$3) AND ($4=0 OR s.account_id=$4)
		ORDER BY c.id`, workspace, request.From, request.To, int64(request.AccountID))
	if err != nil {
		return reporting.Table{}, err
	}
	type collectionReportRecord struct {
		id, receivableID, settlementAccount, clientID     int64
		engagementID, settlementID                        sql.NullInt64
		collectedOn, code, provider, reference, createdAt string
		amount                                            int64
		createdBy                                         identity.UserID
	}
	var collections []collectionReportRecord
	for collectionRows.Next() {
		var rec collectionReportRecord
		if err = collectionRows.Scan(&rec.id, &rec.collectedOn, &rec.receivableID, &rec.amount, &rec.code, &rec.provider, &rec.reference, &rec.settlementID, &rec.createdBy, &rec.createdAt, &rec.settlementAccount, &rec.clientID, &rec.engagementID); err != nil {
			collectionRows.Close()
			return reporting.Table{}, err
		}
		collections = append(collections, rec)
	}
	if err = collectionRows.Err(); err != nil {
		collectionRows.Close()
		return reporting.Table{}, err
	}
	if err = collectionRows.Close(); err != nil {
		return reporting.Table{}, err
	}
	for _, rec := range collections {
		if !(allTransactions || (ownTransactions && rec.createdBy == actor.UserID)) {
			continue
		}
		var engagement *int64
		if rec.engagementID.Valid {
			value := rec.engagementID.Int64
			engagement = &value
		}
		visible, e := receivableRelatedVisible(ctx, tx, scope, rec.clientID, engagement)
		if e != nil {
			return reporting.Table{}, e
		}
		if !visible {
			continue
		}
		if e = requireStripeCollectionEvidence(ctx, tx, workspace, ReceivableID(rec.receivableID)); errors.Is(e, ErrConflict) {
			return reporting.Table{}, ErrPositionUnresolved
		} else if e != nil {
			return reporting.Table{}, e
		}
		status := "in_transit"
		account := AccountID(0)
		if rec.settlementID.Valid {
			status = "settled"
			account = AccountID(rec.settlementAccount)
		}
		amountText, e := reportMinor(precision, rec.code, rec.amount)
		if e != nil {
			return reporting.Table{}, e
		}
		rows = append(rows, paymentReportRow{date: rec.collectedOn, kind: "collection", sourceID: ReceivableID(rec.receivableID).String(), accountID: accountLabel(account), currency: rec.code, amount: amountText, status: status, reference: rec.reference, method: rec.provider, createdAt: rec.createdAt, sortID: rec.id})
		if len(rows) > reporting.MaxRows {
			return reporting.Table{}, reporting.ErrTooManyRows
		}
	}
	// Provider reversals are separate negative rows; they reduce transit or record an evidenced bank effect.
	refundRows, err := tx.QueryContext(ctx, `SELECT f.id,f.effective_on,c.receivable_id,f.amount_minor,f.currency,f.reference,f.created_by,f.created_at,COALESCE(f.account_id,s.account_id,0),r.client_id,r.engagement_id
		FROM finance_provider_refunds f
		JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id
		JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id
		LEFT JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id
		WHERE f.workspace_id=$1 AND ($2='' OR f.effective_on>=$2) AND ($3='' OR f.effective_on<=$3) AND ($4=0 OR COALESCE(f.account_id,s.account_id)=$4)
		ORDER BY f.id`, workspace, request.From, request.To, int64(request.AccountID))
	if err != nil {
		return reporting.Table{}, err
	}
	type refundReportRecord struct {
		id, receivableID, settlementAccount, clientID int64
		engagementID                                  sql.NullInt64
		effectiveOn, code, reference, createdAt       string
		amount                                        int64
		createdBy                                     identity.UserID
	}
	var refunds []refundReportRecord
	for refundRows.Next() {
		var rec refundReportRecord
		if err = refundRows.Scan(&rec.id, &rec.effectiveOn, &rec.receivableID, &rec.amount, &rec.code, &rec.reference, &rec.createdBy, &rec.createdAt, &rec.settlementAccount, &rec.clientID, &rec.engagementID); err != nil {
			refundRows.Close()
			return reporting.Table{}, err
		}
		refunds = append(refunds, rec)
	}
	if err = refundRows.Err(); err != nil {
		refundRows.Close()
		return reporting.Table{}, err
	}
	if err = refundRows.Close(); err != nil {
		return reporting.Table{}, err
	}
	for _, rec := range refunds {
		if txPlanErr != nil || !txPlan.Allows(identity.ResourceAttributes{CreatedBy: rec.createdBy}) {
			continue
		}
		var engagement *int64
		if rec.engagementID.Valid {
			value := rec.engagementID.Int64
			engagement = &value
		}
		visible, e := receivableRelatedVisible(ctx, tx, scope, rec.clientID, engagement)
		if e != nil {
			return reporting.Table{}, e
		}
		if !visible {
			continue
		}
		if e = requireStripeCollectionEvidence(ctx, tx, workspace, ReceivableID(rec.receivableID)); errors.Is(e, ErrConflict) {
			return reporting.Table{}, ErrPositionUnresolved
		} else if e != nil {
			return reporting.Table{}, e
		}
		amountText, e := reportMinor(precision, rec.code, -rec.amount)
		if e != nil {
			return reporting.Table{}, e
		}
		rows = append(rows, paymentReportRow{date: rec.effectiveOn, kind: "collection_reversal", sourceID: ReceivableID(rec.receivableID).String(), accountID: accountLabel(AccountID(rec.settlementAccount)), currency: rec.code, amount: amountText, status: "recorded", reference: rec.reference, method: "reversal", createdAt: rec.createdAt, sortID: rec.id})
		if len(rows) > reporting.MaxRows {
			return reporting.Table{}, reporting.ErrTooManyRows
		}
	}
	orderRows := make([][]string, 0, len(rows))
	for _, row := range rows {
		orderRows = append(orderRows, []string{row.date, row.kind, row.sourceID, row.accountID, row.currency, row.amount, row.status, row.reference, row.method, row.createdAt})
	}
	sortPaymentRows(orderRows, order)
	columns := []reporting.Column{
		{Key: "date", Kind: reporting.Date},
		{Key: "kind", Kind: reporting.Text},
		{Key: "sourceId", Kind: reporting.Identifier},
		{Key: "accountId", Kind: reporting.Identifier},
		{Key: "currency", Kind: reporting.Text},
		{Key: "amount", Kind: reporting.Number},
		{Key: "status", Kind: reporting.Text},
		{Key: "reference", Kind: reporting.Text},
		{Key: "method", Kind: reporting.Text},
		{Key: "createdAt", Kind: reporting.Date},
	}
	scopeText := fmt.Sprintf("Payments · Dates: %s · Account: %s · Order: %s", reportRangeScope(request.From, request.To), reportAccountScope(accountName, request.AccountID), order)
	return reportTable(ReportPayments, "Payments", actor, scopeText, columns, orderRows)
}

func sortPaymentRows(rows [][]string, order string) {
	switch order {
	case "date_desc":
		reporting.SortRows(rows, []int{0, 2, 9}, []bool{false, false, false}, []bool{true, true, true})
	case "amount_asc":
		reporting.SortRows(rows, []int{5, 0}, []bool{true, false}, []bool{false, false})
	case "amount_desc":
		reporting.SortRows(rows, []int{5, 0}, []bool{true, false}, []bool{true, true})
	case "source_asc":
		reporting.SortRows(rows, []int{2, 0}, []bool{false, false}, []bool{false, false})
	default:
		reporting.SortRows(rows, []int{0, 2, 9}, []bool{false, false, false}, []bool{false, false, false})
	}
}

func reportAccountScope(name string, account AccountID) string {
	if account == 0 {
		return "all accounts"
	}
	if name == "" {
		return account.String()
	}
	return name + " (" + account.String() + ")"
}

func accountLabel(account AccountID) string {
	if account == 0 {
		return ""
	}
	return account.String()
}

func (s *Service) expensesReport(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request ReportRequest) (reporting.Table, error) {
	if err := validateReportRange(request.From, request.To); err != nil {
		return reporting.Table{}, err
	}
	order, err := reportOrder(request.Order, "date_asc", "date_asc", "date_desc", "amount_asc", "amount_desc", "classification_asc")
	if err != nil {
		return reporting.Table{}, err
	}
	support := request.Support
	if support == "all" {
		support = ""
	}
	if support != "" && support != "supported" && support != "unsupported" {
		return reporting.Table{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return reporting.Table{}, err
	}
	defer tx.Rollback()
	if err = s.reportPayableAccess(ctx, tx, actor, workspace); err != nil {
		return reporting.Table{}, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
		return reporting.Table{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	precision, err := reportCurrencies(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	supplierNames := map[int64]string{}
	rows, err := tx.QueryContext(ctx, `SELECT id,name FROM suppliers WHERE workspace_id=$1`, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		supplierNames[id] = name
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return reporting.Table{}, err
	}
	if err = rows.Close(); err != nil {
		return reporting.Table{}, err
	}
	categoryNames := map[int64]string{}
	rows, err = tx.QueryContext(ctx, `SELECT id,name FROM transactions_expense_categories WHERE workspace_id=$1`, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		categoryNames[id] = name
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return reporting.Table{}, err
	}
	if err = rows.Close(); err != nil {
		return reporting.Table{}, err
	}
	purchasePayables := map[int64]bool{}
	var purchasesInstalled bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "7d15de45-0427-4449-8000-000000000461").Scan(&purchasesInstalled); err != nil {
		return reporting.Table{}, err
	}
	if purchasesInstalled {
		rows, err = tx.QueryContext(ctx, `SELECT payable_id FROM inventory_purchases WHERE workspace_id=$1 AND payable_id IS NOT NULL`, workspace)
		if err != nil {
			return reporting.Table{}, err
		}
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return reporting.Table{}, err
			}
			purchasePayables[id] = true
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		if err = rows.Close(); err != nil {
			return reporting.Table{}, err
		}
	}
	var allRows [][]string
	type payableMeta struct {
		id        int64
		createdAt string
	}
	payableRows, err := tx.QueryContext(ctx, `SELECT id,created_at FROM finance_payables WHERE workspace_id=$1 ORDER BY id`, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	var payables []payableMeta
	for payableRows.Next() {
		var item payableMeta
		if err = payableRows.Scan(&item.id, &item.createdAt); err != nil {
			payableRows.Close()
			return reporting.Table{}, err
		}
		payables = append(payables, item)
	}
	if err = payableRows.Err(); err != nil {
		payableRows.Close()
		return reporting.Table{}, err
	}
	if err = payableRows.Close(); err != nil {
		return reporting.Table{}, err
	}
	for _, meta := range payables {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, meta.id); errors.Is(err, identity.ErrForbidden) {
			continue
		} else if err != nil {
			return reporting.Table{}, err
		}
		p, e := payableRead(ctx, tx, workspace, meta.id, today)
		if e != nil {
			return reporting.Table{}, e
		}
		if purchasePayables[p.ID] || p.Status == "canceled" {
			continue
		}
		if request.From != "" && p.EffectiveOn < request.From || request.To != "" && p.EffectiveOn > request.To {
			continue
		}
		supportValue := "unsupported"
		if p.Classification == "fixed" || p.Classification == "variable" {
			supportValue = "supported"
		}
		if support != "" && support != supportValue {
			continue
		}
		amount, e := reportMinor(precision, p.Currency, p.AmountMinor)
		if e != nil {
			return reporting.Table{}, e
		}
		allRows = append(allRows, []string{p.EffectiveOn, "supplier_bill", strconv.FormatInt(p.ID, 10), "", supplierNames[int64(p.SupplierID)], categoryNames[int64(p.CategoryID)], p.Classification, supportValue, p.Currency, amount, p.Status, p.DocumentNumber, "", meta.createdAt})
		if len(allRows) > reporting.MaxRows {
			return reporting.Table{}, reporting.ErrTooManyRows
		}
	}
	// Provider settlement fee lines are recognized expenses on their settlement date.
	feeAccess := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read")
	if feeAccess != nil && !errors.Is(feeAccess, identity.ErrForbidden) {
		return reporting.Table{}, feeAccess
	}
	if feeAccess == nil {
		feeRows, err := tx.QueryContext(ctx, `SELECT l.id,s.id,s.settled_on,s.currency,l.amount_minor,l.classification,COALESCE(c.name,''),l.reference,s.created_at
			FROM finance_provider_settlement_lines l
			JOIN finance_provider_settlements s ON s.workspace_id=l.workspace_id AND s.id=l.settlement_id
			LEFT JOIN transactions_expense_categories c ON c.workspace_id=l.workspace_id AND c.id=l.category_id
			WHERE l.workspace_id=$1 AND l.kind='fee' AND ($2='' OR s.settled_on>=$2) AND ($3='' OR s.settled_on<=$3)
			ORDER BY s.settled_on,l.id`, workspace, request.From, request.To)
		if err != nil {
			return reporting.Table{}, err
		}
		for feeRows.Next() {
			var lineID, settlementID, amount int64
			var settledOn, code, classification, categoryName, reference, createdAt string
			if err = feeRows.Scan(&lineID, &settlementID, &settledOn, &code, &amount, &classification, &categoryName, &reference, &createdAt); err != nil {
				feeRows.Close()
				return reporting.Table{}, err
			}
			supportValue := "unsupported"
			if classification == "fixed" || classification == "variable" {
				supportValue = "supported"
			}
			if support != "" && support != supportValue {
				continue
			}
			amountText, e := reportMinor(precision, code, amount)
			if e != nil {
				feeRows.Close()
				return reporting.Table{}, e
			}
			allRows = append(allRows, []string{settledOn, "provider_fee", strconv.FormatInt(settlementID, 10), strconv.FormatInt(lineID, 10), categoryName, categoryName, classification, supportValue, code, amountText, "recognized", reference, "", createdAt})
			if len(allRows) > reporting.MaxRows {
				feeRows.Close()
				return reporting.Table{}, reporting.ErrTooManyRows
			}
		}
		if err = feeRows.Err(); err != nil {
			feeRows.Close()
			return reporting.Table{}, err
		}
		if err = feeRows.Close(); err != nil {
			return reporting.Table{}, err
		}
	}
	// Inventory consumption is an expense on its effective date; purchases remain assets and are excluded above.
	var consumptionsInstalled, consumptionsExist bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "7d15de45-0427-4449-8000-000000000477").Scan(&consumptionsInstalled); err != nil {
		return reporting.Table{}, err
	}
	if consumptionsInstalled {
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_consumptions WHERE workspace_id=$1)`, workspace).Scan(&consumptionsExist); err != nil {
			return reporting.Table{}, err
		}
	}
	if consumptionsExist {
		for _, permission := range []identity.Permission{"inventory:read", "catalog_entries:read", "expense_categories:read", "currencies:read"} {
			if err = s.authorize(ctx, tx, actor, workspace, permission); err != nil {
				return reporting.Table{}, err
			}
		}
		for _, feature := range []string{"catalog", "inventory"} {
			available, e := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
			if e != nil {
				return reporting.Table{}, e
			}
			if !available {
				return reporting.Table{}, identity.ErrForbidden
			}
		}
		consumptionRows, e := tx.QueryContext(ctx, `SELECT c.id,c.entry_id,c.effective_on,c.reason,c.classification,COALESCE(cat.name,''),COALESCE(e.name,''),a.currency,a.amount_minor,c.created_at,c.correction_of
			FROM inventory_consumptions c
			JOIN catalog_entries e ON e.workspace_id=c.workspace_id AND e.id=c.entry_id
			JOIN inventory_consumption_amounts a ON a.workspace_id=c.workspace_id AND a.consumption_id=c.id
			LEFT JOIN transactions_expense_categories cat ON cat.workspace_id=c.workspace_id AND cat.id=c.category_id
			WHERE c.workspace_id=$1 AND ($2='' OR c.effective_on>=$2) AND ($3='' OR c.effective_on<=$3)
			ORDER BY c.effective_on,c.id,a.currency`, workspace, request.From, request.To)
		if e != nil {
			return reporting.Table{}, e
		}
		for consumptionRows.Next() {
			var id, entryID, amount int64
			var effectiveOn, reason, classification, categoryName, entryName, code, createdAt string
			var correction sql.NullInt64
			if err = consumptionRows.Scan(&id, &entryID, &effectiveOn, &reason, &classification, &categoryName, &entryName, &code, &amount, &createdAt, &correction); err != nil {
				consumptionRows.Close()
				return reporting.Table{}, err
			}
			supportValue := "unsupported"
			if classification == "fixed" || classification == "variable" {
				supportValue = "supported"
			}
			if support != "" && support != supportValue {
				continue
			}
			if correction.Valid {
				amount = -amount
			}
			amountText, e := reportMinor(precision, code, amount)
			if e != nil {
				consumptionRows.Close()
				return reporting.Table{}, e
			}
			status := "recognized"
			if correction.Valid {
				status = "reversal"
			}
			allRows = append(allRows, []string{effectiveOn, "inventory_consumption", catalog.EntryID(entryID).String(), strconv.FormatInt(id, 10), entryName, categoryName, classification, supportValue, code, amountText, status, "", reason, createdAt})
			if len(allRows) > reporting.MaxRows {
				consumptionRows.Close()
				return reporting.Table{}, reporting.ErrTooManyRows
			}
		}
		if err = consumptionRows.Err(); err != nil {
			consumptionRows.Close()
			return reporting.Table{}, err
		}
		if err = consumptionRows.Close(); err != nil {
			return reporting.Table{}, err
		}
	}
	// Card interest and fees are recognized expenses with explicit classification.
	cardRows, err := tx.QueryContext(ctx, `SELECT a.id,a.card_id,a.effective_on,a.amount_minor,a.adjustment_type,a.classification,COALESCE(cat.name,''),a.reason,a.created_at,c.name,c.currency
		FROM finance_card_statement_adjustments a
		JOIN finance_cards c ON c.workspace_id=a.workspace_id AND c.id=a.card_id
		LEFT JOIN transactions_expense_categories cat ON cat.workspace_id=a.workspace_id AND cat.id=a.category_id
		WHERE a.workspace_id=$1 AND a.adjustment_type IN ('interest','fee') AND ($2='' OR a.effective_on>=$2) AND ($3='' OR a.effective_on<=$3)
		ORDER BY a.effective_on,a.id`, workspace, request.From, request.To)
	if err != nil {
		return reporting.Table{}, err
	}
	cardVisibility := map[int64]bool{}
	type cardExpenseRecord struct {
		id, cardID, amount                                                int64
		effectiveOn, adjustmentType, classification, categoryName, reason string
		createdAt, cardName, code                                         string
	}
	var cardExpenses []cardExpenseRecord
	for cardRows.Next() {
		var rec cardExpenseRecord
		if err = cardRows.Scan(&rec.id, &rec.cardID, &rec.effectiveOn, &rec.amount, &rec.adjustmentType, &rec.classification, &rec.categoryName, &rec.reason, &rec.createdAt, &rec.cardName, &rec.code); err != nil {
			cardRows.Close()
			return reporting.Table{}, err
		}
		cardExpenses = append(cardExpenses, rec)
	}
	if err = cardRows.Err(); err != nil {
		cardRows.Close()
		return reporting.Table{}, err
	}
	if err = cardRows.Close(); err != nil {
		return reporting.Table{}, err
	}
	for _, rec := range cardExpenses {
		visible, checked := cardVisibility[rec.cardID]
		if !checked {
			visible = true
			if e := s.cardPurchaseReadAccess(ctx, tx, actor, workspace, rec.cardID); errors.Is(e, identity.ErrForbidden) {
				visible = false
			} else if e != nil {
				return reporting.Table{}, e
			}
			if visible {
				if e := s.cardLiabilityRelatedAccess(ctx, tx, actor, workspace, rec.cardID); errors.Is(e, identity.ErrForbidden) {
					visible = false
				} else if e != nil {
					return reporting.Table{}, e
				}
			}
			cardVisibility[rec.cardID] = visible
		}
		if !visible {
			continue
		}
		supportValue := "unsupported"
		if rec.classification == "fixed" || rec.classification == "variable" {
			supportValue = "supported"
		}
		if support != "" && support != supportValue {
			continue
		}
		amountText, e := reportMinor(precision, rec.code, rec.amount)
		if e != nil {
			return reporting.Table{}, e
		}
		allRows = append(allRows, []string{rec.effectiveOn, "card_interest_fee", strconv.FormatInt(rec.cardID, 10), strconv.FormatInt(rec.id, 10), rec.cardName, rec.categoryName, rec.classification, supportValue, rec.code, amountText, "recognized", rec.adjustmentType, rec.reason, rec.createdAt})
		if len(allRows) > reporting.MaxRows {
			return reporting.Table{}, reporting.ErrTooManyRows
		}
	}
	sortExpenseRows(allRows, order)
	columns := []reporting.Column{
		{Key: "date", Kind: reporting.Date},
		{Key: "sourceType", Kind: reporting.Text},
		{Key: "sourceId", Kind: reporting.Identifier},
		{Key: "recordId", Kind: reporting.Identifier},
		{Key: "name", Kind: reporting.Text},
		{Key: "category", Kind: reporting.Text},
		{Key: "classification", Kind: reporting.Text},
		{Key: "support", Kind: reporting.Text},
		{Key: "currency", Kind: reporting.Text},
		{Key: "amount", Kind: reporting.Number},
		{Key: "status", Kind: reporting.Text},
		{Key: "documentNumber", Kind: reporting.Text},
		{Key: "reason", Kind: reporting.Text},
		{Key: "createdAt", Kind: reporting.Date},
	}
	title := "Expenses"
	if support == "supported" {
		title = "Supported expenses"
	} else if support == "unsupported" {
		title = "Unsupported expenses"
	}
	scopeText := fmt.Sprintf("%s · Support: %s · Dates: %s · Order: %s", title, supportScope(support), reportRangeScope(request.From, request.To), order)
	return reportTable(ReportExpenses, title, actor, scopeText, columns, allRows)
}

func supportScope(support string) string {
	if support == "" {
		return "all"
	}
	return support
}

func sortExpenseRows(rows [][]string, order string) {
	switch order {
	case "date_desc":
		reporting.SortRows(rows, []int{0, 2, 3}, []bool{false, false, false}, []bool{true, true, true})
	case "amount_asc":
		reporting.SortRows(rows, []int{9, 0}, []bool{true, false}, []bool{false, false})
	case "amount_desc":
		reporting.SortRows(rows, []int{9, 0}, []bool{true, false}, []bool{true, true})
	case "classification_asc":
		reporting.SortRows(rows, []int{6, 7, 0}, []bool{false, false, false}, []bool{false, false, false})
	default:
		reporting.SortRows(rows, []int{0, 2, 3}, []bool{false, false, false}, []bool{false, false, false})
	}
}

func (s *Service) upcomingObligationsReport(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request ReportRequest) (reporting.Table, error) {
	order, err := reportOrder(request.Order, "due_asc", "due_asc", "due_desc", "amount_desc")
	if err != nil {
		return reporting.Table{}, err
	}
	report, err := s.Obligations(ctx, actor, workspace, request.Cutoff)
	if err != nil {
		return reporting.Table{}, err
	}
	switch report.Status {
	case "restricted":
		return reporting.Table{}, identity.ErrForbidden
	case "unresolved":
		return reporting.Table{}, ErrPositionUnresolved
	}
	var rows [][]string
	for _, group := range report.Upcoming {
		for _, item := range group.Items {
			scheduled, e := reportMinorInt(group.Currency, group.Decimals, item.ScheduledMinor)
			if e != nil {
				return reporting.Table{}, e
			}
			principal, e := reportMinorInt(group.Currency, group.Decimals, item.PrincipalMinor)
			if e != nil {
				return reporting.Table{}, e
			}
			rows = append(rows, []string{item.DueOn, item.Kind, item.SourceID, item.Name, item.DocumentNumber, item.Reference, item.InstallmentID, group.Currency, scheduled, principal, "scheduled"})
			if len(rows) > reporting.MaxRows {
				return reporting.Table{}, reporting.ErrTooManyRows
			}
		}
	}
	switch order {
	case "due_desc":
		reporting.SortRows(rows, []int{0, 4, 2}, []bool{false, false, false}, []bool{true, true, true})
	case "amount_desc":
		reporting.SortRows(rows, []int{8, 0}, []bool{true, false}, []bool{true, true})
	default:
		reporting.SortRows(rows, []int{0, 7, 1, 2}, []bool{false, false, false, false}, []bool{false, false, false, false})
	}
	columns := []reporting.Column{
		{Key: "dueOn", Kind: reporting.Date},
		{Key: "kind", Kind: reporting.Text},
		{Key: "sourceId", Kind: reporting.Identifier},
		{Key: "name", Kind: reporting.Text},
		{Key: "documentNumber", Kind: reporting.Text},
		{Key: "reference", Kind: reporting.Text},
		{Key: "installmentId", Kind: reporting.Identifier},
		{Key: "currency", Kind: reporting.Text},
		{Key: "scheduled", Kind: reporting.Number},
		{Key: "principal", Kind: reporting.Number},
		{Key: "status", Kind: reporting.Text},
	}
	scopeText := fmt.Sprintf("Upcoming obligations · Cutoff: %s · Through: %s · Order: %s", report.Cutoff, report.UpcomingThrough, order)
	return reportTable(ReportUpcomingObligations, "Upcoming obligations", actor, scopeText, columns, rows)
}

func reportMinorInt(_ string, decimals int, minor int64) (string, error) {
	if decimals < 0 || decimals > 18 {
		return "", ErrPositionUnresolved
	}
	return reporting.MinorDecimal(minor, decimals), nil
}

func (s *Service) supplierBillsReport(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request ReportRequest) (reporting.Table, error) {
	if err := validateReportRange(request.From, request.To); err != nil {
		return reporting.Table{}, err
	}
	order, err := reportOrder(request.Order, "effective_asc", "effective_asc", "effective_desc", "due_asc", "due_desc", "amount_desc")
	if err != nil {
		return reporting.Table{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return reporting.Table{}, err
	}
	defer tx.Rollback()
	if err = s.reportPayableAccess(ctx, tx, actor, workspace); err != nil {
		return reporting.Table{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	precision, err := reportCurrencies(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	supplierNames := map[int64]string{}
	rows, err := tx.QueryContext(ctx, `SELECT id,name FROM suppliers WHERE workspace_id=$1`, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		supplierNames[id] = name
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return reporting.Table{}, err
	}
	if err = rows.Close(); err != nil {
		return reporting.Table{}, err
	}
	categoryNames := map[int64]string{}
	rows, err = tx.QueryContext(ctx, `SELECT id,name FROM transactions_expense_categories WHERE workspace_id=$1`, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		categoryNames[id] = name
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return reporting.Table{}, err
	}
	if err = rows.Close(); err != nil {
		return reporting.Table{}, err
	}
	purchasePayables := map[int64]bool{}
	var purchasesInstalled bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "7d15de45-0427-4449-8000-000000000461").Scan(&purchasesInstalled); err != nil {
		return reporting.Table{}, err
	}
	if purchasesInstalled {
		inventoryPurchaseAccess, accessErr := s.reportAllows(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read")
		if accessErr != nil {
			return reporting.Table{}, accessErr
		}
		if inventoryPurchaseAccess {
			rows, err = tx.QueryContext(ctx, `SELECT payable_id FROM inventory_purchases WHERE workspace_id=$1 AND payable_id IS NOT NULL`, workspace)
			if err != nil {
				return reporting.Table{}, err
			}
			for rows.Next() {
				var id int64
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return reporting.Table{}, err
				}
				purchasePayables[id] = true
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return reporting.Table{}, err
			}
			if err = rows.Close(); err != nil {
				return reporting.Table{}, err
			}
		}
	}
	payableRows, err := tx.QueryContext(ctx, `SELECT id,created_at FROM finance_payables WHERE workspace_id=$1 AND ($2='' OR effective_on>=$2) AND ($3='' OR effective_on<=$3) ORDER BY id`, workspace, request.From, request.To)
	if err != nil {
		return reporting.Table{}, err
	}
	type payableMeta struct {
		id        int64
		createdAt string
	}
	var payables []payableMeta
	for payableRows.Next() {
		var item payableMeta
		if err = payableRows.Scan(&item.id, &item.createdAt); err != nil {
			payableRows.Close()
			return reporting.Table{}, err
		}
		payables = append(payables, item)
	}
	if err = payableRows.Err(); err != nil {
		payableRows.Close()
		return reporting.Table{}, err
	}
	if err = payableRows.Close(); err != nil {
		return reporting.Table{}, err
	}
	var allRows [][]string
	for _, meta := range payables {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, meta.id); errors.Is(err, identity.ErrForbidden) {
			continue
		} else if err != nil {
			return reporting.Table{}, err
		}
		p, e := payableRead(ctx, tx, workspace, meta.id, today)
		if e != nil {
			return reporting.Table{}, e
		}
		amount, e := reportMinor(precision, p.Currency, p.AmountMinor)
		if e != nil {
			return reporting.Table{}, e
		}
		outstanding, e := reportMinor(precision, p.Currency, p.OutstandingMinor)
		if e != nil {
			return reporting.Table{}, e
		}
		support := "unsupported"
		if p.Classification == "fixed" || p.Classification == "variable" {
			support = "supported"
		}
		origin := "supplier_bill"
		if purchasePayables[p.ID] {
			origin = "inventory_purchase"
		}
		allRows = append(allRows, []string{p.EffectiveOn, p.DueOn, supplierNames[int64(p.SupplierID)], p.DocumentNumber, categoryNames[int64(p.CategoryID)], p.Classification, support, p.Currency, amount, outstanding, p.Status, origin, strconv.FormatInt(p.ID, 10), meta.createdAt})
		if len(allRows) > reporting.MaxRows {
			return reporting.Table{}, reporting.ErrTooManyRows
		}
	}
	switch order {
	case "effective_desc":
		reporting.SortRows(allRows, []int{0, 12}, []bool{false, true}, []bool{true, true})
	case "due_asc":
		reporting.SortRows(allRows, []int{1, 0}, []bool{false, false}, []bool{false, false})
	case "due_desc":
		reporting.SortRows(allRows, []int{1, 0}, []bool{false, false}, []bool{true, true})
	case "amount_desc":
		reporting.SortRows(allRows, []int{8, 0}, []bool{true, false}, []bool{true, true})
	default:
		reporting.SortRows(allRows, []int{0, 12}, []bool{false, true}, []bool{false, false})
	}
	columns := []reporting.Column{
		{Key: "effectiveOn", Kind: reporting.Date},
		{Key: "dueOn", Kind: reporting.Date},
		{Key: "supplier", Kind: reporting.Text},
		{Key: "documentNumber", Kind: reporting.Text},
		{Key: "category", Kind: reporting.Text},
		{Key: "classification", Kind: reporting.Text},
		{Key: "support", Kind: reporting.Text},
		{Key: "currency", Kind: reporting.Text},
		{Key: "amount", Kind: reporting.Number},
		{Key: "outstanding", Kind: reporting.Number},
		{Key: "status", Kind: reporting.Text},
		{Key: "origin", Kind: reporting.Text},
		{Key: "sourceId", Kind: reporting.Identifier},
		{Key: "createdAt", Kind: reporting.Date},
	}
	scopeText := fmt.Sprintf("Supplier bills · Dates: %s · Order: %s", reportRangeScope(request.From, request.To), order)
	return reportTable(ReportSupplierBills, "Supplier bills", actor, scopeText, columns, allRows)
}

func (s *Service) ledgerMovementsReport(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request ReportRequest) (reporting.Table, error) {
	if err := validateReportRange(request.From, request.To); err != nil {
		return reporting.Table{}, err
	}
	order, err := reportOrder(request.Order, "date_asc", "date_asc", "date_desc", "amount_asc", "amount_desc")
	if err != nil {
		return reporting.Table{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return reporting.Table{}, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return reporting.Table{}, err
	}
	accountName, err := s.ensureReportAccount(ctx, tx, actor, workspace, request.AccountID)
	if err != nil {
		return reporting.Table{}, err
	}
	precision, err := reportCurrencies(ctx, tx, workspace)
	if err != nil {
		return reporting.Table{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.account_id,a.name,a.currency,m.amount_minor,m.effective_on,m.source_type,m.source_id,m.created_by,m.created_at,
		COALESCE(e.id,0),COALESCE(e.description,''),COALESCE(d.counterparty,''),
		COALESCE(NULLIF(d.support_reference,''),(SELECT NULLIF(original.support_reference,'') FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of),''),
		e.category_id,
		COALESCE(NULLIF(d.receipt_category,''),(SELECT NULLIF(original.receipt_category,'') FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of),c.name,''),
		COALESCE(d.reason,p.reason,''),
		COALESCE((SELECT original.movement_id FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of),(SELECT original.movement_id FROM finance_principal_movements original WHERE original.workspace_id=p.workspace_id AND original.id=p.correction_of),0),
		(EXISTS (SELECT 1 FROM finance_direct_movements correction WHERE correction.workspace_id=d.workspace_id AND correction.correction_of=d.id) OR EXISTS (SELECT 1 FROM finance_principal_movements correction WHERE correction.workspace_id=p.workspace_id AND correction.correction_of=p.id))
		FROM finance_account_movements m
		JOIN finance_accounts a ON a.workspace_id=m.workspace_id AND a.id=m.account_id
		LEFT JOIN finance_direct_movements d ON d.workspace_id=m.workspace_id AND d.movement_id=m.id
		LEFT JOIN finance_principal_movements p ON p.workspace_id=m.workspace_id AND p.movement_id=m.id
		LEFT JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id
		LEFT JOIN transactions_expense_categories c ON c.workspace_id=e.workspace_id AND c.id=e.category_id
		WHERE m.workspace_id=$1 AND ($2=0 OR m.account_id=$2) AND ($3='' OR m.effective_on>=$3) AND ($4='' OR m.effective_on<=$4)
		ORDER BY m.effective_on,m.id`, workspace, int64(request.AccountID), request.From, request.To)
	if err != nil {
		return reporting.Table{}, err
	}
	var allRows [][]string
	for rows.Next() {
		var id, accountID, amount, transactionID, originalMovement int64
		var rowAccountName, rowCurrency, sourceID, sourceType, effectiveOn, createdBy, createdAt, description, counterparty, reference, category, reason string
		var categoryID sql.NullInt64
		var corrected bool
		if err = rows.Scan(&id, &accountID, &rowAccountName, &rowCurrency, &amount, &effectiveOn, &sourceType, &sourceID, &createdBy, &createdAt, &transactionID, &description, &counterparty, &reference, &categoryID, &category, &reason, &originalMovement, &corrected); err != nil {
			rows.Close()
			return reporting.Table{}, err
		}
		amountText, e := reportMinor(precision, rowCurrency, amount)
		if e != nil {
			rows.Close()
			return reporting.Table{}, e
		}
		direction := "in"
		if amount < 0 {
			direction = "out"
		}
		allRows = append(allRows, []string{strconv.FormatInt(id, 10), effectiveOn, AccountID(accountID).String(), rowAccountName, direction, rowCurrency, amountText, sourceType, sourceID, description, counterparty, reference, category, boolLabel(corrected), reason, createdAt})
		if len(allRows) > reporting.MaxRows {
			rows.Close()
			return reporting.Table{}, reporting.ErrTooManyRows
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return reporting.Table{}, err
	}
	if err = rows.Close(); err != nil {
		return reporting.Table{}, err
	}
	switch order {
	case "date_desc":
		reporting.SortRows(allRows, []int{1, 0}, []bool{false, true}, []bool{true, true})
	case "amount_asc":
		reporting.SortRows(allRows, []int{6, 1, 0}, []bool{true, false, true}, []bool{false, false, false})
	case "amount_desc":
		reporting.SortRows(allRows, []int{6, 1, 0}, []bool{true, false, true}, []bool{true, true, true})
	default:
		reporting.SortRows(allRows, []int{1, 0}, []bool{false, true}, []bool{false, false})
	}
	columns := []reporting.Column{
		{Key: "movementId", Kind: reporting.Identifier},
		{Key: "effectiveOn", Kind: reporting.Date},
		{Key: "accountId", Kind: reporting.Identifier},
		{Key: "account", Kind: reporting.Text},
		{Key: "direction", Kind: reporting.Text},
		{Key: "currency", Kind: reporting.Text},
		{Key: "amount", Kind: reporting.Number},
		{Key: "sourceType", Kind: reporting.Text},
		{Key: "sourceId", Kind: reporting.Identifier},
		{Key: "description", Kind: reporting.Text},
		{Key: "counterparty", Kind: reporting.Text},
		{Key: "reference", Kind: reporting.Text},
		{Key: "category", Kind: reporting.Text},
		{Key: "corrected", Kind: reporting.Text},
		{Key: "reason", Kind: reporting.Text},
		{Key: "createdAt", Kind: reporting.Date},
	}
	scopeText := fmt.Sprintf("Ledger movements · Dates: %s · Account: %s · Order: %s", reportRangeScope(request.From, request.To), reportAccountScope(accountName, request.AccountID), order)
	return reportTable(ReportLedgerMovements, "Ledger movements", actor, scopeText, columns, allRows)
}

func boolLabel(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func (s *Service) cashClosingReport(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request ReportRequest) (reporting.Table, error) {
	order, err := reportOrder(request.Order, "default", "default")
	if err != nil {
		return reporting.Table{}, err
	}
	period := request.Period
	if period == "" {
		period = "day"
	}
	report, err := s.Closing(ctx, actor, workspace, request.AccountID, period, request.Start, request.End)
	if err != nil {
		return reporting.Table{}, err
	}
	rows := []struct {
		label string
		row   ClosingRow
	}{
		{"opening", report.Opening},
		{"receipts", report.Receipts},
		{"payments", report.Payments},
		{"transfers", report.Transfers},
		{"closing", report.Closing},
	}
	var allRows [][]string
	for _, item := range rows {
		amount, e := reportMinorInt(report.Account.Currency, report.Decimals, item.row.AmountMinor)
		if e != nil {
			return reporting.Table{}, e
		}
		allRows = append(allRows, []string{report.Account.ID.String(), report.Account.Name, report.Period, report.Start, report.End, item.label, report.Account.Currency, amount, strconv.Itoa(len(item.row.Sources))})
	}
	_ = order
	columns := []reporting.Column{
		{Key: "accountId", Kind: reporting.Identifier},
		{Key: "account", Kind: reporting.Text},
		{Key: "period", Kind: reporting.Text},
		{Key: "start", Kind: reporting.Date},
		{Key: "end", Kind: reporting.Date},
		{Key: "group", Kind: reporting.Text},
		{Key: "currency", Kind: reporting.Text},
		{Key: "amount", Kind: reporting.Number},
		{Key: "sourceCount", Kind: reporting.Number},
	}
	scopeText := fmt.Sprintf("Cash closing · Account: %s · Period: %s (%s to %s) · Order: default", reportAccountScope(report.Account.Name, report.Account.ID), report.Period, report.Start, report.End)
	return reportTable(ReportCashClosing, "Cash closing", actor, scopeText, columns, allRows)
}
