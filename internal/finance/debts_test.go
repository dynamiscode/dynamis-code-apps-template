package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestOpeningDebtSQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testOpeningDebt(t, db, config.SQLite)
}
func TestOpeningDebtPostgres(t *testing.T) { testOpeningDebt(t, testdb.Postgres(t), config.Postgres) }
func testOpeningDebt(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "debt@example.com", Password: "long-enough-password", WorkspaceName: "Debts"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	input := DebtInput{Counterparty: "Lender", Direction: "owe", Principal: "100.25", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Existing loan", OperationKey: "opening-debt"}
	debt, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, input)
	if err != nil || debt.PrincipalMinor != 10025 || debt.OutstandingMinor != 10025 {
		t.Fatalf("opening: %+v %v", debt, err)
	}
	largeInput := input
	largeInput.Principal = "90071992547409.93"
	largeInput.OperationKey = "large-debt"
	largeDebt, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, largeInput)
	if err != nil || largeDebt.PrincipalMinor != 9007199254740993 {
		t.Fatalf("large debt: %+v %v", largeDebt, err)
	}
	encoded, err := json.Marshal(largeDebt)
	if err != nil || !strings.Contains(string(encoded), `"principalMinor":"9007199254740993"`) {
		t.Fatalf("large debt JSON: %s %v", encoded, err)
	}
	again, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, input)
	if err != nil || again.ID != debt.ID {
		t.Fatalf("retry: %+v %v", again, err)
	}
	changed := input
	changed.Principal = "100.26"
	if _, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting retry: %v", err)
	}
	changed = input
	changed.OperationKey = "invalid"
	changed.Principal = "1.001"
	if _, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, changed); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("fractional minor unit: %v", err)
	}
	got, history, err := service.GetDebt(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || got.OutstandingMinor != 10025 || len(history) != 0 {
		t.Fatalf("detail: %+v %+v %v", got, history, err)
	}
	var movements, entries int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&movements); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if movements != 0 || entries != 0 {
		t.Fatalf("opening created cash or revenue: %d %d", movements, entries)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.GetDebt(ctx, otherActor, other, debt.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross workspace: %v", err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020-01-01T00:00:00Z','2020-01-01T00:00:00Z') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	linked := input
	linked.Counterparty = ""
	linked.ClientID = &client
	linked.OperationKey = "client-debt"
	if _, err := service.CreateDebt(ctx, otherActor, other, linked); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("foreign client: %v", err)
	}
	clientDebt, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, linked)
	if err != nil || clientDebt.CounterpartyName != "Client" {
		t.Fatalf("client debt: %+v %v", clientDebt, err)
	}
	var supplier SupplierID
	if err := db.QueryRowContext(ctx, `INSERT INTO suppliers(workspace_id,name) VALUES($1,'Supplier') RETURNING id`, owner.WorkspaceID).Scan(&supplier); err != nil {
		t.Fatal(err)
	}
	linked.ClientID = nil
	linked.SupplierID = &supplier
	linked.OperationKey = "supplier-debt"
	supplierDebt, err := service.CreateDebt(ctx, actor, owner.WorkspaceID, linked)
	if err != nil || supplierDebt.CounterpartyName != "Supplier" {
		t.Fatalf("supplier debt: %+v %v", supplierDebt, err)
	}
	list, err := service.ListDebts(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	names := map[int64]string{}
	for _, item := range list {
		names[item.ID] = item.CounterpartyName
	}
	if names[debt.ID] != "Lender" || names[clientDebt.ID] != "Client" || names[supplierDebt.ID] != "Supplier" {
		t.Fatalf("counterparty names: %+v", names)
	}
	got, _, err = service.GetDebt(ctx, actor, owner.WorkspaceID, supplierDebt.ID)
	if err != nil || got.CounterpartyName != "Supplier" {
		t.Fatalf("supplier detail: %+v %v", got, err)
	}
	clientService := clients.NewService(db, driver, auth, 50)
	if err := clientService.Delete(ctx, actor, owner.WorkspaceID, clients.ClientID(client), identity.AuditContext{}); !errors.Is(err, clients.ErrHasFinancialRecords) {
		t.Fatalf("client delete with debt = %v, want ErrHasFinancialRecords", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM clients WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, client); err == nil {
		t.Fatal("deleted client with debt")
	}
}

func TestDebtMoneyJSON(t *testing.T) {
	const large int64 = 9007199254740993
	values := []any{Debt{PrincipalMinor: large, OutstandingMinor: large}, DebtRepayment{AmountMinor: large}, DebtRepaymentPreview{OutstandingBeforeMinor: large, OutstandingAfterMinor: large}}
	for _, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(encoded), `"9007199254740993"`) {
			t.Fatalf("money lost precision: %s", encoded)
		}
	}
}

func TestDebtRepaymentSQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testDebtRepayment(t, db, config.SQLite)
}
func TestDebtRepaymentPostgres(t *testing.T) {
	testDebtRepayment(t, testdb.Postgres(t), config.Postgres)
}
func testDebtRepayment(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "debt-repayment@example.com", Password: "long-enough-password", WorkspaceName: "Repayments"}, identity.AuditContext{})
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
	if _, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "in", Amount: "1.00", Locale: "en", EffectiveOn: "2019-12-31", Reference: "Statement", Reason: "Recorded from statement", OperationKey: "before-account", ExpectedBalanceMinor: "50000", ExpectedRevision: "1"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("movement preceding account opening: %v", err)
	}
	movement, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "40.00", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Bank transfer", Reason: "Recorded from statement", OperationKey: "movement", ExpectedBalanceMinor: "50000", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	debt, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Lender", Direction: "owe", Principal: "50.00", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Existing loan", OperationKey: "debt"})
	if err != nil {
		t.Fatal(err)
	}
	input := DebtRepaymentInput{MovementID: movement, Amount: "30.00", Locale: "en", OperationKey: "repayment", ExpectedRevision: 1}
	preview, err := s.PreviewDebtRepayment(ctx, actor, owner.WorkspaceID, debt.ID, input)
	if err != nil || preview.EffectiveOn != "2024-01-02" || preview.OutstandingBeforeMinor != 5000 || preview.OutstandingAfterMinor != 2000 {
		t.Fatalf("repayment preview: %+v %v", preview, err)
	}
	invalid := input
	invalid.Amount = "50.01"
	if _, err := s.PreviewDebtRepayment(ctx, actor, owner.WorkspaceID, debt.ID, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("preview beyond movement: %v", err)
	}
	t.Run("confirmation across workspace midnight", func(t *testing.T) {
		bank, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Midnight Bank", Currency: "USD", OpeningAmount: "500.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "midnight-account"})
		if err != nil {
			t.Fatal(err)
		}
		payment, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: bank.ID, Direction: "out", Amount: "40.00", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Bank transfer", Reason: "Recorded from statement", OperationKey: "midnight-movement", ExpectedBalanceMinor: "50000", ExpectedRevision: "1"})
		if err != nil {
			t.Fatal(err)
		}
		loan, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Midnight lender", Direction: "owe", Principal: "50.00", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Existing loan", OperationKey: "midnight-debt"})
		if err != nil {
			t.Fatal(err)
		}
		first, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, loan.ID, DebtRepaymentInput{MovementID: payment, Amount: "10.00", Locale: "en", OperationKey: "midnight-first", ExpectedRevision: loan.Revision})
		if err != nil {
			t.Fatal(err)
		}

		now := time.Date(2024, 1, 1, 23, 59, 59, 0, time.UTC)
		s.clock = func() time.Time {
			sampled := now
			now = now.Add(time.Second)
			return sampled
		}
		t.Cleanup(func() { s.clock = nil })
		request := DebtRepaymentInput{MovementID: payment, Amount: "30.00", Locale: "en", OperationKey: "midnight-second", ExpectedRevision: first.Revision}
		confirmed, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, loan.ID, request)
		if err != nil || confirmed.OutstandingMinor != 5000 {
			t.Fatalf("before midnight both same-day payments are pending: %+v, %v", confirmed, err)
		}
		replay, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, loan.ID, request)
		if err != nil || replay.OutstandingMinor != confirmed.OutstandingMinor || replay.Revision != confirmed.Revision {
			t.Fatalf("replay changed the confirmation snapshot: %+v, %v", replay, err)
		}
	})
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, key := range []string{"repayment", "second"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			request := input
			request.OperationKey = key
			_, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, request)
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
			t.Fatalf("repayment race: %v", err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("race results: success=%d conflict=%d", success, conflict)
	}
	d, history, err := s.GetDebt(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || d.OutstandingMinor != 2000 || len(history) != 1 {
		t.Fatalf("allocation: %+v %+v %v", d, history, err)
	}
	available, err := s.ListAvailablePrincipal(ctx, actor, owner.WorkspaceID, false)
	if err != nil || len(available) != 1 || available[0].ID != movement || available[0].AmountMinor != -1000 {
		t.Fatalf("remaining principal movement: %+v %v", available, err)
	}
	if loans, err := s.ListAvailablePrincipal(ctx, actor, owner.WorkspaceID, true); err != nil || len(loans) != 0 {
		t.Fatalf("partially used movement offered for loan: %+v %v", loans, err)
	}
	correction := PrincipalCorrection{AccountID: account.ID, MovementID: movement, EffectiveOn: "2024-01-03", Reason: "Bank transfer was reversed", OperationKey: "reversal", ExpectedBalanceMinor: "46000", ExpectedRevision: "2"}
	type correctionResult struct {
		movement MovementID
		err      error
	}
	correctionResults := make(chan correctionResult, 1)
	allocationResults := make(chan error, 1)
	wg.Add(2)
	go func() {
		defer wg.Done()
		movement, err := s.CorrectDebtRepayment(ctx, actor, owner.WorkspaceID, correction)
		correctionResults <- correctionResult{movement, err}
	}()
	go func() {
		defer wg.Done()
		_, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, DebtRepaymentInput{MovementID: movement, Amount: "10.00", Locale: "en", OperationKey: "racing-allocation", ExpectedRevision: d.Revision})
		allocationResults <- err
	}()
	wg.Wait()
	corrected := <-correctionResults
	allocationErr := <-allocationResults
	if corrected.err != nil {
		t.Fatalf("correction race: %v", corrected.err)
	}
	if allocationErr != nil && !errors.Is(allocationErr, ErrConflict) && !errors.Is(allocationErr, ErrInvalidInput) {
		t.Fatalf("allocation race: %v", allocationErr)
	}
	again, err := s.CorrectDebtRepayment(ctx, actor, owner.WorkspaceID, correction)
	if err != nil || again != corrected.movement {
		t.Fatalf("correction retry: %v %v", again, err)
	}
	d, history, err = s.GetDebt(ctx, actor, owner.WorkspaceID, debt.ID)
	if err != nil || d.OutstandingMinor != 5000 || len(history) < 1 || len(history) > 2 {
		t.Fatalf("correction: %+v %+v %v", d, history, err)
	}
	for _, r := range history {
		if !r.Reversed {
			t.Fatalf("unreversed allocation: %+v", r)
		}
	}
	first, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "10.00", Locale: "en", EffectiveOn: "9998-01-01", Reference: "Scheduled transfer 1", OperationKey: "future-1", ExpectedBalanceMinor: "50000", ExpectedRevision: "3"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "10.00", Locale: "en", EffectiveOn: "9999-01-01", Reference: "Scheduled transfer 2", OperationKey: "future-2", ExpectedBalanceMinor: "50000", ExpectedRevision: "4"})
	if err != nil {
		t.Fatal(err)
	}
	d, err = s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, DebtRepaymentInput{MovementID: first, Amount: "10.00", Locale: "en", OperationKey: "future-repay-1", ExpectedRevision: d.Revision})
	if err != nil || d.OutstandingMinor != 5000 {
		t.Fatalf("scheduled repayment: %+v %v", d, err)
	}
	preview, err = s.PreviewDebtRepayment(ctx, actor, owner.WorkspaceID, debt.ID, DebtRepaymentInput{MovementID: second, Amount: "10.00", Locale: "en", ExpectedRevision: d.Revision})
	if err != nil || preview.EffectiveOn != "9999-01-01" || preview.OutstandingBeforeMinor != 4000 || preview.OutstandingAfterMinor != 3000 {
		t.Fatalf("scheduled preview: %+v %v", preview, err)
	}
}
