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
