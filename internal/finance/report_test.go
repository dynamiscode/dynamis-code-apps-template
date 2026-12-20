package finance

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/reporting"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestFinanceReportsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testFinanceReports(t, db, config.SQLite)
}

func TestFinanceReportsPostgres(t *testing.T) {
	testFinanceReports(t, testdb.Postgres(t), config.Postgres)
}

func reportRowWith(rows [][]string, column int, value string) []string {
	for _, row := range rows {
		if column < len(row) && row[column] == value {
			return row
		}
	}
	return nil
}

func reportHasColumn(rows [][]string, value string) bool {
	for _, row := range rows {
		for _, cell := range row {
			if cell == value {
				return true
			}
		}
	}
	return false
}

func testFinanceReports(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	f := newReceiptFixture(t, db, driver)
	service := f.service

	receipt, err := service.RecordReceipt(ctx, f.actor, f.workspace, f.input())
	if err != nil {
		t.Fatalf("record receipt: %v", err)
	}
	collection, err := service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{
		ReceivableID: f.receivable.ID, Amount: "30.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-02",
		Provider: "manual", ProviderReference: "collection-ref", Reason: "Identified collection", OperationKey: "report-collection",
	})
	if err != nil {
		t.Fatalf("identify collection: %v", err)
	}
	category, err := transactions.NewService(db, f.auth).ChangeCategory(ctx, f.actor, f.workspace, 0, "Report supplies", false)
	if err != nil {
		t.Fatalf("category: %v", err)
	}
	account, _, err := service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	settlement, err := service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{
		AccountID: f.account.ID, ExpectedRevision: account.Revision, CollectionIDs: []int64{collection.ID},
		SettledOn: "2021-01-03", Amount: "28.00", Currency: "USD", Locale: "en", Reference: "deposit-ref", Reason: "Bank deposit", OperationKey: "report-settlement",
		Lines: []ProviderSettlementLineInput{{Kind: "fee", Amount: "2.00", CategoryID: category.ID, Classification: "variable", Reference: "statement fee"}},
	})
	if err != nil {
		t.Fatalf("settle collection: %v", err)
	}
	var refundID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO finance_provider_refunds(workspace_id,collection_id,account_id,movement_id,amount_minor,currency,effective_on,reference,reason,operation_key,request_hash,created_by,created_at)
		VALUES($1,$2,$4,NULL,500,'USD','2021-01-04','refund-ref','Reversal','report-refund','hash',$3,'2021-01-04T00:00:00Z') RETURNING id`, f.workspace, collection.ID, f.actor.UserID, f.account.ID).Scan(&refundID); err != nil {
		t.Fatalf("insert refund: %v", err)
	}
	supplier, err := service.CreateSupplier(ctx, f.actor, f.workspace, SupplierInput{Name: "Report supplier"})
	if err != nil {
		t.Fatalf("supplier: %v", err)
	}
	supported, err := service.CreatePayable(ctx, f.actor, f.workspace, PayableInput{SupplierID: supplier.ID, Amount: "12.50", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-05", Reason: "Supported expense", CategoryID: category.ID.String(), OperationKey: "report-supported"})
	if err != nil {
		t.Fatalf("supported payable: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET classification='fixed',document_number='=SUM(A1)' WHERE workspace_id=$1 AND id=$2`, f.workspace, supported.ID); err != nil {
		t.Fatalf("classify supported: %v", err)
	}
	unsupported, err := service.CreatePayable(ctx, f.actor, f.workspace, PayableInput{SupplierID: supplier.ID, Amount: "7.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", DueOn: "2021-01-10", Reason: "Unsupported expense", CategoryID: category.ID.String(), OperationKey: "report-unsupported"})
	if err != nil {
		t.Fatalf("unsupported payable: %v", err)
	}
	var debtID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO finance_debts(workspace_id,counterparty,direction,principal_minor,currency,start_on,revision,operation_key,reason,created_by,created_at) VALUES($1,'Standalone lender','owe',50000,'USD','2021-01-01',1,'report-debt','Loan',$2,'2021-01-01T00:00:00Z') RETURNING id`, f.workspace, f.actor.UserID).Scan(&debtID); err != nil {
		t.Fatalf("insert debt: %v", err)
	}
	var installmentID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO finance_debt_installments(workspace_id,debt_id,due_on,principal_minor,revision) VALUES($1,$2,'2021-01-04',5000,1) RETURNING id`, f.workspace, debtID).Scan(&installmentID); err != nil {
		t.Fatalf("insert installment: %v", err)
	}

	// Payments report: receipt, collection and reversal; the later settlement is not a second payment.
	payments, err := service.ReportView(ctx, f.actor, f.workspace, ReportPayments, ReportRequest{})
	if err != nil {
		t.Fatalf("payments report: %v", err)
	}
	if len(payments.Rows) != 3 || payments.Role != string(f.actor.Role) || payments.Scope == "" {
		t.Fatalf("payments rows: %+v", payments)
	}
	receiptRow := reportRowWith(payments.Rows, 1, "receipt")
	collectionRow := reportRowWith(payments.Rows, 1, "collection")
	reversalRow := reportRowWith(payments.Rows, 1, "collection_reversal")
	if receiptRow == nil || receiptRow[0] != "2021-01-01" || receiptRow[5] != "40.00" || receiptRow[2] != f.receivable.ID.String() {
		t.Fatalf("receipt row: %+v (%+v %v)", receiptRow, receipt, err)
	}
	if collectionRow == nil || collectionRow[0] != "2021-01-02" || collectionRow[5] != "30.00" || collectionRow[6] != "settled" || collectionRow[3] != f.account.ID.String() {
		t.Fatalf("collection row: %+v (%+v)", collectionRow, settlement)
	}
	if reversalRow == nil || reversalRow[0] != "2021-01-04" || reversalRow[5] != "-5.00" || reversalRow[4] != "USD" {
		t.Fatalf("reversal row: %+v (%d)", reversalRow, refundID)
	}
	for _, row := range payments.Rows {
		if strings.Contains(strings.Join(row, "|"), "settlement") {
			t.Fatalf("payment report counted settlement as another row: %v", row)
		}
	}
	filteredPayments, err := service.ReportView(ctx, f.actor, f.workspace, ReportPayments, ReportRequest{From: "2021-01-02", To: "2021-01-02", AccountID: f.account.ID, Order: "amount_desc"})
	if err != nil || len(filteredPayments.Rows) != 1 || filteredPayments.Rows[0][1] != "collection" {
		t.Fatalf("filtered payments: %+v %v", filteredPayments, err)
	}
	orderedPayments, err := service.ReportView(ctx, f.actor, f.workspace, ReportPayments, ReportRequest{Order: "amount_desc"})
	if err != nil || len(orderedPayments.Rows) != 3 || orderedPayments.Rows[0][5] != "40.00" || orderedPayments.Rows[2][5] != "-5.00" {
		t.Fatalf("ordered payments: %+v %v", orderedPayments, err)
	}

	// Expenses: provider fee and classified bill are supported; unclassified bill is unsupported.
	supportedExpenses, err := service.ReportView(ctx, f.actor, f.workspace, ReportExpenses, ReportRequest{Support: "supported"})
	if err != nil || len(supportedExpenses.Rows) != 2 {
		t.Fatalf("supported expenses: %+v %v", supportedExpenses, err)
	}
	if reportRowWith(supportedExpenses.Rows, 9, "12.50") == nil || reportRowWith(supportedExpenses.Rows, 9, "2.00") == nil || reportRowWith(supportedExpenses.Rows, 9, "7.00") != nil {
		t.Fatalf("supported expense rows: %+v", supportedExpenses.Rows)
	}
	unsupportedExpenses, err := service.ReportView(ctx, f.actor, f.workspace, ReportExpenses, ReportRequest{Support: "unsupported"})
	if err != nil || len(unsupportedExpenses.Rows) != 1 || unsupportedExpenses.Rows[0][9] != "7.00" || unsupportedExpenses.Rows[0][7] != "unsupported" || unsupportedExpenses.Rows[0][1] != "supplier_bill" || unsupportedExpenses.Rows[0][4] != "Report supplier" {
		t.Fatalf("unsupported expenses: %+v %v", unsupportedExpenses, err)
	}
	if !strings.Contains(unsupportedExpenses.Scope, "Unsupported expenses") {
		t.Fatalf("expense scope = %q", unsupportedExpenses.Scope)
	}

	// Upcoming obligations include the bill and debt installment due inside the seven-day window.
	upcoming, err := service.ReportView(ctx, f.actor, f.workspace, ReportUpcomingObligations, ReportRequest{Cutoff: "2021-01-01"})
	if err != nil || len(upcoming.Rows) != 2 {
		t.Fatalf("upcoming obligations: %+v %v", upcoming, err)
	}
	upcomingBill := reportRowWith(upcoming.Rows, 1, "supplier_bill")
	if upcomingBill == nil || upcomingBill[0] != "2021-01-05" || upcomingBill[8] != "12.50" || upcomingBill[9] != "12.50" || upcomingBill[2] != strconvFormat(supported.ID) {
		t.Fatalf("upcoming bill row: %+v", upcomingBill)
	}
	upcomingInstallment := reportRowWith(upcoming.Rows, 1, "debt_installment")
	if upcomingInstallment == nil || upcomingInstallment[0] != "2021-01-04" || upcomingInstallment[2] != strconvFormat(debtID) || upcomingInstallment[3] != "Standalone lender" || upcomingInstallment[6] != strconvFormat(installmentID) || upcomingInstallment[8] != "50.00" || upcomingInstallment[9] != "500.00" {
		t.Fatalf("upcoming installment row: %+v", upcomingInstallment)
	}

	// Supplier bills contain both bills but no standalone debt.
	bills, err := service.ReportView(ctx, f.actor, f.workspace, ReportSupplierBills, ReportRequest{})
	if err != nil || len(bills.Rows) != 2 {
		t.Fatalf("supplier bills: %+v %v", bills, err)
	}
	if reportHasColumn(bills.Rows, "Standalone lender") || strings.Contains(bills.Scope, "Standalone") || len(bills.Rows) != 2 {
		t.Fatalf("supplier bills leaked standalone debt: %+v", bills)
	}
	csvBytes, err := reporting.CSV(bills)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(csvBytes, []byte("'=SUM(A1)")) || !bytes.Contains(csvBytes, []byte("12.50")) || !bytes.Contains(csvBytes, []byte("2021-01-01")) {
		t.Fatalf("bill CSV: %s", csvBytes)
	}

	// Ledger movements use inclusive dates and the account filter.
	ledger, err := service.ReportView(ctx, f.actor, f.workspace, ReportLedgerMovements, ReportRequest{AccountID: f.account.ID, From: "2021-01-01", To: "2021-01-03"})
	if err != nil || len(ledger.Rows) != 2 {
		t.Fatalf("ledger movements: %+v %v", ledger, err)
	}
	if reportRowWith(ledger.Rows, 6, "40.00") == nil || reportRowWith(ledger.Rows, 6, "28.00") == nil || reportRowWith(ledger.Rows, 2, "") != nil {
		t.Fatalf("ledger rows: %+v", ledger.Rows)
	}
	otherAccount, err := service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Empty", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2021-01-01", OpeningReference: "Opening", OperationKey: "report-empty-account"})
	if err != nil {
		t.Fatalf("empty account: %v", err)
	}
	emptyLedger, err := service.ReportView(ctx, f.actor, f.workspace, ReportLedgerMovements, ReportRequest{AccountID: otherAccount.ID, From: "2021-01-01"})
	if err != nil || len(emptyLedger.Rows) != 1 {
		t.Fatalf("empty ledger: %+v %v", emptyLedger, err)
	}

	// Cash closing summary rows.
	closing, err := service.ReportView(ctx, f.actor, f.workspace, ReportCashClosing, ReportRequest{AccountID: f.account.ID, Period: "custom", Start: "2021-01-01", End: "2021-01-03"})
	if err != nil || len(closing.Rows) != 5 {
		t.Fatalf("cash closing: %+v %v", closing, err)
	}
	openingRow := reportRowWith(closing.Rows, 5, "opening")
	receiptsRow := reportRowWith(closing.Rows, 5, "receipts")
	closingRow := reportRowWith(closing.Rows, 5, "closing")
	if openingRow[7] != "100.00" || receiptsRow[7] != "68.00" || closingRow[7] != "168.00" {
		t.Fatalf("closing rows: opening=%+v receipts=%+v closing=%+v", openingRow, receiptsRow, closingRow)
	}

	empty, err := service.ReportView(ctx, f.actor, f.workspace, ReportSupplierBills, ReportRequest{From: "2030-01-01"})
	if err != nil || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatalf("empty report rows: %+v %v", empty, err)
	}
	if _, err = service.ReportView(ctx, f.actor, f.workspace, ReportPayments, ReportRequest{From: "2021-01-03", To: "2021-01-01"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid range: %v", err)
	}
	if _, err = service.ReportView(ctx, f.actor, f.workspace, ReportPayments, ReportRequest{From: "not-a-date"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid date: %v", err)
	}
	if _, err = service.ReportView(ctx, f.actor, f.workspace, ReportExpenses, ReportRequest{Support: "other"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid support: %v", err)
	}
	var deniedUser int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password_hash,created_at) SELECT 'report-denied@example.com',password_hash,created_at FROM users WHERE id=$1 RETURNING id`, f.actor.UserID).Scan(&deniedUser); err != nil {
		t.Fatalf("denied user: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,'viewer','2021-01-01')`, f.workspace, deniedUser); err != nil {
		t.Fatalf("denied membership: %v", err)
	}
	denied := identity.Principal{UserID: identity.UserID(deniedUser), WorkspaceID: f.workspace, Role: identity.Viewer}
	if _, err = service.ReportView(ctx, denied, f.workspace, ReportPayments, ReportRequest{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized report: %v", err)
	}
	_ = unsupported
	_ = debtID
}

func TestFinanceReportLimitAfterEligibilitySQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testFinanceReportLimitAfterEligibility(t, db, config.SQLite)
}

func TestFinanceReportLimitAfterEligibilityPostgres(t *testing.T) {
	testFinanceReportLimitAfterEligibility(t, testdb.Postgres(t), config.Postgres)
}

func testFinanceReportLimitAfterEligibility(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "report-limit@example.com", Password: "long-enough-password", WorkspaceName: "Report limit"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	supplier, err := service.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Limit supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Limit supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n < 10001)
		INSERT INTO finance_payables(workspace_id,supplier_id,category_id,amount_minor,currency,effective_on,due_on,canceled,revision,classification,created_by,created_at)
		SELECT $1,$2,$3,100,'USD','2021-01-01','2021-02-01',FALSE,1,'',$4,'2021-01-01T00:00:00Z' FROM seq`, owner.WorkspaceID, supplier.ID, category.ID, actor.UserID); err != nil {
		t.Fatalf("insert filtered payables: %v", err)
	}
	var supportedID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO finance_payables(workspace_id,supplier_id,category_id,amount_minor,currency,effective_on,due_on,canceled,revision,classification,created_by,created_at)
		VALUES($1,$2,$3,100,'USD','2021-01-02','2021-02-02',FALSE,1,'fixed',$4,'2021-01-02T00:00:00Z') RETURNING id`, owner.WorkspaceID, supplier.ID, category.ID, actor.UserID).Scan(&supportedID); err != nil {
		t.Fatalf("insert supported payable: %v", err)
	}
	supported, err := service.ReportView(ctx, actor, owner.WorkspaceID, ReportExpenses, ReportRequest{Support: "supported"})
	if err != nil || len(supported.Rows) != 1 || supported.Rows[0][2] != strconvFormat(supportedID) || supported.Rows[0][9] != "1.00" {
		t.Fatalf("supported row beyond filtered prefix: %+v %v", supported, err)
	}
	if _, err = service.ReportView(ctx, actor, owner.WorkspaceID, ReportExpenses, ReportRequest{}); !errors.Is(err, reporting.ErrTooManyRows) {
		t.Fatalf("over-limit report error: %v", err)
	}
}

func strconvFormat(value int64) string {
	return strconv.FormatInt(value, 10)
}
