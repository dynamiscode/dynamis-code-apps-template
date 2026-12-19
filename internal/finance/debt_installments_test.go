package finance

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestDebtInstallmentsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testDebtInstallments(t, db, config.SQLite)
}

func TestDebtInstallmentsPostgres(t *testing.T) {
	testDebtInstallments(t, testdb.Postgres(t), config.Postgres)
}

func testDebtInstallments(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "installments@example.com", Password: "long-enough-password", WorkspaceName: "Installments"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "500.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	movement, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "40.00", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Transfer", Reason: "Recorded from statement", OperationKey: "movement", ExpectedBalanceMinor: "50000", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	debt, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Lender", Direction: "owe", Principal: "100.00", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Existing debt", OperationKey: "debt"})
	if err != nil {
		t.Fatal(err)
	}
	input := DebtInstallmentInput{DueOn: "2024-02-01", Principal: "30.00", Locale: "en", OperationKey: "installment", ExpectedRevision: debt.Revision}
	badDate := input
	badDate.DueOn = "2023-12-31"
	if _, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, badDate); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("due date before debt: %v", err)
	}
	first, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, input)
	if err != nil || again.ID != first.ID {
		t.Fatalf("schedule retry: %+v %v", again, err)
	}
	changed := input
	changed.Principal = "31.00"
	if _, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	updated := DebtInstallmentInput{DueOn: "2024-03-01", Principal: "25.00", Locale: "en", OperationKey: "edit", ExpectedRevision: first.Revision}
	first, err = s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, first.ID, updated)
	if err != nil || first.PrincipalMinor != 2500 {
		t.Fatalf("edit: %+v %v", first, err)
	}
	second, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, DebtInstallmentInput{DueOn: "2024-04-01", Principal: "15.00", Locale: "en", OperationKey: "second", ExpectedRevision: first.Revision})
	if err != nil {
		t.Fatal(err)
	}
	var movements int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&movements); err != nil || movements != 2 {
		t.Fatalf("scheduling created movement: %d %v", movements, err)
	}
	repay := DebtRepaymentInput{MovementID: movement, Amount: "40.00", Locale: "en", OperationKey: "repay", ExpectedRevision: second.Revision, Allocations: []DebtAllocationInput{{InstallmentID: first.ID, Amount: "20.00"}, {InstallmentID: second.ID, Amount: "5.00"}}}
	bad := repay
	bad.Allocations = []DebtAllocationInput{{InstallmentID: first.ID, Amount: "25.01"}}
	if _, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("installment over-allocation: %v", err)
	}
	bad = repay
	bad.Allocations = []DebtAllocationInput{{InstallmentID: first.ID, Amount: "25.00"}, {InstallmentID: second.ID, Amount: "15.01"}}
	if _, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("repayment over-allocation: %v", err)
	}
	bad = repay
	bad.Allocations = []DebtAllocationInput{{InstallmentID: first.ID, Amount: "1.00"}, {InstallmentID: first.ID, Amount: "1.00"}}
	if _, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("duplicate allocation: %v", err)
	}
	debt, err = s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, repay)
	if err != nil || debt.OutstandingMinor != 6000 {
		t.Fatalf("repay: %+v %v", debt, err)
	}
	if retry, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, repay); err != nil || retry.Revision != debt.Revision {
		t.Fatalf("repayment retry: %+v %v", retry, err)
	}
	items, err := s.ListDebtInstallments(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || len(items) != 2 || items[0].PaidMinor != 2000 || items[1].PaidMinor != 500 {
		t.Fatalf("partial allocation: %+v %v", items, err)
	}
	due, err := s.ListDebtInstallmentsDue(ctx, actor, owner.WorkspaceID, "2024-03-01", "2024-03-01", "2024-01-02")
	if err != nil || len(due) != 1 || due[0].Installment.ID != first.ID || due[0].Installment.PaidMinor != 2000 || due[0].Debt.PrincipalMinor != 10000 || due[0].Debt.OutstandingMinor != 6000 || due[0].Debt.Currency != "USD" {
		t.Fatalf("inclusive due window: %+v %v", due, err)
	}
	due, err = s.ListDebtInstallmentsDue(ctx, actor, owner.WorkspaceID, "2024-03-01", "2024-04-01", "2024-01-01")
	if err != nil || len(due) != 2 || due[0].Installment.PaidMinor != 0 || due[0].Debt.OutstandingMinor != 10000 {
		t.Fatalf("due window cutoff: %+v %v", due, err)
	}
	if _, err := s.ListDebtInstallmentsDue(ctx, actor, owner.WorkspaceID, "2024-04-01", "2024-03-01", "2024-01-01"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid due window: %v", err)
	}
	tooSmall := DebtInstallmentInput{DueOn: "2024-03-01", Principal: "19.99", Locale: "en", OperationKey: "too-small", ExpectedRevision: debt.Revision}
	if _, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, first.ID, tooSmall); !errors.Is(err, ErrConflict) {
		t.Fatalf("reduce below paid: %v", err)
	}
	_, history, err := s.GetDebt(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || len(history) != 1 || len(history[0].AllocationHistory) != 1 {
		t.Fatalf("history: %+v %v", history, err)
	}
	correction := DebtAllocationCorrectionInput{OperationKey: "allocation-correction", Reason: "Allocation entered incorrectly", ExpectedRevision: debt.Revision, Locale: "en", Allocations: []DebtAllocationInput{{InstallmentID: second.ID, Amount: "15.00"}}}
	debt, err = s.CorrectDebtAllocations(ctx, actor, owner.WorkspaceID, debt.ID, history[0].ID, correction)
	if err != nil || debt.OutstandingMinor != 6000 {
		t.Fatalf("allocation correction: %+v %v", debt, err)
	}
	if retry, err := s.CorrectDebtAllocations(ctx, actor, owner.WorkspaceID, debt.ID, history[0].ID, correction); err != nil || retry.Revision != debt.Revision {
		t.Fatalf("correction retry: %+v %v", retry, err)
	}
	items, err = s.ListDebtInstallments(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || items[0].PaidMinor != 0 || items[1].PaidMinor != 1500 || items[1].Status != "paid" {
		t.Fatalf("corrected balances: %+v %v", items, err)
	}
	_, history, err = s.GetDebt(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || len(history[0].AllocationHistory) != 2 || len(history[0].AllocationHistory[0].Allocations) != 2 {
		t.Fatalf("correction history: %+v %v", history, err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, key := range []string{"race-a", "race-b"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			_, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, DebtInstallmentInput{DueOn: "2024-05-01", Principal: "1.00", Locale: "en", OperationKey: key, ExpectedRevision: debt.Revision})
			results <- err
		}(key)
	}
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrConflict) {
			conflict++
		} else {
			t.Fatalf("schedule race: %v", err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("schedule race: %d success %d conflict", success, conflict)
	}
	_, err = s.CorrectDebtRepayment(ctx, actor, owner.WorkspaceID, PrincipalCorrection{AccountID: account.ID, MovementID: movement, EffectiveOn: "2024-01-03", Reason: "Transfer reversed", OperationKey: "reversal", ExpectedBalanceMinor: "46000", ExpectedRevision: "2"})
	if err != nil {
		t.Fatal(err)
	}
	items, err = s.ListDebtInstallments(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || items[0].PaidMinor != 0 || items[1].PaidMinor != 0 {
		t.Fatalf("reversal: %+v %v", items, err)
	}
	debt, history, err = s.GetDebt(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || !history[0].Reversed || len(history[0].AllocationHistory) != 2 {
		t.Fatalf("reversal history: %+v %v", history, err)
	}
	unallocated, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "5.00", Locale: "en", EffectiveOn: "2024-01-04", Reference: "Transfer", Reason: "Recorded from statement", OperationKey: "unallocated-movement", ExpectedBalanceMinor: "50000", ExpectedRevision: "3"})
	if err != nil {
		t.Fatal(err)
	}
	debt, err = s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, DebtRepaymentInput{MovementID: unallocated, Amount: "5.00", Locale: "en", OperationKey: "unallocated", ExpectedRevision: debt.Revision})
	if err != nil || debt.OutstandingMinor != 9500 {
		t.Fatalf("unallocated repayment: %+v %v", debt, err)
	}
	items, err = s.ListDebtInstallments(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || items[0].PaidMinor != 0 || items[1].PaidMinor != 0 {
		t.Fatalf("unallocated changed installment: %+v %v", items, err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ListDebtInstallments(ctx, otherActor, other, debt.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace installments: %v", err)
	}
	due, err = s.ListDebtInstallmentsDue(ctx, otherActor, other, "2024-01-01", "2024-12-31", "2024-12-31")
	if err != nil || len(due) != 0 {
		t.Fatalf("cross-workspace due window: %+v %v", due, err)
	}
}

func TestDebtInstallmentAllocationRaceSQLite(t *testing.T) {
	db := installmentTestSQLite(t)
	testDebtInstallmentAllocationRace(t, db, config.SQLite)
}

func TestDebtInstallmentAllocationRacePostgres(t *testing.T) {
	testDebtInstallmentAllocationRace(t, testdb.Postgres(t), config.Postgres)
}

func TestDebtInstallmentAllocationRollbackSQLite(t *testing.T) {
	db := installmentTestSQLite(t)
	testDebtInstallmentAllocationRollback(t, db, config.SQLite)
}

func TestDebtInstallmentAllocationRollbackPostgres(t *testing.T) {
	testDebtInstallmentAllocationRollback(t, testdb.Postgres(t), config.Postgres)
}

func installmentTestSQLite(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return db
}

func installmentAllocationFixture(t *testing.T, db *sql.DB, driver config.DatabaseDriver) (*Service, identity.Principal, identity.WorkspaceID, Debt, DebtInstallment, MovementID) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "allocation-race@example.com", Password: "long-enough-password", WorkspaceName: "Allocation race"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "500.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	movement, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "60.00", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Transfer", Reason: "Recorded from statement", OperationKey: "movement", ExpectedBalanceMinor: "50000", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	debt, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Lender", Direction: "owe", Principal: "100.00", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Existing debt", OperationKey: "debt"})
	if err != nil {
		t.Fatal(err)
	}
	installment, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, DebtInstallmentInput{DueOn: "2024-02-01", Principal: "40.00", Locale: "en", OperationKey: "installment", ExpectedRevision: debt.Revision})
	if err != nil {
		t.Fatal(err)
	}
	return s, actor, owner.WorkspaceID, debt, installment, movement
}

func testDebtInstallmentAllocationRace(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	s, actor, workspace, debt, installment, movement := installmentAllocationFixture(t, db, driver)
	request := DebtRepaymentInput{MovementID: movement, Amount: "30.00", Locale: "en", ExpectedRevision: installment.Revision, Allocations: []DebtAllocationInput{{InstallmentID: installment.ID, Amount: "25.00"}}}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"competing-a", "competing-b"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			<-start
			input := request
			input.OperationKey = key
			_, err := s.RepayDebt(ctx, actor, workspace, debt.ID, input)
			results <- err
		}(key)
	}
	close(start)
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrConflict):
			conflicts++
		default:
			t.Fatalf("competing allocation: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("competing allocations: %d successes, %d conflicts", successes, conflicts)
	}
	current, history, err := s.GetDebt(ctx, actor, workspace, debt.ID)
	if err != nil || current.OutstandingMinor != 7000 || current.Revision != installment.Revision+1 || len(history) != 1 || len(history[0].AllocationHistory) != 1 {
		t.Fatalf("race repayment state: %+v %+v %v", current, history, err)
	}
	items, err := s.ListDebtInstallments(ctx, actor, workspace, debt.ID)
	if err != nil || len(items) != 1 || items[0].PaidMinor != 2500 {
		t.Fatalf("race installment balance: %+v %v", items, err)
	}
	request.OperationKey = "competing-after-refresh"
	request.ExpectedRevision = current.Revision
	if _, err := s.RepayDebt(ctx, actor, workspace, debt.ID, request); !errors.Is(err, ErrConflict) {
		t.Fatalf("fresh revision over-allocation: %v", err)
	}
	current, history, err = s.GetDebt(ctx, actor, workspace, debt.ID)
	if err != nil || current.OutstandingMinor != 7000 || len(history) != 1 {
		t.Fatalf("over-allocation was not atomic: %+v %+v %v", current, history, err)
	}
}

func testDebtInstallmentAllocationRollback(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	s, actor, workspace, debt, installment, movement := installmentAllocationFixture(t, db, driver)
	if driver == config.SQLite {
		_, err := db.ExecContext(ctx, `CREATE TRIGGER fail_debt_repayment_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'finance.debt.repaid' BEGIN SELECT RAISE(ABORT, 'injected repayment audit failure'); END`)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		_, err := db.ExecContext(ctx, `CREATE FUNCTION fail_debt_repayment_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.event_type = 'finance.debt.repaid' THEN RAISE EXCEPTION 'injected repayment audit failure'; END IF; RETURN NEW; END $$`)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `CREATE TRIGGER fail_debt_repayment_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION fail_debt_repayment_audit()`); err != nil {
			t.Fatal(err)
		}
	}
	request := DebtRepaymentInput{MovementID: movement, Amount: "30.00", Locale: "en", OperationKey: "rollback-repayment", ExpectedRevision: installment.Revision, Allocations: []DebtAllocationInput{{InstallmentID: installment.ID, Amount: "25.00"}}}
	if _, err := s.RepayDebt(ctx, actor, workspace, debt.ID, request); err == nil || !strings.Contains(err.Error(), "injected repayment audit failure") {
		t.Fatalf("expected injected audit failure, got %v", err)
	}
	current, history, err := s.GetDebt(ctx, actor, workspace, debt.ID)
	if err != nil || current.OutstandingMinor != 10000 || current.Revision != installment.Revision || len(history) != 0 {
		t.Fatalf("repayment or debt revision survived rollback: %+v %+v %v", current, history, err)
	}
	items, err := s.ListDebtInstallments(ctx, actor, workspace, debt.ID)
	if err != nil || len(items) != 1 || items[0].PaidMinor != 0 {
		t.Fatalf("installment balance survived rollback: %+v %v", items, err)
	}
	var changes, allocations int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM finance_debt_allocation_changes WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_debt_installment_allocations WHERE workspace_id=$1)`, workspace).Scan(&changes, &allocations); err != nil || changes != 0 || allocations != 0 {
		t.Fatalf("allocation records survived rollback: %d changes, %d allocations: %v", changes, allocations, err)
	}
	drop := `DROP TRIGGER fail_debt_repayment_audit`
	if driver == config.Postgres {
		drop += ` ON audit_events`
	}
	if _, err := db.ExecContext(ctx, drop); err != nil {
		t.Fatal(err)
	}
	current, err = s.RepayDebt(ctx, actor, workspace, debt.ID, request)
	if err != nil || current.OutstandingMinor != 7000 || current.Revision != installment.Revision+1 {
		t.Fatalf("retry after rollback: %+v %v", current, err)
	}
}
