package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestTransferAndCorrection(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testTransferAndCorrection(t, db, config.SQLite)
}

func TestTransferAndCorrectionPostgres(t *testing.T) {
	testTransferAndCorrection(t, testdb.Postgres(t), config.Postgres)
}

func testTransferAndCorrection(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "transfers@example.com", Password: "long-enough-password", WorkspaceName: "Transfers"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, auth)
	create := func(name, amount string) Account {
		a, err := svc.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: name, Currency: "USD", OpeningAmount: amount, Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "opening", OperationKey: name})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	source, destination := create("source", "100.00"), create("destination", "0.00")
	input := TransferInput{AccountID: source.ID, DestinationAccountID: destination.ID, Amount: "20.00", Locale: "en", EffectiveOn: "2021-01-01", OperationKey: "transfer", ExpectedBalanceMinor: "10000", ExpectedRevision: "1", ExpectedDestinationBalanceMinor: "0", ExpectedDestinationRevision: "1"}
	same := input
	same.DestinationAccountID = source.ID
	if _, err := svc.Transfer(ctx, actor, owner.WorkspaceID, same); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("same account: %v", err)
	}
	missing := input
	missing.DestinationAccountID = AccountID(999999999)
	if _, err := svc.Transfer(ctx, actor, owner.WorkspaceID, missing); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("missing account: %v", err)
	}
	currencies := currency.NewService(db, auth)
	if err := currencies.SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	euro, err := svc.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "euro", Currency: "EUR", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "opening", OperationKey: "euro"})
	if err != nil {
		t.Fatal(err)
	}
	mismatch := input
	mismatch.DestinationAccountID = euro.ID
	if _, err := svc.Transfer(ctx, actor, owner.WorkspaceID, mismatch); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("mismatched currency: %v", err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Transfer(ctx, otherActor, other, input); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("foreign account: %v", err)
	}
	result, err := svc.Transfer(ctx, actor, owner.WorkspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := svc.Transfer(ctx, actor, owner.WorkspaceID, input)
	if err != nil || replay != result {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	changed := input
	changed.Amount = "21.00"
	if _, err := svc.Transfer(ctx, actor, owner.WorkspaceID, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	a, history, err := svc.Get(ctx, actor, owner.WorkspaceID, source.ID)
	if err != nil || a.BalanceMinor != 8000 || len(history) != 2 || history[1].CounterpartMovementID != result.DestinationMovementID {
		t.Fatalf("source: %+v %+v %v", a, history, err)
	}
	correction := TransferInput{AccountID: source.ID, TransferID: result.ID, EffectiveOn: "2021-02-01", Reason: "duplicate", OperationKey: "correction", ExpectedBalanceMinor: "8000", ExpectedRevision: "2", ExpectedDestinationBalanceMinor: "2000", ExpectedDestinationRevision: "2"}
	corrected, err := svc.Transfer(ctx, actor, owner.WorkspaceID, correction)
	if err != nil {
		t.Fatal(err)
	}
	replay, err = svc.Transfer(ctx, actor, owner.WorkspaceID, correction)
	if err != nil || replay != corrected {
		t.Fatalf("correction replay: %+v %v", replay, err)
	}
	a, history, err = svc.Get(ctx, actor, owner.WorkspaceID, source.ID)
	if err != nil || a.BalanceMinor != 10000 || len(history) != 3 || !history[1].Corrected || history[2].OriginalMovementID != result.SourceMovementID {
		t.Fatalf("correction: %+v %+v %v", a, history, err)
	}
	b, _, err := svc.Get(ctx, actor, owner.WorkspaceID, destination.ID)
	if err != nil || b.BalanceMinor != 0 {
		t.Fatalf("destination: %+v %v", b, err)
	}
	oversized := input
	oversized.Amount = "101.00"
	oversized.OperationKey = "oversized"
	oversized.ExpectedRevision = "3"
	oversized.ExpectedDestinationRevision = "3"
	if _, err := svc.Transfer(ctx, actor, owner.WorkspaceID, oversized); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("negative balance: %v", err)
	}
	a, _, err = svc.Get(ctx, actor, owner.WorkspaceID, source.ID)
	if err != nil || a.BalanceMinor != 10000 {
		t.Fatalf("failed transfer changed balance: %+v %v", a, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("transfer created transaction: %d %v", count, err)
	}
	concurrent := input
	concurrent.OperationKey = "concurrent"
	concurrent.ExpectedRevision = "3"
	concurrent.ExpectedDestinationRevision = "3"
	var wg sync.WaitGroup
	var results [2]TransferResult
	var errs [2]error
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = svc.Transfer(ctx, actor, owner.WorkspaceID, concurrent)
		}(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0] != results[1] {
		t.Fatalf("concurrent replay: %+v %v", results, errs)
	}
	large := create("large", "90071992547409.93")
	largeDestination := create("large-destination", "0.00")
	largeInput := TransferInput{AccountID: large.ID, DestinationAccountID: largeDestination.ID, Amount: "90071992547409.93", Locale: "en", EffectiveOn: "2021-01-01", OperationKey: "large-transfer", ExpectedBalanceMinor: "9007199254740993", ExpectedRevision: "1", ExpectedDestinationBalanceMinor: "0", ExpectedDestinationRevision: "1"}
	if _, err := svc.Transfer(ctx, actor, owner.WorkspaceID, largeInput); err != nil {
		t.Fatalf("exact large transfer: %v", err)
	}
	largeResult, _, err := svc.Get(ctx, actor, owner.WorkspaceID, largeDestination.ID)
	if err != nil || largeResult.BalanceMinor != 9007199254740993 {
		t.Fatalf("exact large balance: %+v %v", largeResult, err)
	}
	encoded, err := json.Marshal(largeResult)
	if err != nil || !strings.Contains(string(encoded), `"balanceMinor":"9007199254740993"`) {
		t.Fatalf("serialized balance lost precision: %s %v", encoded, err)
	}
}
