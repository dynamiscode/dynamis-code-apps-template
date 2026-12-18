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

func TestOpeningDebtSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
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
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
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
	if _, err := db.ExecContext(ctx, `DELETE FROM clients WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, client); err == nil {
		t.Fatal("deleted client with debt")
	}
}

func TestDebtRepaymentSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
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
	movement, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "40.00", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Bank transfer", OperationKey: "movement", ExpectedBalanceMinor: "50000", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	debt, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Lender", Direction: "owe", Principal: "50.00", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Existing loan", OperationKey: "debt"})
	if err != nil {
		t.Fatal(err)
	}
	input := DebtRepaymentInput{MovementID: movement, Amount: "30.00", Locale: "en", OperationKey: "repayment", ExpectedRevision: 1}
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
}
