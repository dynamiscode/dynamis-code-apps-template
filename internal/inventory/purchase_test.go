package inventory

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestPurchaseSQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testPurchase(t, db, config.SQLite)
}
func TestPurchasePostgres(t *testing.T) { testPurchase(t, testdb.Postgres(t), config.Postgres) }

func testPurchase(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "inventory-purchase@example.com", Password: "long-enough-password", WorkspaceName: "Purchase"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	fs := finance.NewService(db, auth)
	supplier, err := fs.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	account, err := fs.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Cash", Currency: "USD", OpeningAmount: "10.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "pieces", Quantity: 3, EffectiveOn: "2020-01-01", OperationKey: "stock"}); err != nil {
		t.Fatal(err)
	}
	in := PurchaseInput{Quantity: 2, UnitCost: "1.25", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Backdated", Reference: "Invoice 1", OperationKey: "credit", SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: 1}
	invalid := in
	invalid.DueOn = "2020-12-31"
	if _, err = s.Purchase(ctx, actor, owner.WorkspaceID, entry, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("due date: %v", err)
	}
	invalid = in
	invalid.UnitCost = "1.001"
	if _, err = s.Purchase(ctx, actor, owner.WorkspaceID, entry, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("cost precision: %v", err)
	}
	first, err := s.Purchase(ctx, actor, owner.WorkspaceID, entry, in)
	if err != nil || first.TotalMinor != 250 || first.Stock.Quantity != 5 || first.PayableID == 0 || first.AccountID != 0 || first.AccountMovementID != 0 {
		t.Fatalf("credit: %+v %v", first, err)
	}
	replay, err := s.Purchase(ctx, actor, owner.WorkspaceID, entry, in)
	if err != nil || replay.ID != first.ID || replay.Stock.Quantity != 5 || replay.AccountID != 0 {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	purchaseBill, _, err := fs.GetPayable(ctx, actor, owner.WorkspaceID, first.PayableID)
	if err != nil || !purchaseBill.InventoryPurchase {
		t.Fatalf("inventory payable not marked: %+v %v", purchaseBill, err)
	}
	held, err := fs.CreditPayable(ctx, actor, owner.WorkspaceID, first.PayableID, finance.PayableCreditInput{Reference: "supplier-credit", Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reason: "Backdated", OperationKey: "supplier-credit", ExpectedOutstandingMinor: "250", ExpectedRevision: 1, Attested: true})
	if err != nil || held.OutstandingMinor != 250 {
		t.Fatalf("inventory credit must not reduce bill: %+v %v", held, err)
	}
	credits, err := fs.PayableCredits(ctx, actor, owner.WorkspaceID, first.PayableID)
	if err != nil || len(credits) != 1 || credits[0].Status != "pending_review" {
		t.Fatalf("inventory credit must be held: %+v %v", credits, err)
	}
	var quantity, cost, inventoryMovements, cashMovements int64
	err = db.QueryRowContext(ctx, `SELECT (SELECT SUM(quantity) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2),(SELECT unit_cost_minor FROM inventory_purchase_lots WHERE workspace_id=$1 AND purchase_id=$3),(SELECT COUNT(*) FROM inventory_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1)`, owner.WorkspaceID, entry, first.ID).Scan(&quantity, &cost, &inventoryMovements, &cashMovements)
	if err != nil || quantity != 5 || cost != 125 || inventoryMovements != 2 || cashMovements != 1 {
		t.Fatalf("inventory credit mutated stock, cost, or cash: %d %d %d %d %v", quantity, cost, inventoryMovements, cashMovements, err)
	}
	changed := in
	changed.Quantity++
	if _, err = s.Purchase(ctx, actor, owner.WorkspaceID, entry, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	correction := finance.PayableCorrection{Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", CorrectionOn: "2021-02-01", Reason: "Change", CategoryID: category.ID.String(), OperationKey: "correction", ExpectedRevision: held.Revision}
	if _, err = fs.CorrectPayable(ctx, actor, owner.WorkspaceID, first.PayableID, correction); !errors.Is(err, finance.ErrConflict) {
		t.Fatalf("purchase bill correction: %v", err)
	}
	if _, err = s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: -1, EffectiveOn: "2021-01-02", Reason: "Count", OperationKey: "unsafe-adjustment", ExpectedRevision: 2}); !errors.Is(err, ErrConflict) {
		t.Fatalf("uncosted reduction: %v", err)
	}
	immediate := in
	immediate.Reference = ""
	immediate.DueOn = ""
	immediate.AccountID = account.ID
	immediate.PaymentMethod = "cash"
	immediate.OperationKey = "insufficient"
	immediate.Quantity = 20
	immediate.ExpectedRevision = 2
	if _, err = s.Purchase(ctx, actor, owner.WorkspaceID, entry, immediate); !errors.Is(err, finance.ErrInsufficientFunds) {
		t.Fatalf("insufficient funds: %v", err)
	}
	var purchases, bills, movements int
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_purchases WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_payables WHERE workspace_id=$1),(SELECT COUNT(*) FROM inventory_movements WHERE workspace_id=$1)`, owner.WorkspaceID).Scan(&purchases, &bills, &movements); err != nil {
		t.Fatal(err)
	}
	if purchases != 1 || bills != 1 || movements != 2 {
		t.Fatalf("rollback: purchases=%d bills=%d movements=%d", purchases, bills, movements)
	}
	immediate.Quantity = 2
	immediate.OperationKey = "cash"
	paid, err := s.Purchase(ctx, actor, owner.WorkspaceID, entry, immediate)
	if err != nil || paid.AccountID != account.ID || paid.AccountMovementID == 0 || paid.Stock.Quantity != 7 || paid.Reference != "" {
		t.Fatalf("immediate without reference: %+v %v", paid, err)
	}
	paidReplay, err := s.Purchase(ctx, actor, owner.WorkspaceID, entry, immediate)
	if err != nil || paidReplay.ID != paid.ID || paidReplay.AccountID != account.ID || paidReplay.AccountMovementID != paid.AccountMovementID || paidReplay.TotalMinor != 250 {
		t.Fatalf("paid replay: %+v %v", paidReplay, err)
	}
	historical := immediate
	historical.Quantity = 7
	historical.EffectiveOn = "2020-12-31"
	historical.OperationKey = "historical-insufficient"
	historical.ExpectedRevision = 3
	if _, err = s.Purchase(ctx, actor, owner.WorkspaceID, entry, historical); !errors.Is(err, finance.ErrInsufficientFunds) {
		t.Fatalf("later balance would become negative: %v", err)
	}
	ordinary, err := fs.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Backdated", CategoryID: category.ID.String(), OperationKey: "ordinary-expense"})
	if err != nil {
		t.Fatal(err)
	}
	// Classify all three bills to prove purchase links, not missing classification, exclude inventory.
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET classification='fixed' WHERE workspace_id=$1 AND id IN ($2,$3,$4)`, owner.WorkspaceID, ordinary.ID, first.PayableID, paid.PayableID); err != nil {
		t.Fatal(err)
	}
	checkExpenses := func(date string, payableTotal int64) {
		t.Helper()
		report, e := fs.Report(ctx, actor, owner.WorkspaceID, date)
		if e != nil {
			t.Fatalf("position %s: %v", date, e)
		}
		if len(report.Currencies) != 1 || report.Currencies[0].Payables.AmountMinor != payableTotal || len(report.Currencies[0].Expenses) != 1 {
			t.Fatalf("position %s: %+v", date, report)
		}
		expense := report.Currencies[0].Expenses[0]
		if expense.Classification != "fixed" || expense.RegisteredMinor != 100 || expense.PaidMinor != 0 || expense.OutstandingMinor != 100 || len(expense.Sources) != 1 || expense.Sources[0].ID != strconv.FormatInt(ordinary.ID, 10) {
			t.Fatalf("purchase recognized as expense on %s: %+v", date, expense)
		}
	}
	checkExpenses("2021-01-01", 350)
	history, err := s.PurchaseHistory(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || len(history) != 2 || history[0].ID != paid.ID || history[0].AccountID != account.ID || history[0].SupplierName != "Supplier" || history[1].ID != first.ID || history[1].UnitCostMinor != 125 {
		t.Fatalf("purchase history: %+v %v", history, err)
	}
	outsider := identity.Principal{WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err = s.PurchaseHistory(ctx, outsider, owner.WorkspaceID, entry); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized purchase history: %v", err)
	}
	var balance int64
	if err = db.QueryRowContext(ctx, `SELECT SUM(amount_minor) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2`, owner.WorkspaceID, account.ID).Scan(&balance); err != nil || balance != 750 {
		t.Fatalf("balance: %d %v", balance, err)
	}
	settled, err := fs.PayPayable(ctx, actor, owner.WorkspaceID, finance.PayablePaymentInput{
		PayableID: first.PayableID, AccountID: account.ID, Amount: "2.50", Currency: "USD",
		Locale: "en", EffectiveOn: "2021-01-02", CategoryID: category.ID.String(), MethodID: "cash",
		Reason: "Backdated", OperationKey: "pay-credit", ExpectedOutstandingMinor: "250",
		ExpectedAccountBalanceMinor: "750", ExpectedAccountRevision: "2",
	})
	if err != nil || settled.OutstandingMinor != 0 {
		t.Fatalf("pay credit purchase: %+v %v", settled, err)
	}
	checkExpenses("2021-01-02", 100)
	afterPayment, _, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || afterPayment.Quantity != paid.Stock.Quantity || afterPayment.Revision != paid.Stock.Revision {
		t.Fatalf("stock after bill payment: %+v %v", afterPayment, err)
	}
	var lotQuantity, lotCost int64
	err = db.QueryRowContext(ctx, `SELECT quantity,unit_cost_minor FROM inventory_purchase_lots WHERE workspace_id=$1 AND purchase_id=$2`, owner.WorkspaceID, first.ID).Scan(&lotQuantity, &lotCost)
	if err != nil || lotQuantity != 2 || lotCost != 125 {
		t.Fatalf("lot after bill payment: quantity=%d cost=%d: %v", lotQuantity, lotCost, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT SUM(amount_minor) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2`, owner.WorkspaceID, account.ID).Scan(&balance); err != nil || balance != 500 {
		t.Fatalf("balance after bill payment: %d %v", balance, err)
	}
	race := in
	race.ExpectedRevision = 3
	race.OperationKey = "concurrent"
	start := make(chan struct{})
	results := make(chan struct {
		p   Purchase
		err error
	}, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			p, e := s.Purchase(ctx, actor, owner.WorkspaceID, entry, race)
			results <- struct {
				p   Purchase
				err error
			}{p, e}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var id int64
	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent replay: %v", result.err)
		}
		if id != 0 && id != result.p.ID {
			t.Fatal("duplicate purchase")
		}
		id = result.p.ID
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inventory_purchase_lots WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&purchases); err != nil || purchases != 3 {
		t.Fatalf("lots: %d %v", purchases, err)
	}
	start = make(chan struct{})
	conflicts := make(chan error, 2)
	for _, key := range []string{"race-a", "race-b"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			next := in
			next.ExpectedRevision = 4
			next.OperationKey = key
			<-start
			_, e := s.Purchase(ctx, actor, owner.WorkspaceID, entry, next)
			conflicts <- e
		}(key)
	}
	close(start)
	wg.Wait()
	close(conflicts)
	success, conflict := 0, 0
	for e := range conflicts {
		if e == nil {
			success++
		} else if errors.Is(e, ErrConflict) {
			conflict++
		} else {
			t.Fatalf("concurrent purchase: %v", e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("concurrent outcomes: %d success, %d conflict", success, conflict)
	}
}
