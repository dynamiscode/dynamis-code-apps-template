package finance

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type receiptFixture struct {
	db         *sql.DB
	auth       *identity.Service
	service    *Service
	actor      identity.Principal
	workspace  identity.WorkspaceID
	client     int64
	account    Account
	receivable Receivable
}

func newReceiptFixture(t *testing.T, db *sql.DB, driver config.DatabaseDriver) receiptFixture {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receipts@example.com", Password: "long-enough-password", WorkspaceName: "Receipts"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	account, err := service.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "open"})
	if err != nil {
		t.Fatal(err)
	}
	receivable, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "receivable"})
	if err != nil {
		t.Fatal(err)
	}
	return receiptFixture{db, auth, service, actor, owner.WorkspaceID, client, account, receivable}
}

func (f receiptFixture) input() ReceiptInput {
	return ReceiptInput{ReceivableID: f.receivable.ID, AccountID: f.account.ID, Amount: "40.00", Locale: "en", EffectiveOn: "2021-01-01", PaymentMethod: "cash", Reference: "payment-1", Reason: "Historical receipt", OperationKey: "receipt-1", ExpectedOutstandingMinor: "10000", ExpectedBalanceMinor: "10000", ExpectedRevision: "1"}
}

func TestReceiptsSQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testReceipts(t, newReceiptFixture(t, db, config.SQLite))
}

func TestPartialReceiptReplaySQLite(t *testing.T) {
	ctx := context.Background()
	f := newReceiptFixture(t, testdb.SQLite(t), config.SQLite)
	document, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "80.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "partial"})
	if err != nil {
		t.Fatal(err)
	}
	input := f.input()
	input.ReceivableID, input.Amount, input.ExpectedOutstandingMinor = document.ID, "30.00", "8000"
	for range 2 {
		if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, input); err != nil {
			t.Fatal(err)
		}
	}
	items, err := f.service.ListReceipts(ctx, f.actor, f.workspace, document.ID)
	if err != nil || len(items) != 1 || items[0].AccountID != f.account.ID || items[0].MovementID == 0 {
		t.Fatalf("receipts: %+v %v", items, err)
	}
	partial, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, document.ID, "2021-12-31")
	if err != nil || partial.OutstandingMinor != 5000 || partial.Status != "partial" {
		t.Fatalf("balance: %+v %v", partial, err)
	}
	account, history, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 13000 || len(history) != 2 || history[1].ID != items[0].MovementID || history[1].TransactionID != items[0].TransactionID {
		t.Fatalf("account after replay: %+v %+v %v", account, history, err)
	}
}

func TestReceiptsPostgres(t *testing.T) {
	testReceipts(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func TestReceiptExactLargeAmounts(t *testing.T) {
	ctx := context.Background()
	db := testdb.SQLite(t)
	f := newReceiptFixture(t, db, config.SQLite)
	receivable, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "90071992547409.93", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "large-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	input := f.input()
	input.ReceivableID, input.Amount, input.Reference, input.OperationKey, input.ExpectedOutstandingMinor = receivable.ID, "90071992547409.93", "large-receipt", "large-receipt", "9007199254740993"
	receipt, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, input)
	if err != nil || receipt.AmountMinor != 9007199254740993 {
		t.Fatalf("large receipt: %+v %v", receipt, err)
	}
	encoded, err := json.Marshal(receipt)
	if err != nil || !bytes.Contains(encoded, []byte(`"amountMinor":"9007199254740993"`)) {
		t.Fatalf("large receipt JSON: %s %v", encoded, err)
	}
	paid, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, receivable.ID, "")
	if err != nil || paid.AppliedMinor != 9007199254740993 || paid.OutstandingMinor != 0 {
		t.Fatalf("large balance: %+v %v", paid, err)
	}
	encoded, err = json.Marshal(paid)
	if err != nil || !bytes.Contains(encoded, []byte(`"appliedMinor":"9007199254740993"`)) {
		t.Fatalf("large balance JSON: %s %v", encoded, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := f.service.exportAccounts(ctx, tx, f.actor, f.workspace, 1000)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	encoded, err = json.Marshal(sections)
	if err != nil || !bytes.Contains(encoded, []byte(`"financeReceiptAllocations"`)) || !bytes.Contains(encoded, []byte(`"amountMinor":"9007199254740993"`)) {
		t.Fatalf("large receipt export: %s %v", encoded, err)
	}
}

func TestReceiptCorrectionRejectsChangedOutstanding(t *testing.T) {
	ctx := context.Background()
	db := testdb.SQLite(t)
	f := newReceiptFixture(t, db, config.SQLite)
	first, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, f.input())
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Other", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Other opening", OperationKey: "other-opening"})
	if err != nil {
		t.Fatal(err)
	}
	input := f.input()
	input.AccountID, input.Amount, input.Reference, input.OperationKey, input.ExpectedOutstandingMinor, input.ExpectedBalanceMinor = other.ID, "10.00", "other-receipt", "other-receipt", "6000", "0"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, input); err != nil {
		t.Fatal(err)
	}
	correction := ReceiptCorrection{ReceiptID: first.ID, EffectiveOn: "2022-01-01", Reason: "Mistake", OperationKey: "stale-correction", ExpectedOutstandingMinor: "6000", ExpectedBalanceMinor: "14000", ExpectedRevision: "2"}
	if _, err := f.service.CorrectReceipt(ctx, f.actor, f.workspace, correction); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale correction: %v", err)
	}
}

func TestReceiptAllocationFailureRollsBack(t *testing.T) {
	ctx := context.Background()
	db := testdb.SQLite(t)
	f := newReceiptFixture(t, db, config.SQLite)
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER fail_receipt_allocation BEFORE INSERT ON finance_receipt_allocations BEGIN SELECT RAISE(ABORT, 'allocation failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, f.input()); err == nil {
		t.Fatal("allocation failure accepted")
	}
	account, movements, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 10000 || account.Revision != 1 || len(movements) != 1 {
		t.Fatalf("account after rollback: %+v %+v %v", account, movements, err)
	}
	items, err := f.service.ListReceipts(ctx, f.actor, f.workspace, f.receivable.ID)
	if err != nil || len(items) != 0 {
		t.Fatalf("receipts after rollback: %+v %v", items, err)
	}
	var entries int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, f.workspace).Scan(&entries); err != nil || entries != 0 {
		t.Fatalf("transactions after rollback: %d %v", entries, err)
	}
	if _, err := db.ExecContext(ctx, `DROP TRIGGER fail_receipt_allocation`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, f.input()); err != nil {
		t.Fatalf("retry after rollback: %v", err)
	}
}

func testReceipts(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	input := f.input()
	early := input
	early.EffectiveOn, early.OperationKey = "2019-12-31", "early"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, early); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("receipt before issue date: %v", err)
	}
	unexplained := input
	unexplained.Reason, unexplained.OperationKey = "", "unexplained"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, unexplained); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unexplained backdated receipt: %v", err)
	}
	first, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, input)
	if err != nil || first.ID == 0 || first.AmountMinor != 4000 || first.ReceivableID != f.receivable.ID || first.AccountID != f.account.ID || first.TransactionID == 0 || first.MovementID == 0 {
		t.Fatalf("partial receipt: %+v %v", first, err)
	}
	partial, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, "2021-12-31")
	if err != nil || partial.Status != "partial" || partial.AppliedMinor != 4000 || partial.OutstandingMinor != 6000 {
		t.Fatalf("partial balance: %+v %v", partial, err)
	}
	replay, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, input)
	if err != nil || replay.ID != first.ID || replay.MovementID != first.MovementID || replay.TransactionID != first.TransactionID {
		t.Fatalf("receipt replay: %+v %v", replay, err)
	}
	mismatch := input
	mismatch.Amount = "41.00"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, mismatch); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	duplicate := input
	duplicate.OperationKey, duplicate.ExpectedOutstandingMinor, duplicate.ExpectedBalanceMinor, duplicate.ExpectedRevision = "duplicate", "6000", "14000", "2"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, duplicate); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("duplicate reference: %v", err)
	}
	over := duplicate
	over.Reference, over.OperationKey, over.Amount = "payment-over", "over", "60.01"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, over); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("over-allocation: %v", err)
	}
	stale := duplicate
	stale.Reference, stale.OperationKey, stale.ExpectedBalanceMinor = "payment-stale", "stale", "10000"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale balance: %v", err)
	}
	account, history, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 14000 || len(history) != 2 {
		t.Fatalf("failed receipts changed account: %+v %+v %v", account, history, err)
	}
	items, err := f.service.ListReceipts(ctx, f.actor, f.workspace, f.receivable.ID)
	if err != nil || len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("failed receipts changed history: %+v %v", items, err)
	}
	last := duplicate
	last.Amount, last.Reference, last.OperationKey = "60.00", "payment-2", "receipt-2"
	second, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, last)
	if err != nil || second.AmountMinor != 6000 || second.ID == first.ID {
		t.Fatalf("full receipt: %+v %v", second, err)
	}
	account, history, err = f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 20000 || len(history) != 3 {
		t.Fatalf("settled account: %+v %+v %v", account, history, err)
	}
	paid, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, "2021-12-31")
	if err != nil || paid.Status != "paid" || paid.OutstandingMinor != 0 {
		t.Fatalf("paid balance: %+v %v", paid, err)
	}
	if history[1].ID != first.MovementID || history[1].TransactionID != first.TransactionID || history[2].ID != second.MovementID || history[2].TransactionID != second.TransactionID {
		t.Fatalf("receipt links: %+v", history)
	}
	closed := last
	closed.Reference, closed.OperationKey, closed.Amount, closed.ExpectedOutstandingMinor, closed.ExpectedBalanceMinor, closed.ExpectedRevision = "payment-3", "receipt-3", "0.01", "0", "20000", "3"
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, closed); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("settled over-allocation: %v", err)
	}
	correction := ReceiptCorrection{ReceiptID: first.ID, EffectiveOn: "2022-01-01", Reason: "Recorded twice", OperationKey: "correct-1", ExpectedOutstandingMinor: "0", ExpectedBalanceMinor: "20000", ExpectedRevision: "3"}
	corrected, err := f.service.CorrectReceipt(ctx, f.actor, f.workspace, correction)
	if err != nil || corrected.ID == 0 || corrected.AmountMinor != -4000 || corrected.CorrectionOf == nil || *corrected.CorrectionOf != first.ID {
		t.Fatalf("correction: %+v %v", corrected, err)
	}
	again, err := f.service.CorrectReceipt(ctx, f.actor, f.workspace, correction)
	if err != nil || again.ID != corrected.ID {
		t.Fatalf("correction retry: %+v %v", again, err)
	}
	changed := correction
	changed.Reason = "Different reason"
	if _, err := f.service.CorrectReceipt(ctx, f.actor, f.workspace, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed correction retry: %v", err)
	}
	account, history, err = f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 16000 || len(history) != 4 {
		t.Fatalf("corrected account: %+v %+v %v", account, history, err)
	}
	items, err = f.service.ListReceipts(ctx, f.actor, f.workspace, f.receivable.ID)
	if err != nil || len(items) != 3 {
		t.Fatalf("correction history: %+v %v", items, err)
	}
	before, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, "2021-12-31")
	if err != nil || before.Status != "paid" || before.OutstandingMinor != 0 {
		t.Fatalf("historical balance: %+v %v", before, err)
	}
	after, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, "2022-01-01")
	if err != nil || after.Status != "partial" || after.OutstandingMinor != 4000 {
		t.Fatalf("reopened balance: %+v %v", after, err)
	}
	reopened := ReceiptInput{ReceivableID: f.receivable.ID, AccountID: f.account.ID, Amount: "40.00", Locale: "en", EffectiveOn: "2022-02-01", PaymentMethod: "cash", Reference: "payment-4", Reason: "Historical receipt", OperationKey: "receipt-4", ExpectedOutstandingMinor: "4000", ExpectedBalanceMinor: "16000", ExpectedRevision: "4"}
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, reopened); err != nil {
		t.Fatalf("receipt after correction: %v", err)
	}
	totals, err := transactions.NewService(f.db, f.auth).Totals(ctx, f.actor, f.workspace, "custom", "2022-01-01", "2022-01-31")
	if err != nil || len(totals.Currencies) != 1 || totals.Currencies[0].MoneyIn != "-4000" {
		t.Fatalf("dated correction totals: %+v %v", totals, err)
	}
}
