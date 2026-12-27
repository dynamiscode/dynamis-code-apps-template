package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestPayablesSQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testPayables(t, db, config.SQLite)
}
func TestPayablesPostgres(t *testing.T) { testPayables(t, testdb.Postgres(t), config.Postgres) }

func TestPayableCorrectionDatePostgres(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "payable-dates@example.com", Password: "long-enough-password", WorkspaceName: "Payable dates"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Backdated", CategoryID: category.ID.String(), OperationKey: "date-bill"})
	if err != nil {
		t.Fatal(err)
	}
	correction := PayableCorrection{Amount: "40.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Correction", CategoryID: category.ID.String(), OperationKey: "date-correction", ExpectedRevision: bill.Revision}
	if _, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, bill.ID, correction); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing date: %v", err)
	}
	correction.CorrectionOn = "2020-12-31"
	if _, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, bill.ID, correction); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("date before bill: %v", err)
	}
	correction.CorrectionOn = "2021-02-01"
	corrected, err := s.CorrectPayable(ctx, actor, owner.WorkspaceID, bill.ID, correction)
	if err != nil {
		t.Fatal(err)
	}
	history, err := s.PayableHistory(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || len(history) != 2 || history[0].CorrectionOn != nil || history[1].CorrectionOn == nil || *history[1].CorrectionOn != correction.CorrectionOn {
		t.Fatalf("correction history: %+v %v", history, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payable_revisions SET correction_on=NULL WHERE workspace_id=$1 AND payable_id=$2 AND revision=$3`, owner.WorkspaceID, bill.ID, corrected.Revision); err != nil {
		t.Fatal(err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, bill.ID, corrected.Revision, "2020-12-31", "Source document", "date-resolution"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid legacy date: %v", err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, bill.ID, corrected.Revision, "2021-02-01", "Source document", "date-resolution"); err != nil {
		t.Fatal(err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, bill.ID, corrected.Revision, "2021-02-01", "Source document", "date-resolution"); err != nil {
		t.Fatalf("resolution replay: %v", err)
	}
	history, err = s.PayableHistory(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil || len(history) != 2 || history[0].AmountMinor != 5000 || history[1].CorrectionOn == nil || *history[1].CorrectionOn != "2021-02-01" {
		t.Fatalf("resolved history: %+v %v", history, err)
	}
	var count int
	var metadata string
	err = db.QueryRowContext(ctx, `SELECT COUNT(*),MAX(metadata) FROM audit_events WHERE workspace_id=$1 AND actor_user_id=$2 AND event_type='finance.payable.correction_date_resolved'`, owner.WorkspaceID, owner.UserID).Scan(&count, &metadata)
	if err != nil || count != 1 || !strings.Contains(metadata, "2021-02-01") || !strings.Contains(metadata, "Source document") {
		t.Fatalf("resolution audit: %d %q %v", count, metadata, err)
	}

	timelineBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Backdated", CategoryID: category.ID.String(), OperationKey: "timeline-bill"})
	if err != nil {
		t.Fatal(err)
	}
	increase := correction
	increase.Amount = "100.00"
	increase.CorrectionOn = "2021-01-15"
	increase.OperationKey = "timeline-increase"
	increase.ExpectedRevision = timelineBill.Revision
	increased, err := s.CorrectPayable(ctx, actor, owner.WorkspaceID, timelineBill.ID, increase)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Timeline account", Currency: "USD", OpeningAmount: "200.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "timeline-account"})
	if err != nil {
		t.Fatal(err)
	}
	payment := PayablePaymentInput{PayableID: timelineBill.ID, AccountID: account.ID, Amount: "75.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-10", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Backdated", OperationKey: "timeline-payment", ExpectedOutstandingMinor: "10000", ExpectedAccountBalanceMinor: "20000", ExpectedAccountRevision: "1"}
	if _, err = s.PayPayable(ctx, actor, owner.WorkspaceID, payment); !errors.Is(err, ErrConflict) {
		t.Fatalf("payment exceeds original bill before increase: %v", err)
	}
	payment.EffectiveOn = "2021-02-01"
	paidTimeline, err := s.PayPayable(ctx, actor, owner.WorkspaceID, payment)
	if err != nil {
		t.Fatalf("payment after increase: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payable_revisions SET correction_on='2021-03-01' WHERE workspace_id=$1 AND payable_id=$2 AND revision=$3`, owner.WorkspaceID, timelineBill.ID, increased.Revision); err != nil {
		t.Fatal(err)
	}
	later := increase
	later.CorrectionOn = "2021-03-02"
	later.OperationKey = "invalid-timeline-correction"
	later.ExpectedRevision = paidTimeline.Revision
	if _, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, timelineBill.ID, later); !errors.Is(err, ErrConflict) {
		t.Fatalf("correction with invalid prior timeline: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payable_revisions SET correction_on=NULL WHERE workspace_id=$1 AND payable_id=$2 AND revision=$3`, owner.WorkspaceID, timelineBill.ID, increased.Revision); err != nil {
		t.Fatal(err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, timelineBill.ID, increased.Revision, "2021-03-01", "Source document", "timeline-resolution"); !errors.Is(err, ErrConflict) {
		t.Fatalf("resolution makes historical outstanding negative: %v", err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, timelineBill.ID, increased.Revision, "2021-01-15", "Source document", "timeline-resolution"); err != nil {
		t.Fatalf("valid timeline resolution: %v", err)
	}
}

func testPayables(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "payables@example.com", Password: "long-enough-password", WorkspaceName: "Payables"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "opening"})
	if err != nil {
		t.Fatal(err)
	}
	bill := PayableInput{SupplierID: supplier.ID, Amount: "50.01", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Backdated", CategoryID: category.ID.String(), OperationKey: "bill", DocumentNumber: " INV-02 "}
	created, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, bill)
	if err != nil {
		t.Fatal(err)
	}
	if created.DocumentNumber != "INV-02" || created.OutstandingMinor != 5001 || created.Status != "overdue" {
		t.Fatalf("bill: %+v", created)
	}
	replay, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, bill)
	if err != nil || replay != created {
		t.Fatalf("bill replay: %+v %v", replay, err)
	}
	bad := bill
	bad.Amount = "50.02"
	if _, err = s.CreatePayable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	var entries int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&entries); err != nil || entries != 0 {
		t.Fatalf("bill recorded cash: %d %v", entries, err)
	}
	payment := PayablePaymentInput{PayableID: created.ID, AccountID: account.ID, Amount: "30.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-01", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Backdated", OperationKey: "payment", ExpectedOutstandingMinor: "5001", ExpectedAccountBalanceMinor: "10000", ExpectedAccountRevision: "1"}
	paid, err := s.PayPayable(ctx, actor, owner.WorkspaceID, payment)
	if err != nil || paid.OutstandingMinor != 2001 {
		t.Fatalf("partial payment: %+v %v", paid, err)
	}
	again, err := s.PayPayable(ctx, actor, owner.WorkspaceID, payment)
	if err != nil || again != paid {
		t.Fatalf("payment replay: %+v %v", again, err)
	}
	stale := payment
	stale.OperationKey = "stale-account"
	stale.ExpectedOutstandingMinor = "2001"
	stale.ExpectedAccountBalanceMinor = "9999"
	stale.ExpectedAccountRevision = "2"
	stale.Amount = "1.00"
	if _, err = s.PayPayable(ctx, actor, owner.WorkspaceID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale account review: %v", err)
	}
	var wg sync.WaitGroup
	var outcomes [2]error
	start := make(chan struct{})
	for i := range outcomes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			p := payment
			p.Amount = "20.01"
			p.ExpectedOutstandingMinor = "2001"
			p.ExpectedAccountBalanceMinor = "7000"
			p.ExpectedAccountRevision = "2"
			p.OperationKey = []string{"last-a", "last-b"}[i]
			_, outcomes[i] = s.PayPayable(ctx, actor, owner.WorkspaceID, p)
		}(i)
	}
	close(start)
	wg.Wait()
	if (outcomes[0] == nil) == (outcomes[1] == nil) {
		t.Fatalf("concurrent allocation: %v", outcomes)
	}
	final, history, err := s.GetPayable(ctx, actor, owner.WorkspaceID, created.ID)
	if err != nil || final.Status != "paid" || final.OutstandingMinor != 0 || len(history) != 2 {
		t.Fatalf("paid bill: %+v %+v %v", final, history, err)
	}
	correction := PayablePaymentCorrection{EffectiveOn: "2021-03-01", Reason: "Wrong payment", OperationKey: "correction", ExpectedOutstandingMinor: "0", ExpectedAccountBalanceMinor: "4999", ExpectedAccountRevision: "3"}
	corrected, err := s.CorrectPayablePayment(ctx, actor, owner.WorkspaceID, created.ID, history[0].ID, correction)
	if err != nil || corrected.OutstandingMinor != 3000 {
		t.Fatalf("correction: %+v %v", corrected, err)
	}
	correctedAgain, err := s.CorrectPayablePayment(ctx, actor, owner.WorkspaceID, created.ID, history[0].ID, correction)
	if err != nil || correctedAgain != corrected {
		t.Fatalf("correction replay: %+v %v", correctedAgain, err)
	}
	_, revised, err := s.GetPayable(ctx, actor, owner.WorkspaceID, created.ID)
	if err != nil || len(revised) != 2 || revised[0].AccountName == "" || revised[0].CorrectionOn != correction.EffectiveOn || revised[0].ReversalID == 0 || revised[1].Corrected {
		t.Fatalf("payment history: %+v %v", revised, err)
	}
	if _, _, err = s.GetPayable(ctx, actor, owner.WorkspaceID+999999, created.ID); err == nil {
		t.Fatal("cross-workspace bill access succeeded")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err := s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	bills, ok := sections["financePayables"].([]Payable)
	if !ok || len(bills) != 1 || bills[0].ID != created.ID {
		t.Fatalf("exported bills: %+v", sections["financePayables"])
	}
	exportedPayments, ok := sections["financePayablePayments"].([]payableExportPayment)
	if !ok || len(exportedPayments) != 3 || count < 4 {
		t.Fatalf("exported history: %+v count %d", sections["financePayablePayments"], count)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, count, err = s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1)
	tx.Rollback()
	if err != nil || count < 1 {
		t.Fatalf("bounded export: count %d, %v", count, err)
	}
	other := bill
	other.OperationKey = "visible-unpaid"
	visible, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, other)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('payable-reader@example.com','2024-01-01') RETURNING id`).Scan(&user)
	if err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2024-01-01') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'payable-reader',1,'Payable reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"payables:read"},{"Permission":"finance_accounts:read"},{"Permission":"suppliers:read"},{"Permission":"currencies:read"},{"Permission":"expense_categories:read"}]`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'payable-reader')`, owner.WorkspaceID, member)
	if err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err = s.CreatePayable(ctx, reader, owner.WorkspaceID, bill); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader created bill: %v", err)
	}
	if _, err = s.CorrectPayable(ctx, reader, owner.WorkspaceID, visible.ID, PayableCorrection{Amount: "50.01", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", CorrectionOn: "2021-02-01", DueOn: "2021-01-31", Reason: "test", OperationKey: "reader-correct", CategoryID: category.ID.String(), ExpectedRevision: 1}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader corrected bill: %v", err)
	}
	if _, _, err = s.GetPayable(ctx, reader, owner.WorkspaceID, created.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("hidden payment access: %v", err)
	}
	list, err := s.ListPayables(ctx, reader, owner.WorkspaceID)
	if err != nil || len(list) != 1 || list[0].ID != visible.ID {
		t.Fatalf("authorized bills: %+v %v", list, err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	filtered, _, err := s.exportPayables(ctx, tx, reader, owner.WorkspaceID, map[string]any{}, 0, 100)
	tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	filteredBills, ok := filtered["financePayables"].([]Payable)
	if !ok || len(filteredBills) != 1 || filteredBills[0].ID != visible.ID {
		t.Fatalf("filtered export: %+v", filtered)
	}
	largeExpense := bill
	largeExpense.Amount = "100.00"
	largeExpense.OperationKey = "rollback-bill"
	rollbackBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, largeExpense)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	insufficient := payment
	insufficient.PayableID = rollbackBill.ID
	insufficient.Amount = "80.00"
	insufficient.OperationKey = "insufficient"
	insufficient.ExpectedOutstandingMinor = "10000"
	insufficient.ExpectedAccountBalanceMinor = "7999"
	insufficient.ExpectedAccountRevision = "4"
	if _, err = s.PayPayable(ctx, actor, owner.WorkspaceID, insufficient); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("insufficient funds: %v", err)
	}
	var afterEntries int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&afterEntries); err != nil || afterEntries != entries {
		t.Fatalf("failed payment did not roll back: %d %d %v", entries, afterEntries, err)
	}
	future := bill
	future.OperationKey = "future-bill"
	future.DueOn = "2099-01-01"
	futureBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, future)
	if err != nil {
		t.Fatal(err)
	}
	partial := payment
	partial.PayableID = futureBill.ID
	partial.Amount = "10.00"
	partial.OperationKey = "partial"
	partial.ExpectedAccountBalanceMinor = "7999"
	partial.ExpectedAccountRevision = "4"
	partiallyPaid, err := s.PayPayable(ctx, actor, owner.WorkspaceID, partial)
	if err != nil || partiallyPaid.Status != "partial" || partiallyPaid.OutstandingMinor != 4001 {
		t.Fatalf("partial state: %+v %v", partiallyPaid, err)
	}
	futurePayment := partial
	futurePayment.Amount = "40.01"
	futurePayment.EffectiveOn = "2098-01-01"
	futurePayment.OperationKey = "future-payment"
	futurePayment.ExpectedOutstandingMinor = "4001"
	futurePayment.ExpectedAccountBalanceMinor = "6999"
	futurePayment.ExpectedAccountRevision = "5"
	stillDue, err := s.PayPayable(ctx, actor, owner.WorkspaceID, futurePayment)
	if err != nil || stillDue.OutstandingMinor != 4001 {
		t.Fatalf("future payment affected current due: %+v %v", stillDue, err)
	}
	over := futurePayment
	over.Amount = "1.00"
	over.EffectiveOn = "2021-02-01"
	over.OperationKey = "overallocated"
	over.ExpectedAccountRevision = "6"
	if _, err = s.PayPayable(ctx, actor, owner.WorkspaceID, over); !errors.Is(err, ErrConflict) {
		t.Fatalf("future allocation exceeded bill: %v", err)
	}
	correctionBill := bill
	correctionBill.OperationKey = "correction-date-bill"
	dateBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, correctionBill)
	if err != nil {
		t.Fatal(err)
	}
	billCorrection := PayableCorrection{Amount: "40.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Correct amount", OperationKey: "bill-correction-date", CategoryID: category.ID.String(), ExpectedRevision: dateBill.Revision}
	if _, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, dateBill.ID, billCorrection); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing correction date: %v", err)
	}
	billCorrection.CorrectionOn = "2020-12-31"
	if _, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, dateBill.ID, billCorrection); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("correction before bill: %v", err)
	}
	billCorrection.CorrectionOn = "2021-02-01"
	changed, err := s.CorrectPayable(ctx, actor, owner.WorkspaceID, dateBill.ID, billCorrection)
	if err != nil || changed.AmountMinor != 4000 {
		t.Fatalf("dated correction: %+v %v", changed, err)
	}
	revisions, err := s.PayableHistory(ctx, actor, owner.WorkspaceID, dateBill.ID)
	if err != nil || len(revisions) != 2 || revisions[0].CorrectionOn != nil || revisions[1].CorrectionOn == nil || *revisions[1].CorrectionOn != "2021-02-01" || revisions[0].AmountMinor != 5001 {
		t.Fatalf("revision history: %+v %v", revisions, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payable_revisions SET correction_on=NULL WHERE workspace_id=$1 AND payable_id=$2 AND revision=$3`, owner.WorkspaceID, dateBill.ID, changed.Revision); err != nil {
		t.Fatal(err)
	}
	nextCorrection := billCorrection
	nextCorrection.OperationKey = "unresolved-next-correction"
	nextCorrection.ExpectedRevision = changed.Revision
	if _, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, dateBill.ID, nextCorrection); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("correction with unresolved history: %v", err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID+999999, dateBill.ID, changed.Revision, "2021-02-01", "Original document", "cross-workspace-resolution"); err == nil {
		t.Fatal("cross-workspace date resolution succeeded")
	}
	if err = s.ResolvePayableCorrectionDate(ctx, reader, owner.WorkspaceID, dateBill.ID, changed.Revision, "2021-02-01", "Original document", "reader-resolution"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader resolved date: %v", err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, dateBill.ID, changed.Revision, "2020-12-31", "Original document", "resolution"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid resolution date: %v", err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, dateBill.ID, changed.Revision, "2021-02-01", "Original document", "resolution"); err != nil {
		t.Fatalf("resolve date: %v", err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, dateBill.ID, changed.Revision, "2021-02-01", "Original document", "resolution"); err != nil {
		t.Fatalf("resolution retry: %v", err)
	}
	if err = s.ResolvePayableCorrectionDate(ctx, actor, owner.WorkspaceID, dateBill.ID, changed.Revision, "2021-02-02", "Other date", "other-resolution"); !errors.Is(err, ErrConflict) {
		t.Fatalf("resolved date changed: %v", err)
	}
	var auditMetadata string
	var auditCount int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id=$1 AND actor_user_id=$2 AND event_type='finance.payable.correction_date_resolved'`, owner.WorkspaceID, owner.UserID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("resolution audit count: %d %v", auditCount, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT metadata FROM audit_events WHERE workspace_id=$1 AND event_type='finance.payable.correction_date_resolved'`, owner.WorkspaceID).Scan(&auditMetadata); err != nil || !strings.Contains(auditMetadata, "Original document") || !strings.Contains(auditMetadata, "2021-02-01") {
		t.Fatalf("resolution audit: %q %v", auditMetadata, err)
	}
	revisions, err = s.PayableHistory(ctx, actor, owner.WorkspaceID, dateBill.ID)
	if err != nil || revisions[0].AmountMinor != 5001 || revisions[1].CorrectionOn == nil || *revisions[1].CorrectionOn != "2021-02-01" {
		t.Fatalf("resolved history: %+v %v", revisions, err)
	}
	large := bill
	large.Amount = "90071992547409.93"
	large.OperationKey = "large"
	largeBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, large)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(largeBill)
	if err != nil || !strings.Contains(string(encoded), `"amountMinor":"9007199254740993"`) || !strings.Contains(string(encoded), `"outstandingMinor":"9007199254740993"`) {
		t.Fatalf("exact JSON: %s %v", encoded, err)
	}
	for _, value := range []any{PayableRevision{AmountMinor: 9007199254740993}, PayablePayment{AmountMinor: 9007199254740993}, payableExportRevision{AmountMinor: 9007199254740993}, payableExportPayment{AmountMinor: 9007199254740993}} {
		encoded, err = json.Marshal(value)
		if err != nil || !strings.Contains(string(encoded), `"amountMinor":"9007199254740993"`) {
			t.Fatalf("exact history JSON: %s %v", encoded, err)
		}
	}
	largeReplay, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, large)
	if err != nil || largeReplay != largeBill {
		t.Fatalf("large replay: %+v %v", largeReplay, err)
	}
}
