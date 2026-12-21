package finance_test

import (
	"context"
	"database/sql"
	"testing"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestComparisonCreditsAndFeesPostgres(t *testing.T) {
	testComparisonCredits(t, testdb.Postgres(t), config.Postgres)
}

func TestComparisonCreditsAndFeesSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testComparisonCredits(t, db, config.SQLite)
}

func testComparisonCredits(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "comparison-credits@example.com", Password: "long-enough-password", WorkspaceName: "Comparison Credits"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	workspace := owner.WorkspaceID
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := finance.NewService(db, auth)
	txs := transactions.NewService(db, auth)
	category, err := txs.ChangeCategory(ctx, actor, workspace, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.Create(ctx, actor, workspace, finance.CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "5000.00", Locale: "en", OpeningOn: "2024-01-01", OpeningReference: "Opening", OperationKey: "credits-account"})
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := s.CreateSupplier(ctx, actor, workspace, finance.SupplierInput{Name: "Credits supplier"})
	if err != nil {
		t.Fatal(err)
	}
	createBill := func(amount, date, classification, key string) finance.Payable {
		t.Helper()
		bill, e := s.CreatePayable(ctx, actor, workspace, finance.PayableInput{SupplierID: supplier.ID, Amount: amount, Currency: "USD", Locale: "en", EffectiveOn: date, DueOn: "2024-02-29", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: key})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.ExecContext(ctx, `UPDATE finance_payables SET classification=$1 WHERE workspace_id=$2 AND id=$3`, classification, workspace, bill.ID); e != nil {
			t.Fatal(e)
		}
		bill, _, e = s.GetPayable(ctx, actor, workspace, bill.ID)
		if e != nil {
			t.Fatal(e)
		}
		return bill
	}
	fixedBill := createBill("100.00", "2024-02-01", "fixed", "bill-fixed")
	if _, err = s.CreditPayable(ctx, actor, workspace, fixedBill.ID, finance.PayableCreditInput{Reference: "SC-1", Amount: "30.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-05", Reason: "Supplier credit", OperationKey: "supplier-credit", ExpectedOutstandingMinor: "10000", Attested: true, ExpectedRevision: fixedBill.Revision}); err != nil {
		t.Fatal(err)
	}
	cardBill := createBill("50.00", "2024-02-02", "fixed", "bill-card")
	card, err := s.CreateCard(ctx, actor, workspace, finance.CardCreateInput{Name: "Card", Currency: "USD", Amount: "0.00", Locale: "en", OpeningOn: "2024-01-01", Reference: "Opening", Reason: "Opening", OperationKey: "credits-card", Attested: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PurchasePayableWithCard(ctx, actor, workspace, finance.CardPayablePurchaseInput{PayableID: cardBill.ID, CardID: card.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-03", Reference: "CP-1", Reason: "Card purchase", OperationKey: "credits-card-purchase", ExpectedOutstandingMinor: "5000", ExpectedCardRevision: card.Revision}); err != nil {
		t.Fatal(err)
	}
	var purchaseID int64
	if err = db.QueryRowContext(ctx, `SELECT id FROM finance_card_payable_purchases WHERE workspace_id=$1 AND payable_id=$2`, workspace, cardBill.ID).Scan(&purchaseID); err != nil {
		t.Fatal(err)
	}
	card, _, err = s.GetCard(ctx, actor, workspace, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreditCardPurchase(ctx, actor, workspace, cardBill.ID, purchaseID, finance.CardPurchaseCreditInput{Amount: "20.00", Locale: "en", EffectiveOn: "2024-02-08", Reference: "CC-1", Reason: "Card purchase credit", OperationKey: "credits-card-credit", ExpectedCreditableMinor: "5000", ExpectedCardRevision: card.Revision}); err != nil {
		t.Fatal(err)
	}

	// Provider settlement fee recognized on settlement date, deposit counted as cash.
	var clientID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2024-01-01','2024-01-01') RETURNING id`, workspace, owner.UserID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	receivable, err := s.CreateReceivable(ctx, actor, workspace, finance.ReceivableInput{ClientID: clientID, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2024-02-01", Reason: "Agreement", OperationKey: "credits-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := s.IdentifyProviderCollection(ctx, actor, workspace, finance.ProviderCollectionInput{ReceivableID: receivable.ID, Amount: "100.00", Currency: "USD", Locale: "en", CollectedOn: "2024-02-01", Provider: "manual", ProviderReference: "COL-1", Reason: "Collection", OperationKey: "credits-collection"})
	if err != nil {
		t.Fatal(err)
	}
	accountNow, _, err := s.Get(ctx, actor, workspace, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SettleProviderCollections(ctx, actor, workspace, finance.ProviderSettlementInput{AccountID: account.ID, ExpectedRevision: accountNow.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2024-02-12", Amount: "98.00", Currency: "USD", Locale: "en", Reference: "DEP-1", Reason: "Deposit", OperationKey: "credits-settlement", Lines: []finance.ProviderSettlementLineInput{{Kind: "fee", Amount: "2.00", CategoryID: category.ID, Classification: "variable", Reference: "fee line"}}}); err != nil {
		t.Fatal(err)
	}

	// Revised supplier bill: period ending before correction_on uses original;
	// later view restates by the bill effective date without duplication.
	revised := createBill("40.00", "2024-02-04", "variable", "bill-revised")
	if _, err = s.CorrectPayable(ctx, actor, workspace, revised.ID, finance.PayableCorrection{Amount: "25.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-02-04", DueOn: "2024-02-29", CorrectionOn: "2024-03-01", Reason: "Revised invoice", OperationKey: "credits-revise", CategoryID: category.ID.String(), ExpectedRevision: revised.Revision}); err != nil {
		t.Fatal(err)
	}

	// Period February with cutoff February 29 sees original revised bill (40) because correction_on is March 1.
	report, err := s.Comparison(ctx, actor, workspace, "month", "", "2024-02-29", "")
	if err != nil || len(report.Currencies) != 1 {
		t.Fatalf("credits report: %+v %v", report, err)
	}
	g := report.Currencies[0]
	if g.Recognized.FixedExpenses.AmountMinor != 10000 || g.Recognized.VariableExpenses.AmountMinor != 4200 || g.Recognized.TotalExpenses.AmountMinor != 14200 || g.Recognized.OperatingResult.AmountMinor != -14200 {
		t.Fatalf("credits recognized: %+v", g.Recognized)
	}
	if len(g.Recognized.FixedExpenses.Sources) != 4 || len(g.Recognized.VariableExpenses.Sources) != 2 {
		t.Fatalf("credits sources: %+v %+v", g.Recognized.FixedExpenses.Sources, g.Recognized.VariableExpenses.Sources)
	}
	if g.CashFlow.Receipts.AmountMinor != 9800 || g.CashFlow.Payments.AmountMinor != 0 || g.CashFlow.Net.AmountMinor != 9800 {
		t.Fatalf("credits cash flow: %+v", g.CashFlow)
	}
	// Later cutoff restates the February bill from 40 to 25 (variable 42 - 15 = 27).
	restated, err := s.Comparison(ctx, actor, workspace, "custom", "2024-02-01", "2024-03-01", "")
	if err != nil || len(restated.Currencies) != 1 || restated.Currencies[0].Recognized.VariableExpenses.AmountMinor != 2700 {
		t.Fatalf("restated comparison: %+v %v", restated, err)
	}
}
