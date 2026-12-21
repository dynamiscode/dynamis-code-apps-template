package inventory

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestConsumptionSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testConsumption(t, db, config.SQLite)
}
func TestConsumptionPostgres(t *testing.T) { testConsumption(t, testdb.Postgres(t), config.Postgres) }
func testConsumption(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "consume@example.com", Password: "long-enough-password", WorkspaceName: "Consumption"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := finance.NewService(db, auth).CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "pieces", EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Purchase(ctx, actor, owner.WorkspaceID, entry, PurchaseInput{Quantity: 3, UnitCost: "1.25", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-01", Reason: "Historical purchase", OperationKey: "purchase", SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().Format("2006-01-02")
	in := ConsumptionInput{Quantity: 2, EffectiveOn: day, Reason: "Used", CategoryID: category.ID.String(), Classification: "variable", ExpectedRevision: 2, OperationKey: "consume"}
	for name, modify := range map[string]func(*ConsumptionInput){
		"reason":           func(v *ConsumptionInput) { v.Reason = " " },
		"category":         func(v *ConsumptionInput) { v.CategoryID = "" },
		"unknown category": func(v *ConsumptionInput) { v.CategoryID = transactions.CategoryID(999999).String() },
		"classification":   func(v *ConsumptionInput) { v.Classification = "other" },
	} {
		draft := in
		modify(&draft)
		if _, err = s.PreviewConsumption(ctx, actor, owner.WorkspaceID, entry, draft); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid preview %s: %v", name, err)
		}
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other consumption"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Consume(ctx, otherActor, other, entry, in, 0); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace consumption: %v", err)
	}
	if _, err = s.ConsumptionHistory(ctx, otherActor, other, entry); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace history: %v", err)
	}
	denied := identity.Principal{UserID: owner.UserID + 100000, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err = s.Consume(ctx, denied, owner.WorkspaceID, entry, in, 0); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied: %v", err)
	}
	if _, err = s.ConsumptionHistory(ctx, denied, owner.WorkspaceID, entry); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied history: %v", err)
	}
	var unknown catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Unknown cost') RETURNING id`, owner.WorkspaceID).Scan(&unknown); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, unknown, EnableInput{Unit: "pieces", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "unknown-opening"}); err != nil {
		t.Fatal(err)
	}
	uncosted := in
	uncosted.Quantity = 1
	uncosted.ExpectedRevision = 1
	uncosted.OperationKey = "uncosted"
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, unknown, uncosted, 0); !errors.Is(err, ErrUncostedStock) {
		t.Fatalf("uncosted: %v", err)
	}
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, entry+100000, in, 0); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("unknown item: %v", err)
	}
	backdated := in
	backdated.EffectiveOn = "2021-01-01"
	backdated.OperationKey = "backdated"
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, entry, backdated, 0); !errors.Is(err, ErrBackdatedCostConflict) {
		t.Fatalf("ambiguous backdated: %v", err)
	}
	var transactionsBefore, receiptsBefore, salesBefore int
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_receipt_allocations WHERE workspace_id=$1)`, owner.WorkspaceID).Scan(&transactionsBefore, &receiptsBefore); err != nil {
		t.Fatal(err)
	}
	var salesInstalled bool
	if driver == config.SQLite {
		err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='inventory_sales')`).Scan(&salesInstalled)
	} else {
		err = db.QueryRowContext(ctx, `SELECT to_regclass('inventory_sales') IS NOT NULL`).Scan(&salesInstalled)
	}
	if err != nil {
		t.Fatal(err)
	}
	if salesInstalled {
		if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&salesBefore); err != nil {
			t.Fatal(err)
		}
	}
	preview, err := s.PreviewConsumption(ctx, actor, owner.WorkspaceID, entry, in)
	if err != nil || len(preview.Amounts) != 1 || preview.Amounts[0].AmountMinor != 250 || preview.Stock.Quantity != 1 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	insufficient := in
	insufficient.Quantity = 4
	insufficient.OperationKey = "insufficient"
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, entry, insufficient, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("insufficient: %v", err)
	}
	invalid := in
	invalid.Quantity = 0
	invalid.OperationKey = "invalid"
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, entry, invalid, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid: %v", err)
	}
	var records int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inventory_consumptions WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&records); err != nil || records != 0 {
		t.Fatalf("failed writes: %d %v", records, err)
	}
	first, err := s.Consume(ctx, actor, owner.WorkspaceID, entry, in, 0)
	if err != nil || len(first.Amounts) != 1 || first.Amounts[0].AmountMinor != 250 || first.Stock.Quantity != 1 {
		t.Fatalf("consume: %+v %v", first, err)
	}
	replay, err := s.Consume(ctx, actor, owner.WorkspaceID, entry, in, 0)
	if err != nil || replay.ID != first.ID {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	changed := in
	changed.Quantity = 3
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, entry, changed, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched replay: %v", err)
	}
	stale := in
	stale.OperationKey = "stale"
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, entry, stale, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale: %v", err)
	}
	correction := ConsumptionInput{EffectiveOn: day, Reason: "Correction", ExpectedRevision: 3, OperationKey: "correct"}
	returned, err := s.Consume(ctx, actor, owner.WorkspaceID, entry, correction, first.ID)
	if err != nil || returned.Stock.Quantity != 3 || returned.CorrectionOf != first.ID || returned.Amounts[0].AmountMinor != 250 {
		t.Fatalf("correction: %+v %v", returned, err)
	}
	replayCorrection, err := s.Consume(ctx, actor, owner.WorkspaceID, entry, correction, first.ID)
	if err != nil || replayCorrection.ID != returned.ID {
		t.Fatalf("correction replay: %+v %v", replayCorrection, err)
	}
	history, err := s.ConsumptionHistory(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || len(history) != 2 {
		t.Fatalf("history: %+v %v", history, err)
	}
	correction.OperationKey = "second"
	correction.ExpectedRevision = 4
	if _, err = s.Consume(ctx, actor, owner.WorkspaceID, entry, correction, first.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("second correction: %v", err)
	}
	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for _, key := range []string{"race-a", "race-b"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			draft := in
			draft.OperationKey = key
			draft.ExpectedRevision = 4
			_, e := s.Consume(ctx, actor, owner.WorkspaceID, entry, draft, 0)
			outcomes <- e
		}(key)
	}
	wg.Wait()
	close(outcomes)
	successes, conflicts := 0, 0
	for e := range outcomes {
		if e == nil {
			successes++
		} else if errors.Is(e, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("race: %v", e)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("race: successes=%d conflicts=%d", successes, conflicts)
	}
	var transactionsAfter, receiptsAfter, movements, quantity int
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1),(SELECT COUNT(*) FROM finance_receipt_allocations WHERE workspace_id=$1),(SELECT COUNT(*) FROM inventory_consumptions WHERE workspace_id=$1 AND entry_id=$2),(SELECT SUM(quantity) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2)`, owner.WorkspaceID, entry).Scan(&transactionsAfter, &receiptsAfter, &movements, &quantity); err != nil {
		t.Fatal(err)
	}
	if transactionsBefore != transactionsAfter || receiptsBefore != receiptsAfter || movements != 3 || quantity != 1 {
		t.Fatalf("effects: transactions %d/%d receipts %d/%d consumptions %d quantity %d", transactionsBefore, transactionsAfter, receiptsBefore, receiptsAfter, movements, quantity)
	}
	if salesInstalled {
		var after int
		if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inventory_sales WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&after); err != nil || after != salesBefore {
			t.Fatalf("sale effects: %d/%d %v", salesBefore, after, err)
		}
	}
}
