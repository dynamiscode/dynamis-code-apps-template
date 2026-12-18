package finance

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestDirectMovementsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testDirectMovements(t, db, config.SQLite)
}

func TestDirectMovementsPostgres(t *testing.T) {
	testDirectMovements(t, testdb.Postgres(t), config.Postgres)
}

func testDirectMovements(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "direct@example.com", Password: "long-enough-password", WorkspaceName: "Direct"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Expenses", false)
	if err != nil {
		t.Fatal(err)
	}
	account, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "open"})
	if err != nil {
		t.Fatal(err)
	}
	income := DirectInput{AccountID: account.ID, Direction: "in", ReceiptCategory: "Sales", Amount: "20.00", Locale: "en", EffectiveOn: "2021-01-01", Description: "Receipt", Reference: "invoice-a", PaymentMethod: "cash", OperationKey: "income", ExpectedBalanceMinor: "10000", ExpectedRevision: "1"}
	first, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, income)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, income)
	if err != nil || first != replay {
		t.Fatalf("same-key replay: %+v %v", replay, err)
	}
	mismatch := income
	mismatch.Amount = "21.00"
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, mismatch); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	invalid := income
	invalid.Amount, invalid.OperationKey = "1.001", "invalid"
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid precision: %v", err)
	}
	invalid = income
	invalid.ReceiptCategory, invalid.OperationKey = "", "missing-category"
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing receipt category: %v", err)
	}
	invalid.Direction, invalid.ReceiptCategory, invalid.OperationKey = "out", "Sales", "wrong-category"
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("receipt category on expense: %v", err)
	}
	var wg sync.WaitGroup
	var results [2]DirectResult
	var errs [2]error
	start := make(chan struct{})
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			input := DirectInput{AccountID: account.ID, Direction: "out", CategoryID: &category.ID, Amount: "80.00", Locale: "en", EffectiveOn: "2021-02-01", Description: "Expense", PaymentMethod: "cash", OperationKey: []string{"debit-a", "debit-b"}[i], ExpectedBalanceMinor: "12000", ExpectedRevision: "2"}
			results[i], errs[i] = service.RecordDirect(ctx, actor, owner.WorkspaceID, input)
		}(i)
	}
	close(start)
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("concurrent debits: %+v %v", results, errs)
	}
	account, history, err := service.Get(ctx, actor, owner.WorkspaceID, account.ID)
	if err != nil || account.BalanceMinor != 4000 || len(history) != 3 {
		t.Fatalf("account after debit: %+v %+v %v", account, history, err)
	}
	if history[1].TransactionID != first.TransactionID || history[1].ID != first.MovementID || history[1].Category != "Sales" {
		t.Fatalf("receipt linkage: %+v", history[1])
	}
	excess := DirectInput{AccountID: account.ID, Direction: "out", CategoryID: &category.ID, Amount: "41.00", Locale: "en", EffectiveOn: "2021-03-01", Description: "Too much", PaymentMethod: "cash", OperationKey: "excess", ExpectedBalanceMinor: "4000", ExpectedRevision: "3"}
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, excess); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("insufficient funds: %v", err)
	}
	correction := CorrectionInput{AccountID: account.ID, MovementID: first.MovementID, EffectiveOn: "2022-01-01", Reason: "Recorded twice", OperationKey: "correct", ExpectedBalanceMinor: "4000", ExpectedRevision: "3"}
	corrected, err := service.CorrectDirect(ctx, actor, owner.WorkspaceID, correction)
	if err != nil {
		t.Fatal(err)
	}
	again, err := service.CorrectDirect(ctx, actor, owner.WorkspaceID, correction)
	if err != nil || again != corrected || corrected.TransactionID != first.TransactionID {
		t.Fatalf("correction replay: %+v %v", again, err)
	}
	mismatchCorrection := correction
	mismatchCorrection.Reason = "Different"
	if _, err := service.CorrectDirect(ctx, actor, owner.WorkspaceID, mismatchCorrection); !errors.Is(err, ErrConflict) {
		t.Fatalf("correction mismatch: %v", err)
	}
	duplicateReference := income
	duplicateReference.OperationKey = "duplicate-reference"
	duplicateReference.ExpectedRevision = "4"
	duplicateReference.ExpectedBalanceMinor = "2000"
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, duplicateReference); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("duplicate reference: %v", err)
	}
	stale := income
	stale.Reference, stale.OperationKey = "", "stale-review"
	stale.ExpectedBalanceMinor, stale.ExpectedRevision = "2000", "3"
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	account, history, err = service.Get(ctx, actor, owner.WorkspaceID, account.ID)
	if err != nil || account.BalanceMinor != 2000 || len(history) != 4 || !history[1].Corrected || history[3].Reason != "Recorded twice" || history[3].OriginalMovementID != first.MovementID || history[3].Category != "Sales" {
		t.Fatalf("corrected history: %+v %+v %v", account, history, err)
	}
	txns := transactions.NewService(db, auth)
	before, err := txns.Totals(ctx, actor, owner.WorkspaceID, "custom", "2021-01-01", "2021-01-31")
	if err != nil || len(before.Currencies) != 1 || before.Currencies[0].MoneyIn != "2000" {
		t.Fatalf("before correction totals: %+v %v", before, err)
	}
	after, err := txns.Totals(ctx, actor, owner.WorkspaceID, "custom", "2022-01-01", "2022-01-31")
	if err != nil || len(after.Currencies) != 1 || after.Currencies[0].MoneyIn != "-2000" || after.Currencies[0].MoneyOut != "0" {
		t.Fatalf("dated correction totals: %+v %v", after, err)
	}
	if _, err := txns.Update(ctx, actor, owner.WorkspaceID, first.TransactionID, transactions.UpdateInput{ExpectedRevision: 1, Field: "amount", Value: "99.00", Kind: "non_refund", Locale: "en"}); !errors.Is(err, transactions.ErrConflict) {
		t.Fatalf("linked edit: %v", err)
	}
	if _, err := txns.Void(ctx, actor, owner.WorkspaceID, first.TransactionID, "void", "non_refund"); !errors.Is(err, transactions.ErrInvalidInput) {
		t.Fatalf("linked void: %v", err)
	}
	var entries int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&entries); err != nil || entries != 2 {
		t.Fatalf("transaction rollback/linkage: %d %v", entries, err)
	}
	summary, err := txns.Summary(ctx, actor, owner.WorkspaceID, transactions.ListFilter{From: "2022-01-01", To: "2022-01-31"})
	if err != nil || len(summary) != 1 || summary[0].Direction != "in" || summary[0].AmountMinor != -2000 || summary[0].Count != 0 {
		t.Fatalf("dated correction summary: %+v %v", summary, err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	foreign := income
	foreign.OperationKey, foreign.ExpectedRevision = "foreign", "4"
	if _, err := service.RecordDirect(ctx, otherActor, other, foreign); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("foreign account: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspace_members SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, income); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked role replay: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspace_members SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	large, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Large", Currency: "USD", OpeningAmount: "90071992547409.92", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "large"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.RecordDirect(ctx, actor, owner.WorkspaceID, DirectInput{AccountID: large.ID, Direction: "in", ReceiptCategory: "Sales", Amount: "0.01", Locale: "en", EffectiveOn: "2021-01-01", Description: "Exact", PaymentMethod: "cash", OperationKey: "large-income", ExpectedBalanceMinor: "9007199254740992", ExpectedRevision: "1"})
	if err != nil {
		t.Fatalf("large exact amount: %v", err)
	}
	large, _, err = service.Get(ctx, actor, owner.WorkspaceID, large.ID)
	if err != nil || large.BalanceMinor != 9007199254740993 {
		t.Fatalf("large exact balance: %+v %v", large, err)
	}
	cash, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Cash", Currency: "USD", OpeningAmount: "0.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Count", OperationKey: "cash-open"})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, DirectInput{AccountID: cash.ID, Direction: "in", ReceiptCategory: "Sales", Amount: "100.00", Locale: "en", EffectiveOn: "2021-01-01", Description: "Cash", PaymentMethod: "cash", OperationKey: "cash-in", ExpectedBalanceMinor: "0", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.RecordDirect(ctx, actor, owner.WorkspaceID, DirectInput{AccountID: cash.ID, Direction: "out", CategoryID: &category.ID, Amount: "80.00", Locale: "en", EffectiveOn: "2021-02-01", Description: "Cost", PaymentMethod: "cash", OperationKey: "cash-out", ExpectedBalanceMinor: "10000", ExpectedRevision: "2"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.CorrectDirect(ctx, actor, owner.WorkspaceID, CorrectionInput{AccountID: cash.ID, MovementID: receipt.MovementID, EffectiveOn: "2022-01-01", Reason: "Mistake", OperationKey: "cash-correction", ExpectedBalanceMinor: "2000", ExpectedRevision: "3"})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("insufficient correction: %v", err)
	}
	cash, history, err = service.Get(ctx, actor, owner.WorkspaceID, cash.ID)
	if err != nil || cash.BalanceMinor != 2000 || cash.Revision != 3 || len(history) != 3 || history[1].Corrected {
		t.Fatalf("correction rollback: %+v %+v %v", cash, history, err)
	}
	exportTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, _, err := service.ExportSection(ctx, exportTx, actor, owner.WorkspaceID, 100)
	if err != nil {
		exportTx.Rollback()
		t.Fatal(err)
	}
	direct, ok := section["financeDirectMovements"].([]directExport)
	if !ok || len(direct) != 6 || direct[0].ReceiptCategory != "Sales" {
		exportTx.Rollback()
		t.Fatalf("direct export: %#v", section["financeDirectMovements"])
	}
	if err := exportTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := service.Update(ctx, actor, owner.WorkspaceID, account.ID, account.Revision, account.Name, true, "archive-after-correction"); err != nil {
		t.Fatal(err)
	}
	if retried, err := service.RecordDirect(ctx, actor, owner.WorkspaceID, income); err != nil || retried != first {
		t.Fatalf("receipt retry after archive: %+v %v", retried, err)
	}
	if retried, err := service.CorrectDirect(ctx, actor, owner.WorkspaceID, correction); err != nil || retried != corrected {
		t.Fatalf("correction retry after archive: %+v %v", retried, err)
	}
}
