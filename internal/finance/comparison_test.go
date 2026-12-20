package finance_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestComparisonSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testComparison(t, db, config.SQLite)
}

func TestComparisonPostgres(t *testing.T) {
	testComparison(t, testdb.Postgres(t), config.Postgres)
}

func stockRevision(t *testing.T, db *sql.DB, workspace identity.WorkspaceID, entry catalog.EntryID) int64 {
	t.Helper()
	var revision int64
	if err := db.QueryRow(`SELECT revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2`, workspace, entry).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	return revision
}

func testComparison(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "comparison@example.com", Password: "long-enough-password", WorkspaceName: "Comparison"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	workspace := owner.WorkspaceID
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := finance.NewService(db, auth)
	inv := inventory.NewService(db, auth)
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, workspace, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.Create(ctx, actor, workspace, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "5000.00", Locale: "en", OpeningOn: "2024-01-01", OpeningReference: "Opening statement", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := s.CreateSupplier(ctx, actor, workspace, finance.SupplierInput{Name: "Fixture supplier"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.CreateCard(ctx, actor, workspace, finance.CardCreateInput{Name: "Fixture card", Currency: "USD", Amount: "0.00", Locale: "en", OpeningOn: "2024-01-01", Reference: "Opening statement", Reason: "Opening liability", OperationKey: "card", Attested: true})
	if err != nil {
		t.Fatal(err)
	}

	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Fixture stock') RETURNING id`, workspace).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	var priceID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','3680.00','USD','Default','') RETURNING id`, entry).Scan(&priceID); err != nil {
		t.Fatal(err)
	}
	if _, err = inv.Enable(ctx, actor, workspace, entry, inventory.EnableInput{Unit: "units", Quantity: 0, EffectiveOn: "2024-01-01", OperationKey: "stock-enable"}); err != nil {
		t.Fatal(err)
	}
	// Inventory purchase is an asset, not recognized supplier expense; its later
	// payment is actual cash out.
	purchase, err := inv.Purchase(ctx, actor, workspace, entry, inventory.PurchaseInput{Quantity: 10, UnitCost: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-01", DueOn: "2024-02-28", Reason: "Inventory purchase", Reference: "PO-1", SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: stockRevision(t, db, workspace, entry), OperationKey: "purchase"})
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err := s.Get(ctx, actor, workspace, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PayPayable(ctx, actor, workspace, finance.PayablePaymentInput{PayableID: purchase.PayableID, AccountID: account.ID, Amount: "1000.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-10", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Pay inventory purchase", OperationKey: "pay-inventory", ExpectedOutstandingMinor: "100000", ExpectedAccountBalanceMinor: fmt.Sprint(acc.BalanceMinor), ExpectedAccountRevision: fmt.Sprint(acc.Revision)}); err != nil {
		t.Fatal(err)
	}

	// Non-sale consumption recognizes FIFO cost on its effective date.
	if _, err = inv.Consume(ctx, actor, workspace, entry, inventory.ConsumptionInput{Quantity: 5, EffectiveOn: "2024-02-04", Reason: "Used in service", CategoryID: category.ID.String(), Classification: "variable", ExpectedRevision: stockRevision(t, db, workspace, entry), OperationKey: "consume"}, 0); err != nil {
		t.Fatal(err)
	}
	// One immediate-receipt sale and one unpaid sale: recognized sales 3,760.00
	// and actual receipts 3,680.00.
	if _, err = inv.RecordSale(ctx, actor, workspace, entry, inventory.SaleInput{PriceID: priceID, Quantity: 1, ExpectedRevision: stockRevision(t, db, workspace, entry), ExpectedPriceRevision: 1, AgreedPrice: "3680.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-05", Reason: "Cash sale", OperationKey: "sale-receipt", RecordReceipt: true, AccountID: account.ID, PaymentMethod: "cash", SupportReference: "SALE-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err = inv.RecordSale(ctx, actor, workspace, entry, inventory.SaleInput{PriceID: priceID, Quantity: 1, ExpectedRevision: stockRevision(t, db, workspace, entry), ExpectedPriceRevision: 1, AgreedPrice: "80.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-06", Reason: "Discounted sale", OperationKey: "sale-unpaid"}); err != nil {
		t.Fatal(err)
	}

	// Classified supplier bills; one is card-funded and moves no bank cash.
	createBill := func(amount, date, key, classification string) finance.Payable {
		t.Helper()
		bill, e := s.CreatePayable(ctx, actor, workspace, finance.PayableInput{SupplierID: supplier.ID, Amount: amount, Currency: "USD", Locale: "en", EffectiveOn: date, DueOn: "2024-02-29", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: key})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.ExecContext(ctx, `UPDATE finance_payables SET classification=$1 WHERE workspace_id=$2 AND id=$3`, classification, workspace, bill.ID); e != nil {
			t.Fatal(e)
		}
		return bill
	}
	fixedBill := createBill("900.00", "2024-02-01", "INV-FIXED", "fixed")
	variableBill := createBill("600.00", "2024-02-02", "INV-VARIABLE", "variable")
	cardBill := createBill("400.00", "2024-02-03", "INV-CARD", "fixed")
	pay := func(bill finance.Payable, amount, outstanding, date, key string) {
		t.Helper()
		acc, _, e := s.Get(ctx, actor, workspace, account.ID)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.PayPayable(ctx, actor, workspace, finance.PayablePaymentInput{PayableID: bill.ID, AccountID: account.ID, Amount: amount, Currency: "USD", Locale: "en", EffectiveOn: date, CategoryID: category.ID.String(), MethodID: "cash", Reason: "Historical payment", OperationKey: key, ExpectedOutstandingMinor: outstanding, ExpectedAccountBalanceMinor: fmt.Sprint(acc.BalanceMinor), ExpectedAccountRevision: fmt.Sprint(acc.Revision)}); e != nil {
			t.Fatal(e)
		}
	}
	pay(fixedBill, "800.00", "90000", "2024-02-15", "pay-fixed")
	pay(variableBill, "400.00", "60000", "2024-02-16", "pay-variable")

	cardNow, _, err := s.GetCard(ctx, actor, workspace, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PurchasePayableWithCard(ctx, actor, workspace, finance.CardPayablePurchaseInput{PayableID: cardBill.ID, CardID: card.ID, Amount: "400.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-03", Reference: "CARD-PURCHASE", Reason: "Card-funded expense", OperationKey: "card-purchase", ExpectedOutstandingMinor: "40000", ExpectedCardRevision: cardNow.Revision}); err != nil {
		t.Fatal(err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, workspace, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmCardStatement(ctx, actor, workspace, card.ID, finance.CardStatementInput{StatementOn: "2024-02-10", IssuerBalance: "480.00", AvailableCredit: "1000.00", AnnualRate: "12", MinimumPayment: "10.00", DueOn: "2024-03-01", Reference: "Statement 2024-02-10", AdjustmentType: "fee", CategoryID: int64(category.ID), Classification: "fixed", Reason: "Card fee", OperationKey: "card-statement", Locale: "en", Revision: cardNow.Revision}); err != nil {
		t.Fatal(err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, workspace, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err = s.Get(ctx, actor, workspace, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PayCard(ctx, actor, workspace, card.ID, finance.CardPaymentInput{AccountID: int64(account.ID), Amount: "250.00", Locale: "en", EffectiveOn: "2024-02-20", Reference: "CARD-PAYMENT", Reason: "Historical card payment", OperationKey: "card-payment", ExpectedAccountBalanceMinor: fmt.Sprint(acc.BalanceMinor), ExpectedAccountRevision: fmt.Sprint(acc.Revision), Revision: cardNow.Revision}); err != nil {
		t.Fatal(err)
	}

	report, err := s.Comparison(ctx, actor, workspace, "month", "", "2024-02-29", "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "available" || report.Start != "2024-02-01" || report.End != "2024-02-29" || len(report.Currencies) != 1 {
		t.Fatalf("comparison report: %+v", report)
	}
	group := report.Currencies[0]
	if group.Currency != "USD" || group.Decimals != 2 {
		t.Fatalf("currency group: %+v", group)
	}
	recognized := group.Recognized
	if recognized.Sales.AmountMinor != 376000 || recognized.FixedExpenses.AmountMinor != 138000 || recognized.VariableExpenses.AmountMinor != 110000 || recognized.OtherCosts.AmountMinor != 20000 || recognized.TotalExpenses.AmountMinor != 268000 || recognized.OperatingResult.AmountMinor != 108000 {
		t.Fatalf("recognized results: %+v", recognized)
	}
	if len(recognized.Sales.Sources) != 2 || len(recognized.FixedExpenses.Sources) != 3 || len(recognized.VariableExpenses.Sources) != 2 || len(recognized.OtherCosts.Sources) != 2 {
		t.Fatalf("recognized sources: %+v %+v %+v %+v", recognized.Sales.Sources, recognized.FixedExpenses.Sources, recognized.VariableExpenses.Sources, recognized.OtherCosts.Sources)
	}
	cash := group.CashFlow
	if cash.Receipts.AmountMinor != 368000 || cash.Payments.AmountMinor != -245000 || cash.Net.AmountMinor != 123000 {
		t.Fatalf("cash flow: %+v", cash)
	}
	if len(cash.Receipts.Sources) != 1 || len(cash.Payments.Sources) != 4 || len(cash.Net.Sources) != 5 {
		t.Fatalf("cash sources: %+v %+v", cash.Receipts.Sources, cash.Payments.Sources)
	}
	// Cash movement excludes transfers and opening balances; recorded sources link to account movements.
	for _, source := range cash.Receipts.Sources {
		if source.Kind != "direct" || source.AccountID != account.ID.String() || source.MovementID == "" {
			t.Fatalf("receipt source: %+v", source)
		}
	}
	for _, source := range cash.Payments.Sources {
		if source.AccountID != account.ID.String() || source.MovementID == "" || source.AmountMinor >= 0 {
			t.Fatalf("payment source: %+v", source)
		}
	}
	// The card-funded bill is recognized without an immediate bank payment.
	var cardPaymentSeen bool
	for _, source := range cash.Payments.Sources {
		if source.Kind == "card_payment" {
			cardPaymentSeen = true
		}
	}
	if !cardPaymentSeen {
		t.Fatalf("missing card payment cash source: %+v", cash.Payments.Sources)
	}
	// Currency filtering keeps the requested empty currency and rejects unknown codes.
	filtered, err := s.Comparison(ctx, actor, workspace, "month", "", "2024-02-29", "usd")
	if err != nil || filtered.Currency != "USD" || len(filtered.Currencies) != 1 || filtered.Currencies[0].Recognized.Sales.AmountMinor != 376000 {
		t.Fatalf("currency filter: %+v %v", filtered, err)
	}
	if _, err = s.Comparison(ctx, actor, workspace, "month", "", "2024-02-29", "ZZZ"); !errors.Is(err, finance.ErrInvalidInput) {
		t.Fatalf("unknown currency: %v", err)
	}
	// Empty period is available with no currencies, or one zeroed filtered group.
	empty, err := s.Comparison(ctx, actor, workspace, "month", "", "2024-01-31", "")
	if err != nil || empty.Status != "available" || len(empty.Currencies) != 0 {
		t.Fatalf("empty period: %+v %v", empty, err)
	}
	emptyFiltered, err := s.Comparison(ctx, actor, workspace, "month", "", "2024-01-31", "USD")
	if err != nil || len(emptyFiltered.Currencies) != 1 || emptyFiltered.Currencies[0].Recognized.Sales.AmountMinor != 0 || len(emptyFiltered.Currencies[0].Recognized.Sales.Sources) != 0 {
		t.Fatalf("empty filtered period: %+v %v", emptyFiltered, err)
	}
	for _, tc := range []struct{ period, start, end string }{{"day", "", "2024-02-29"}, {"seven", "", "2024-02-29"}, {"fifteen", "", "2024-02-29"}, {"custom", "2024-02-02", "2024-02-04"}} {
		got, e := s.Comparison(ctx, actor, workspace, tc.period, tc.start, tc.end, "")
		if e != nil || got.Status != "available" {
			t.Fatalf("period %+v: %+v %v", tc, got, e)
		}
	}
	for _, tc := range []struct{ period, start, end string }{{"custom", "2024-02-05", "2024-02-04"}, {"custom", "2024-02-30", "2024-03-01"}, {"unknown", "", "2024-02-29"}} {
		if _, e := s.Comparison(ctx, actor, workspace, tc.period, tc.start, tc.end, ""); !errors.Is(e, finance.ErrInvalidInput) {
			t.Fatalf("invalid range %+v: %v", tc, e)
		}
	}

	// Reversal effective after the period does not restate February; its March
	// report shows the compensating sale and receipt at the correction date once.
	saleHistory, err := inv.SaleHistory(ctx, actor, workspace, entry)
	if err != nil || len(saleHistory) != 2 {
		t.Fatalf("sale history: %+v %v", saleHistory, err)
	}
	var receiptSale inventory.Sale
	for _, sale := range saleHistory {
		if sale.HasReceipt {
			receiptSale = sale
		}
	}
	if receiptSale.ID == 0 {
		t.Fatal("missing receipt sale")
	}
	if _, err = inv.CorrectSale(ctx, actor, workspace, entry, receiptSale.ID, inventory.SaleCorrectionInput{EffectiveOn: "2024-03-05", Reason: "Customer return", OperationKey: "sale-correction", ExpectedRevision: stockRevision(t, db, workspace, entry)}); err != nil {
		t.Fatal(err)
	}
	february, err := s.Comparison(ctx, actor, workspace, "custom", "2024-02-01", "2024-02-29", "")
	if err != nil || len(february.Currencies) != 1 || february.Currencies[0].Recognized.Sales.AmountMinor != 376000 || february.Currencies[0].CashFlow.Net.AmountMinor != 123000 {
		t.Fatalf("february restated by later correction: %+v %v", february, err)
	}
	march, err := s.Comparison(ctx, actor, workspace, "custom", "2024-03-01", "2024-03-31", "")
	if err != nil || len(march.Currencies) != 1 || march.Currencies[0].Recognized.Sales.AmountMinor != -368000 || march.Currencies[0].Recognized.OtherCosts.AmountMinor != -10000 || march.Currencies[0].CashFlow.Receipts.AmountMinor != 0 || march.Currencies[0].CashFlow.Payments.AmountMinor != -368000 || march.Currencies[0].CashFlow.Net.AmountMinor != -368000 {
		t.Fatalf("march reversal: %+v %v", march, err)
	}

	// Restricted access suppresses every total and source amount.
	var readerID identity.UserID
	var memberID identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('comparison-reader@example.com','2020-01-01') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01') RETURNING id`, workspace, readerID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'comparison-reader',1,'Comparison reader','[]',$2)`, workspace, `[{"Permission":"finance_accounts:read"},{"Permission":"currencies:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'comparison-reader')`, workspace, memberID); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: workspace, AuthMethod: "test"}
	restricted, err := s.Comparison(ctx, reader, workspace, "month", "", "2024-02-29", "")
	if err != nil || restricted.Status != "restricted" || len(restricted.Currencies) != 0 {
		t.Fatalf("restricted comparison: %+v %v", restricted, err)
	}
}
