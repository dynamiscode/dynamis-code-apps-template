package inventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestSaleReceiptSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testSaleReceipt(t, db, config.SQLite)
}
func TestSaleReceiptPostgres(t *testing.T) { testSaleReceipt(t, testdb.Postgres(t), config.Postgres) }

func testSaleReceipt(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "sale-receipt-test@example.com", Password: "long-enough-password", WorkspaceName: "Sale receipt"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	fs := finance.NewService(db, auth)
	account, err := fs.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Cash", Currency: "USD", OpeningAmount: "10.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "sale-account"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = transactions.NewService(db, auth).ListMethods(ctx, actor, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Sale item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	var price int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','5.00','USD','Default','') RETURNING id`, entry).Scan(&price); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 10, EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: 10, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 10), UnitCost: "2.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "cost-lot", Attested: true, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	stockNow := func() Stock {
		t.Helper()
		value, _, e := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if e != nil {
			t.Fatal(e)
		}
		return value
	}
	before := stockNow()
	if before.Quantity != 10 || before.Revision != 2 {
		t.Fatalf("opening stock: %+v", before)
	}
	previewInput := SaleInput{PriceID: price, Quantity: 1, ExpectedRevision: before.Revision, ExpectedPriceRevision: 1, AgreedPrice: "5.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-02-01", Reason: "Counter sale", RecordReceipt: true, AccountID: account.ID, PaymentMethod: "cash", SupportReference: "Receipt 42"}
	preview, err := s.PreviewSale(ctx, actor, owner.WorkspaceID, entry, previewInput)
	if err != nil || preview.TotalMinor != 500 || len(preview.CostAmounts) != 1 || preview.CostAmounts[0].AmountMinor != 200 || preview.MarginMinor == nil || *preview.MarginMinor != 300 || preview.Stock.Quantity != 9 || preview.Receipt == nil || preview.Receipt.AccountName != "Cash" || preview.Receipt.AmountMinor != 500 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	var salesBefore, receiptsBefore, directBefore, accountMovementsBefore, transactionsBefore int
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1),(SELECT COUNT(*) FROM inventory_sale_receipts WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_direct_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1)`, owner.WorkspaceID).Scan(&salesBefore, &receiptsBefore, &directBefore, &accountMovementsBefore, &transactionsBefore); err != nil {
		t.Fatal(err)
	}
	if salesBefore != 0 || receiptsBefore != 0 || directBefore != 0 || accountMovementsBefore != 1 || transactionsBefore != 0 {
		t.Fatalf("preview changed records: sales=%d receipts=%d direct=%d movements=%d transactions=%d", salesBefore, receiptsBefore, directBefore, accountMovementsBefore, transactionsBefore)
	}
	paidInput := previewInput
	paidInput.OperationKey = "sale-paid"
	paid, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, paidInput)
	if err != nil || paid.TotalMinor != 500 || paid.MarginMinor == nil || *paid.MarginMinor != 300 || paid.Stock.Quantity != 9 || !paid.HasReceipt || paid.Receipt == nil || paid.Receipt.AmountMinor != 500 || paid.Receipt.AccountID != account.ID || paid.Receipt.AccountName != "Cash" || paid.Receipt.SupportReference != "Receipt 42" || paid.Receipt.TransactionID == 0 || paid.Receipt.DirectID == 0 {
		t.Fatalf("paid sale: %+v %v", paid, err)
	}
	var salesCount, receiptCount, directCount, movementCount, transactionCount int
	var balance int64
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1),(SELECT COUNT(*) FROM inventory_sale_receipts WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_direct_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1),(SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2)`, owner.WorkspaceID, account.ID).Scan(&salesCount, &receiptCount, &directCount, &movementCount, &transactionCount, &balance); err != nil {
		t.Fatal(err)
	}
	if salesCount != 1 || receiptCount != 1 || directCount != 1 || movementCount != 2 || transactionCount != 1 || balance != 1500 {
		t.Fatalf("paid sale records: sales=%d receipts=%d direct=%d movements=%d transactions=%d balance=%d", salesCount, receiptCount, directCount, movementCount, transactionCount, balance)
	}
	replay, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, paidInput)
	if err != nil || replay.ID != paid.ID || replay.Receipt == nil || replay.Receipt.ID != paid.Receipt.ID || replay.Stock.Quantity != 9 {
		t.Fatalf("paid replay: %+v %v", replay, err)
	}
	changed := paidInput
	changed.Quantity = 2
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	unpaidInput := paidInput
	unpaidInput.AgreedPrice = "4.00"
	unpaidInput.EffectiveOn = "2020-02-02"
	unpaidInput.Reason = "Agreed discount"
	unpaidInput.OperationKey = "sale-unpaid"
	unpaidInput.RecordReceipt = false
	unpaidInput.AccountID = 0
	unpaidInput.PaymentMethod = ""
	unpaidInput.SupportReference = "Order 7"
	unpaidInput.ExpectedRevision = stockNow().Revision
	unpaid, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, unpaidInput)
	if err != nil || unpaid.TotalMinor != 400 || unpaid.MarginMinor == nil || *unpaid.MarginMinor != 200 || unpaid.Stock.Quantity != 8 || unpaid.HasReceipt || unpaid.Receipt != nil || unpaid.SupportReference != "Order 7" {
		t.Fatalf("unpaid sale: %+v %v", unpaid, err)
	}
	zeroInput := paidInput
	zeroInput.AgreedPrice = "0.00"
	zeroInput.EffectiveOn = "2020-02-03"
	zeroInput.Reason = "Complimentary"
	zeroInput.OperationKey = "sale-zero"
	zeroInput.RecordReceipt = true
	zeroInput.AccountID = account.ID
	zeroInput.PaymentMethod = "cash"
	zeroInput.SupportReference = ""
	zeroInput.ExpectedRevision = stockNow().Revision
	free, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, zeroInput)
	if err != nil || free.TotalMinor != 0 || free.MarginMinor == nil || *free.MarginMinor != -200 || free.Stock.Quantity != 7 || free.HasReceipt || free.Receipt != nil {
		t.Fatalf("zero-price sale: %+v %v", free, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1),(SELECT COUNT(*) FROM inventory_sale_receipts WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_direct_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1)`, owner.WorkspaceID).Scan(&salesCount, &receiptCount, &directCount, &movementCount, &transactionCount); err != nil {
		t.Fatal(err)
	}
	if salesCount != 3 || receiptCount != 1 || directCount != 1 || movementCount != 2 || transactionCount != 1 {
		t.Fatalf("unpaid/zero created finance records: sales=%d receipts=%d direct=%d movements=%d transactions=%d", salesCount, receiptCount, directCount, movementCount, transactionCount)
	}
	duplicate := paidInput
	duplicate.EffectiveOn = "2020-02-04"
	duplicate.OperationKey = "sale-duplicate-reference"
	duplicate.ExpectedRevision = stockNow().Revision
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, duplicate); !errors.Is(err, finance.ErrInvalidInput) {
		t.Fatalf("duplicate support reference: %v", err)
	}
	if stockNow().Quantity != 7 {
		t.Fatalf("duplicate reference changed stock: %d", stockNow().Quantity)
	}
	oversell := paidInput
	oversell.Quantity = 8
	oversell.EffectiveOn = "2020-02-05"
	oversell.OperationKey = "sale-oversell"
	oversell.ExpectedRevision = stockNow().Revision
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, oversell); !errors.Is(err, ErrConflict) {
		t.Fatalf("oversell: %v", err)
	}
	if stockNow().Quantity != 7 {
		t.Fatalf("oversell changed stock: %d", stockNow().Quantity)
	}

	var readerID identity.UserID
	var memberID identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,'2020-01-01T00:00:00Z') RETURNING id`, "sale-receipt-reader@example.com").Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01T00:00:00Z') RETURNING id`, owner.WorkspaceID, readerID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'sale-receipt-reader',1,'Sale reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"inventory:read"},{"Permission":"inventory:update"},{"Permission":"catalog_entries:read"},{"Permission":"prices:read"},{"Permission":"currencies:read"},{"Permission":"members:read"},{"Permission":"exports:create"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'sale-receipt-reader')`, owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if canSell, err := s.CanSell(ctx, reader, owner.WorkspaceID); err != nil || !canSell {
		t.Fatalf("reader can sell: %v %v", canSell, err)
	}
	if canReceipt, err := s.CanReceipt(ctx, reader, owner.WorkspaceID); err != nil || canReceipt {
		t.Fatalf("reader can receipt: %v %v", canReceipt, err)
	}
	if canReceipt, err := s.CanReceipt(ctx, actor, owner.WorkspaceID); err != nil || !canReceipt {
		t.Fatalf("owner can receipt: %v %v", canReceipt, err)
	}
	history, err := s.SaleHistory(ctx, reader, owner.WorkspaceID, entry)
	if err != nil || len(history) != 3 {
		t.Fatalf("reader history: %+v %v", history, err)
	}
	foundPaid := false
	for _, sale := range history {
		if sale.ID == paid.ID {
			foundPaid = sale.HasReceipt && sale.Receipt == nil && len(sale.CostAmounts) == 1 && sale.CostAmounts[0].AmountMinor == 200 && sale.MarginMinor != nil && *sale.MarginMinor == 300
		}
	}
	if !foundPaid {
		t.Fatalf("reader history exposed receipt or lost cost: %+v", history)
	}
	deniedPaid := paidInput
	deniedPaid.EffectiveOn = "2020-02-06"
	deniedPaid.OperationKey = "reader-paid"
	deniedPaid.ExpectedRevision = stockNow().Revision
	if _, err = s.RecordSale(ctx, reader, owner.WorkspaceID, entry, deniedPaid); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader paid sale: %v", err)
	}
	readerUnpaid := unpaidInput
	readerUnpaid.Quantity = 1
	readerUnpaid.AgreedPrice = "5.00"
	readerUnpaid.EffectiveOn = "2020-02-06"
	readerUnpaid.Reason = "Reader sale"
	readerUnpaid.OperationKey = "reader-unpaid"
	readerUnpaid.ExpectedRevision = stockNow().Revision
	if sale, err := s.RecordSale(ctx, reader, owner.WorkspaceID, entry, readerUnpaid); err != nil || sale.Stock.Quantity != 6 || sale.Receipt != nil {
		t.Fatalf("reader unpaid sale: %+v %v", sale, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err := s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000)
	if err != nil || sections == nil || count == 0 {
		t.Fatalf("owner sale export: %v %d %v", sections, count, err)
	}
	raw, err := json.Marshal(sections)
	if err != nil || !strings.Contains(string(raw), `"inventorySaleReceipts"`) || !strings.Contains(string(raw), `"inventorySaleCosts"`) || !strings.Contains(string(raw), `"Receipt 42"`) || !strings.Contains(string(raw), `"Order 7"`) {
		t.Fatalf("sale export content: %s %v", raw, err)
	}
	if _, _, err = s.ExportSection(ctx, tx, reader, owner.WorkspaceID, 1000); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader sale export: %v", err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	corrected, err := s.CorrectSale(ctx, actor, owner.WorkspaceID, entry, paid.ID, SaleCorrectionInput{EffectiveOn: "2020-02-10", Reason: "Customer return", OperationKey: "correct-paid", ExpectedRevision: stockNow().Revision})
	if err != nil || corrected.CorrectionOf != paid.ID || corrected.Stock.Quantity != 7 || corrected.Receipt == nil || corrected.Receipt.AmountMinor != -500 || corrected.Receipt.CorrectionOf != paid.Receipt.ID || corrected.Receipt.AccountID != account.ID || corrected.Receipt.MovementID == paid.Receipt.MovementID || corrected.Receipt.TransactionID != paid.Receipt.TransactionID {
		t.Fatalf("receipt correction: %+v %v", corrected, err)
	}
	correctionReplay, err := s.CorrectSale(ctx, actor, owner.WorkspaceID, entry, paid.ID, SaleCorrectionInput{EffectiveOn: "2020-02-10", Reason: "Customer return", OperationKey: "correct-paid", ExpectedRevision: corrected.Stock.Revision - 1})
	if err != nil || correctionReplay.ID != corrected.ID || correctionReplay.Receipt == nil || correctionReplay.Receipt.ID != corrected.Receipt.ID {
		t.Fatalf("correction replay: %+v %v", correctionReplay, err)
	}
	if _, err = s.CorrectSale(ctx, actor, owner.WorkspaceID, entry, paid.ID, SaleCorrectionInput{EffectiveOn: "2020-02-11", Reason: "Again", OperationKey: "correct-paid-again", ExpectedRevision: stockNow().Revision}); !errors.Is(err, ErrConflict) {
		t.Fatalf("second correction: %v", err)
	}
	var correctionMovements, correctionTransactionCount int
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2),(SELECT COUNT(*) FROM transactions_entry_corrections WHERE workspace_id=$1),(SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1)`, owner.WorkspaceID, account.ID).Scan(&correctionMovements, &correctionTransactionCount, &transactionsBefore); err != nil {
		t.Fatal(err)
	}
	if correctionMovements != 3 || correctionTransactionCount != 1 || transactionsBefore != 1 {
		t.Fatalf("correction finance records: movements=%d corrections=%d transactions=%d", correctionMovements, correctionTransactionCount, transactionsBefore)
	}
	if err = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2`, owner.WorkspaceID, account.ID).Scan(&balance); err != nil || balance != 1000 {
		t.Fatalf("corrected balance: %d %v", balance, err)
	}
	correctedUnpaid, err := s.CorrectSale(ctx, actor, owner.WorkspaceID, entry, unpaid.ID, SaleCorrectionInput{EffectiveOn: "2020-02-12", Reason: "Unpaid return", OperationKey: "correct-unpaid", ExpectedRevision: stockNow().Revision})
	if err != nil || correctedUnpaid.CorrectionOf != unpaid.ID || correctedUnpaid.Receipt != nil || correctedUnpaid.HasReceipt || correctedUnpaid.Stock.Quantity != 8 {
		t.Fatalf("unpaid correction: %+v %v", correctedUnpaid, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_sale_receipts WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_direct_movements WHERE workspace_id=$1),(SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1)`, owner.WorkspaceID).Scan(&receiptCount, &directCount, &correctionTransactionCount); err != nil {
		t.Fatal(err)
	}
	if receiptCount != 2 || directCount != 2 || correctionTransactionCount != 1 {
		t.Fatalf("unpaid correction created finance records: receipts=%d direct=%d transactions=%d", receiptCount, directCount, correctionTransactionCount)
	}

	testSaleReceiptRace(t, ctx, db, auth, owner, actor, s)
	testSaleReceiptReversalFunds(t, ctx, db, auth, owner, actor, s)
}

func testSaleReceiptRace(t *testing.T, ctx context.Context, db *sql.DB, auth *identity.Service, owner identity.BootstrapResult, actor identity.Principal, s *Service) {
	t.Helper()
	fs := finance.NewService(db, auth)
	account, err := fs.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Race cash", Currency: "USD", OpeningAmount: "0.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "race-account"})
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Last unit') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	var price int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','5.00','USD','Default','') RETURNING id`, entry).Scan(&price); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "race-opening"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: 1, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 1), UnitCost: "2.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "race-cost", Attested: true, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	stock, _, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"race-sale-one", "race-sale-two"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			<-start
			_, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, SaleInput{PriceID: price, Quantity: 1, ExpectedRevision: stock.Revision, ExpectedPriceRevision: 1, AgreedPrice: "5.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-02-01", Reason: "Last unit", OperationKey: key, RecordReceipt: true, AccountID: account.ID, PaymentMethod: "cash"})
			results <- err
		}(key)
	}
	close(start)
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrConflict):
			conflicts++
		default:
			t.Fatalf("last-unit race: %v", err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("last-unit race: %d successes %d conflicts", success, conflicts)
	}
	stock, _, err = s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || stock.Quantity != 0 {
		t.Fatalf("race stock: %+v %v", stock, err)
	}
	var sales, receipts, direct, transactionsCount int
	var balance int64
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1 AND entry_id=$2),(SELECT COUNT(*) FROM inventory_sale_receipts r JOIN inventory_sales s ON s.workspace_id=r.workspace_id AND s.id=r.sale_id WHERE s.workspace_id=$1 AND s.entry_id=$2),(SELECT COUNT(*) FROM finance_direct_movements WHERE workspace_id=$1 AND account_id=$3),(SELECT COUNT(DISTINCT d.transaction_id) FROM finance_direct_movements d WHERE d.workspace_id=$1 AND d.account_id=$3),(SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2)`, owner.WorkspaceID, entry, account.ID).Scan(&sales, &receipts, &direct, &transactionsCount, &balance); err != nil {
		t.Fatal(err)
	}
	if sales != 1 || receipts != 1 || direct != 1 || transactionsCount != 1 || balance != 500 {
		t.Fatalf("race records: sales=%d receipts=%d direct=%d transactions=%d balance=%d", sales, receipts, direct, transactionsCount, balance)
	}
}

func testSaleReceiptReversalFunds(t *testing.T, ctx context.Context, db *sql.DB, auth *identity.Service, owner identity.BootstrapResult, actor identity.Principal, s *Service) {
	t.Helper()
	fs := finance.NewService(db, auth)
	account, err := fs.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Empty cash", Currency: "USD", OpeningAmount: "0.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "empty-account"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Spend", false)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Reversal item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	var price int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','5.00','USD','Default','') RETURNING id`, entry).Scan(&price); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "reversal-opening"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: 1, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 1), UnitCost: "2.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "reversal-cost", Attested: true, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	stock, _, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil {
		t.Fatal(err)
	}
	sale, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, SaleInput{PriceID: price, Quantity: 1, ExpectedRevision: stock.Revision, ExpectedPriceRevision: 1, AgreedPrice: "5.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-02-01", Reason: "Cash sale", OperationKey: "reversal-sale", RecordReceipt: true, AccountID: account.ID, PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fs.RecordDirect(ctx, actor, owner.WorkspaceID, finance.DirectInput{AccountID: account.ID, Direction: "out", Amount: "5.00", Locale: "en", EffectiveOn: "2020-02-02", Description: "Drained", CategoryID: &category.ID, PaymentMethod: "cash", OperationKey: "drain", ExpectedBalanceMinor: "500", ExpectedRevision: "2"}); err != nil {
		t.Fatal(err)
	}
	before, _, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CorrectSale(ctx, actor, owner.WorkspaceID, entry, sale.ID, SaleCorrectionInput{EffectiveOn: "2020-02-03", Reason: "Return", OperationKey: "reversal-correct", ExpectedRevision: before.Revision}); !errors.Is(err, finance.ErrInsufficientFunds) {
		t.Fatalf("reversal without funds: %v", err)
	}
	after, _, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || after.Quantity != before.Quantity || after.Revision != before.Revision {
		t.Fatalf("failed reversal changed stock: before=%+v after=%+v %v", before, after, err)
	}
	var sales, receipts, transactionsCount int
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1 AND entry_id=$2),(SELECT COUNT(*) FROM inventory_sale_receipts r JOIN inventory_sales s ON s.workspace_id=r.workspace_id AND s.id=r.sale_id WHERE s.workspace_id=$1 AND s.entry_id=$2),(SELECT COUNT(DISTINCT d.transaction_id) FROM finance_direct_movements d WHERE d.workspace_id=$1 AND d.account_id=$3)`, owner.WorkspaceID, entry, account.ID).Scan(&sales, &receipts, &transactionsCount); err != nil {
		t.Fatal(err)
	}
	if sales != 1 || receipts != 1 || transactionsCount != 2 {
		t.Fatalf("failed reversal left partial records: sales=%d receipts=%d transactions=%d", sales, receipts, transactionsCount)
	}
}
