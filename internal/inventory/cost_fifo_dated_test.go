package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestDatedFIFOSQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testDatedFIFO(t, db, config.SQLite)
}

func TestDatedFIFOPostgres(t *testing.T) { testDatedFIFO(t, testdb.Postgres(t), config.Postgres) }

func testDatedFIFO(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "dated-fifo@example.com", Password: "long-enough-password", WorkspaceName: "Dated FIFO"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	newEntry := func(name string, quantity int64) catalog.EntryID {
		t.Helper()
		var entry catalog.EntryID
		if err := db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,$2) RETURNING id`, owner.WorkspaceID, name).Scan(&entry); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: quantity, EffectiveOn: "2020-01-02", OperationKey: name + "-opening"}); err != nil {
			t.Fatal(err)
		}
		return entry
	}
	record := func(entry catalog.EntryID, key, acquired string, quantity, revision int64) CostLot {
		t.Helper()
		lot, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: quantity, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, quantity), UnitCost: "1.00", Currency: "USD", Locale: "en", AcquiredOn: acquired, Reason: "invoice", Reference: "invoice", OperationKey: key, Attested: true, ExpectedRevision: revision})
		if err != nil {
			t.Fatal(err)
		}
		return lot
	}
	fifo := func(entry catalog.EntryID, cutoff string) ([]FIFOLot, error) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		return FIFOCostLotsInTx(ctx, tx, owner.WorkspaceID, entry, cutoff)
	}

	t.Run("dates revisions and ordering", func(t *testing.T) {
		entry := newEntry("dated", 2)
		first := record(entry, "dated-first", "2020-01-02", 1, 1)
		earlier := record(entry, "dated-earlier", "2020-01-01", 1, 2)
		supplier, err := finance.NewService(db, auth).CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Dated supplier"})
		if err != nil {
			t.Fatal(err)
		}
		category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Dated supplies", false)
		if err != nil {
			t.Fatal(err)
		}
		purchase := func(key, date string, revision int64) Purchase {
			t.Helper()
			p, err := s.Purchase(ctx, actor, owner.WorkspaceID, entry, PurchaseInput{Quantity: 1, UnitCost: "2.00", Currency: "USD", Locale: "en", EffectiveOn: date, DueOn: "2020-03-01", Reason: "invoice", OperationKey: key, SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: revision})
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		sameDay := purchase("dated-same-day", "2020-01-02", 3)
		later := purchase("dated-later", "2020-01-10", 4)
		assertLots := func(cutoff string, wantCost int64, includeLater bool) {
			t.Helper()
			lots, err := fifo(entry, cutoff)
			wantLen := 3
			if includeLater {
				wantLen++
			}
			if err != nil || len(lots) != wantLen {
				t.Fatalf("FIFO at %s: %+v %v", cutoff, lots, err)
			}
			if lots[0].Source != "explicit" || lots[0].ID != earlier.ID || lots[0].AcquiredOn != "2020-01-01" || lots[1].Source != "explicit" || lots[1].ID != first.ID || lots[1].AcquiredOn != "2020-01-02" || lots[1].UnitCostMinor != wantCost || lots[2].Source != "purchase" || lots[2].ID != sameDay.ID || (includeLater && lots[3].ID != later.ID) {
				t.Fatalf("FIFO order and prices at %s: %+v", cutoff, lots)
			}
		}
		assertLots("2020-01-05", 100, false)
		correction := CostLotCorrectionInput{Quantity: 1, Sources: first.Sources, UnitCost: "1.50", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-02", EffectiveOn: "2020-02-01", Reason: "correct invoice", Reference: "invoice", OperationKey: "dated-correction", Attested: true, ExpectedRevision: 5}
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, first.ID, correction); err != nil {
			t.Fatal(err)
		}
		assertLots("2020-01-05", 100, false)
		assertLots("2020-02-02", 150, true)
		for i, dates := range [][2]string{{"2020-01-01", "2020-01-01"}, {"2020-01-03", "2020-01-02"}} {
			bad := correction
			bad.AcquiredOn, bad.EffectiveOn = dates[0], dates[1]
			bad.OperationKey = fmt.Sprintf("dated-invalid-%d", i)
			bad.ExpectedRevision = 6
			if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, first.ID, bad); !errors.Is(err, ErrInvalidInput) && !errors.Is(err, ErrConflict) {
				t.Fatalf("correction before acquisition %v: %v", dates, err)
			}
			var revisions, stockRevision int64
			if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND lot_id=$2),(SELECT revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$3)`, owner.WorkspaceID, first.ID, entry).Scan(&revisions, &stockRevision); err != nil || revisions != 2 || stockRevision != 6 {
				t.Fatalf("rejected correction rollback: revisions=%d stock revision=%d err=%v", revisions, stockRevision, err)
			}
		}
		correction.UnitCost = "1.75"
		correction.EffectiveOn = "2020-01-15"
		correction.OperationKey = "dated-backdated-correction"
		correction.ExpectedRevision = 6
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, first.ID, correction); err != nil {
			t.Fatal(err)
		}
		assertLots("2020-01-05", 100, false)
		assertLots("2020-01-20", 175, true)
		assertLots("2020-02-02", 175, true)
		for _, cutoff := range []string{"", "2020-1-02", "9999-01-01"} {
			if _, err := fifo(entry, cutoff); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid cutoff %q: %v", cutoff, err)
			}
		}
		if _, err := db.ExecContext(ctx, `UPDATE inventory_purchase_lots SET consumed_quantity=1 WHERE workspace_id=$1 AND purchase_id=$2`, owner.WorkspaceID, sameDay.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := fifo(entry, "2020-01-05"); !errors.Is(err, ErrConflict) {
			t.Fatalf("consumed purchase in historical stock: %v", err)
		}
	})

	t.Run("historical source capacity", func(t *testing.T) {
		entry := newEntry("historical-source", 1)
		first := record(entry, "historical-source-first", "2020-01-02", 1, 1)
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: 1, EffectiveOn: "2020-02-01", Reason: "count", OperationKey: "historical-source-adjust", ExpectedRevision: 2}); err != nil {
			t.Fatal(err)
		}
		adjustment := testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 1)
		change := CostLotCorrectionInput{Quantity: 1, Sources: adjustment, UnitCost: "1.50", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-02", EffectiveOn: "2020-02-01", Reason: "correct source", Reference: "invoice", OperationKey: "historical-source-correction", Attested: true, ExpectedRevision: 3}
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, first.ID, change); err != nil {
			t.Fatal(err)
		}
		reuse := CostLotInput{Quantity: 1, Sources: first.Sources, UnitCost: "2.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "historical-source-reuse", Attested: true, ExpectedRevision: 4}
		if _, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, reuse); !errors.Is(err, ErrConflict) {
			t.Fatalf("reuse before release: %v", err)
		}
		reuse.AcquiredOn = change.EffectiveOn
		second, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, reuse)
		if err != nil {
			t.Fatalf("reuse on release date: %v", err)
		}
		backdated := change
		backdated.Sources = first.Sources
		backdated.EffectiveOn = "2020-01-15"
		backdated.OperationKey = "historical-source-backdated-correction"
		backdated.ExpectedRevision = 5
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, first.ID, backdated); !errors.Is(err, ErrConflict) {
			t.Fatalf("correction conflicting after its effective date: %v", err)
		}
		lots, err := fifo(entry, "2020-01-31")
		if err != nil || len(lots) != 1 || lots[0].ID != first.ID || lots[0].SourceMovementID != first.Sources[0].MovementID || lots[0].UnitCostMinor != 100 {
			t.Fatalf("FIFO before release: %+v %v", lots, err)
		}
		lots, err = fifo(entry, change.EffectiveOn)
		if err != nil || len(lots) != 2 || lots[0].ID != first.ID || lots[0].SourceMovementID != adjustment[0].MovementID || lots[0].UnitCostMinor != 150 || lots[1].ID != second.ID || lots[1].SourceMovementID != first.Sources[0].MovementID || lots[1].UnitCostMinor != 200 {
			t.Fatalf("FIFO on release: %+v %v", lots, err)
		}
	})

	t.Run("valuation lock serializes correction", func(t *testing.T) {
		entry := newEntry("locked", 1)
		lot := record(entry, "locked-lot", "2020-01-02", 1, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		before, err := FIFOCostLotsInTx(ctx, tx, owner.WorkspaceID, entry, "2020-02-02")
		if err != nil || len(before) != 1 || before[0].UnitCostMinor != 100 {
			t.Fatalf("locked valuation: %+v %v", before, err)
		}
		correction := CostLotCorrectionInput{Quantity: 1, Sources: lot.Sources, UnitCost: "1.50", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-02", EffectiveOn: "2020-02-01", Reason: "correct invoice", Reference: "invoice", OperationKey: "locked-correction", Attested: true, ExpectedRevision: 2}
		var blockerPID int
		if driver == config.Postgres {
			if err := tx.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&blockerPID); err != nil {
				t.Fatal(err)
			}
		}
		waitCount := db.Stats().WaitCount
		result := make(chan error, 1)
		updateCtx, cancelUpdate := context.WithTimeout(ctx, 10*time.Second)
		defer cancelUpdate()
		go func() {
			_, err := s.CorrectCostLot(updateCtx, actor, owner.WorkspaceID, entry, lot.ID, correction)
			result <- err
		}()
		blockedCtx, cancelBlocked := context.WithTimeout(ctx, 5*time.Second)
		defer cancelBlocked()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			blocked := db.Stats().WaitCount > waitCount
			if driver == config.Postgres {
				if err := db.QueryRowContext(blockedCtx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND $1=ANY(pg_blocking_pids(pid)))`, blockerPID).Scan(&blocked); err != nil {
					t.Fatalf("observe correction contention: %v", err)
				}
			}
			if blocked {
				break
			}
			select {
			case err := <-result:
				t.Fatalf("correction returned before reaching contention: %v", err)
			case <-blockedCtx.Done():
				t.Fatal("correction did not reach contention before deadline")
			case <-ticker.C:
			}
		}
		again, err := FIFOCostLotsInTx(ctx, tx, owner.WorkspaceID, entry, "2020-02-02")
		if err != nil || !reflect.DeepEqual(again, before) {
			t.Fatalf("valuation changed under lock: before=%+v after=%+v err=%v", before, again, err)
		}
		if err = tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-result:
			if err != nil {
				t.Fatalf("correction after lock release: %v", err)
			}
		case <-updateCtx.Done():
			t.Fatalf("correction did not finish: %v", updateCtx.Err())
		}
		after, err := fifo(entry, "2020-02-02")
		if err != nil || len(after) != 1 || after[0].UnitCostMinor != 150 {
			t.Fatalf("valuation after correction: %+v %v", after, err)
		}
	})

	t.Run("dated consumption and return preserve snapshots", func(t *testing.T) {
		entry := newEntry("dated-return", 3)
		lot := record(entry, "dated-return-lot", "2020-01-02", 3, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 2, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "dated-return-out", ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil || len(allocations) != 1 || allocations[0].LotID != lot.ID || allocations[0].SourceMovementID != lot.Sources[0].MovementID || allocations[0].Quantity != 2 || allocations[0].UnitCostMinor != 100 || allocations[0].Currency != "USD" || allocations[0].EffectiveOn != "2020-01-03" {
			tx.Rollback()
			t.Fatalf("consumption snapshot: %+v %v", allocations, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-04", Reason: "return", OperationKey: "dated-return-in", ExpectedRevision: 3, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-05", Reason: "second return", OperationKey: "dated-return-in-two", ExpectedRevision: 4, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var returned, snapshotCost int64
		var snapshotCurrency string
		if err := db.QueryRowContext(ctx, `SELECT SUM(quantity),MIN(unit_cost_minor),MIN(currency) FROM inventory_cost_returns WHERE workspace_id=$1 AND allocation_id=$2`, owner.WorkspaceID, allocations[0].ID).Scan(&returned, &snapshotCost, &snapshotCurrency); err != nil || returned != 2 || snapshotCost != 100 || snapshotCurrency != "USD" {
			t.Fatalf("return snapshots: quantity=%d cost=%d currency=%s err=%v", returned, snapshotCost, snapshotCurrency, err)
		}
		for _, tc := range []struct {
			day      string
			quantity int64
		}{{"2020-01-02", 3}, {"2020-01-03", 1}, {"2020-01-04", 2}, {"2020-01-05", 3}} {
			lots, err := fifo(entry, tc.day)
			if err != nil || len(lots) != 1 || lots[0].Quantity != tc.quantity || lots[0].UnitCostMinor != 100 || lots[0].Currency != "USD" {
				t.Fatalf("FIFO on %s: %+v %v", tc.day, lots, err)
			}
		}
		correction := CostLotCorrectionInput{Quantity: 3, Sources: lot.Sources, UnitCost: "1.50", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-02", EffectiveOn: "2020-01-06", Reason: "reprice", Reference: "review", Attested: true, OperationKey: "dated-return-correction", ExpectedRevision: 5}
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, lot.ID, correction); !errors.Is(err, ErrConflict) {
			t.Fatalf("correction after returned consumption: %v", err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-06", Reason: "duplicate return", OperationKey: "dated-return-duplicate", ExpectedRevision: 5, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
		if !errors.Is(err, ErrConflict) {
			tx.Rollback()
			t.Fatalf("duplicate return: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var count, revision int64
		if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2),(SELECT revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2)`, owner.WorkspaceID, entry).Scan(&count, &revision); err != nil || count != 4 || revision != 5 {
			t.Fatalf("rejected return rollback: movements=%d revision=%d err=%v", count, revision, err)
		}
	})

	t.Run("same-day partial return preserves sale cost", func(t *testing.T) {
		entry := newEntry("same-day-return", 3)
		lot := record(entry, "same-day-return-lot", "2020-01-01", 3, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 2, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "same-day-return-sale", ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil || len(allocations) != 1 || allocations[0].LotID != lot.ID || allocations[0].UnitCostMinor != 100 {
			tx.Rollback()
			t.Fatalf("original sale: %+v %v", allocations, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "partial return", OperationKey: "same-day-return-in", ExpectedRevision: 3, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatalf("same-day return: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var quantity, cost int64
		var currency string
		if err := db.QueryRowContext(ctx, `SELECT quantity,unit_cost_minor,currency FROM inventory_cost_returns WHERE workspace_id=$1 AND allocation_id=$2`, owner.WorkspaceID, allocations[0].ID).Scan(&quantity, &cost, &currency); err != nil || quantity != 1 || cost != 100 || currency != "USD" {
			t.Fatalf("same-day return snapshot: quantity=%d cost=%d currency=%s err=%v", quantity, cost, currency, err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 2 || stock.Revision != 4 || len(movements) != 3 {
			t.Fatalf("stock after same-day return: %+v movements=%+v err=%v", stock, movements, err)
		}
	})

	t.Run("return remains costed after unrelated uncosted receipt", func(t *testing.T) {
		entry := newEntry("return-uncosted-receipt", 2)
		lot := record(entry, "return-uncosted-receipt-lot", "2020-01-01", 2, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 2, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "return-uncosted-receipt-sale", ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil || len(allocations) != 1 || allocations[0].LotID != lot.ID {
			tx.Rollback()
			t.Fatalf("original sale: %+v %v", allocations, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: 1, EffectiveOn: "2020-01-04", Reason: "receipt", OperationKey: "return-uncosted-receipt-in", ExpectedRevision: 3}); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-05", Reason: "return", OperationKey: "return-uncosted-receipt-return", ExpectedRevision: 4, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatalf("return after uncosted receipt: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var quantity, cost int64
		var currency string
		if err := db.QueryRowContext(ctx, `SELECT quantity,unit_cost_minor,currency FROM inventory_cost_returns WHERE workspace_id=$1 AND allocation_id=$2`, owner.WorkspaceID, allocations[0].ID).Scan(&quantity, &cost, &currency); err != nil || quantity != 1 || cost != 100 || currency != "USD" {
			t.Fatalf("return snapshot: quantity=%d cost=%d currency=%s err=%v", quantity, cost, currency, err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 2 || stock.Revision != 5 || len(movements) != 4 {
			t.Fatalf("stock after return: %+v movements=%+v err=%v", stock, movements, err)
		}
	})

	t.Run("safe backdate preserves same-day sale and return", func(t *testing.T) {
		entry := newEntry("backdate-return", 4)
		lot := record(entry, "backdate-return-lot", "2020-01-01", 4, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, later, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 2, EffectiveOn: "2020-01-05", Reason: "sale", OperationKey: "backdate-return-sale", ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil || len(later) != 1 || later[0].LotID != lot.ID || later[0].Quantity != 2 {
			tx.Rollback()
			t.Fatalf("later sale: %+v %v", later, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-05", Reason: "return", OperationKey: "backdate-return-in", ExpectedRevision: 3, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: later[0].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatalf("same-day return: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, earlier, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "backdate-return-earlier", ExpectedRevision: 4, ActorID: owner.UserID})
		if err != nil || len(earlier) != 1 || earlier[0].LotID != lot.ID || earlier[0].UnitCostMinor != 100 {
			tx.Rollback()
			t.Fatalf("safe earlier sale: %+v %v", earlier, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var returned, cost int64
		if err := db.QueryRowContext(ctx, `SELECT quantity,unit_cost_minor FROM inventory_cost_returns WHERE workspace_id=$1 AND allocation_id=$2`, owner.WorkspaceID, later[0].ID).Scan(&returned, &cost); err != nil || returned != 1 || cost != 100 {
			t.Fatalf("later return changed: quantity=%d cost=%d err=%v", returned, cost, err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 2 || stock.Revision != 5 || len(movements) != 4 {
			t.Fatalf("stock after safe backdate: %+v movements=%+v err=%v", stock, movements, err)
		}
	})

	t.Run("same-day returns of one sale commute", func(t *testing.T) {
		entry := newEntry("unrelated-return", 2)
		first := record(entry, "unrelated-return-first", "2020-01-01", 1, 1)
		second := record(entry, "unrelated-return-second", "2020-01-02", 1, 2)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 2, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "unrelated-return-sale", ExpectedRevision: 3, ActorID: owner.UserID})
		if err != nil || len(allocations) != 2 || allocations[0].LotID != first.ID || allocations[1].LotID != second.ID {
			tx.Rollback()
			t.Fatalf("original sale: %+v %v", allocations, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "first return", OperationKey: "unrelated-return-first-in", ExpectedRevision: 4, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatalf("first return: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "second return", OperationKey: "unrelated-return-second-in", ExpectedRevision: 5, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[1].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatalf("second same-day return: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 2 || stock.Revision != 6 || len(movements) != 4 {
			t.Fatalf("stock after same-day returns: %+v movements=%+v err=%v", stock, movements, err)
		}
		for _, allocation := range allocations {
			var quantity, cost int64
			var currency string
			if err := db.QueryRowContext(ctx, `SELECT quantity,unit_cost_minor,currency FROM inventory_cost_returns WHERE workspace_id=$1 AND allocation_id=$2`, owner.WorkspaceID, allocation.ID).Scan(&quantity, &cost, &currency); err != nil || quantity != 1 || cost != 100 || currency != "USD" {
				t.Fatalf("return snapshot for allocation %d: quantity=%d cost=%d currency=%s err=%v", allocation.ID, quantity, cost, currency, err)
			}
		}
	})

	t.Run("ambiguous same-day return fails closed", func(t *testing.T) {
		entry := newEntry("ambiguous-return", 2)
		lot := record(entry, "ambiguous-return-lot", "2020-01-01", 2, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "ambiguous-return-sale", ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil || len(allocations) != 1 || allocations[0].LotID != lot.ID {
			tx.Rollback()
			t.Fatalf("original sale: %+v %v", allocations, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "receipt", OperationKey: "ambiguous-return-receipt", ExpectedRevision: 3}); err != nil {
			t.Fatal(err)
		}
		record(entry, "ambiguous-return-receipt-lot", "2020-01-03", 1, 4)
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "return", OperationKey: "ambiguous-return-in", ExpectedRevision: 5, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
		if !errors.Is(err, ErrConflict) {
			tx.Rollback()
			t.Fatalf("ambiguous same-day return: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 2 || stock.Revision != 5 || len(movements) != 3 {
			t.Fatalf("rejected same-day return changed stock: %+v movements=%+v err=%v", stock, movements, err)
		}
		var count int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inventory_cost_returns WHERE workspace_id=$1 AND allocation_id=$2`, owner.WorkspaceID, allocations[0].ID).Scan(&count); err != nil || count != 0 {
			t.Fatalf("rejected same-day return changed allocations: count=%d err=%v", count, err)
		}
	})

	t.Run("backdated consumption preserves later same-lot allocation", func(t *testing.T) {
		entry := newEntry("backdate-safe", 3)
		lot := record(entry, "backdate-safe-lot", "2020-01-01", 3, 1)
		consume := func(key, day string, revision int64) []CostAllocation {
			t.Helper()
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: day, Reason: "sale", OperationKey: key, ExpectedRevision: revision, ActorID: owner.UserID})
			if err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			return allocations
		}
		later := consume("backdate-safe-later", "2020-01-05", 2)
		earlier := consume("backdate-safe-earlier", "2020-01-03", 3)
		if len(later) != 1 || len(earlier) != 1 || later[0].LotID != lot.ID || earlier[0].LotID != lot.ID || later[0].SourceMovementID != lot.Sources[0].MovementID || earlier[0].SourceMovementID != lot.Sources[0].MovementID || later[0].Quantity != 1 || earlier[0].Quantity != 1 || later[0].UnitCostMinor != 100 || earlier[0].UnitCostMinor != 100 {
			t.Fatalf("backdated allocations: later=%+v earlier=%+v", later, earlier)
		}
		lots, err := fifo(entry, "2020-01-05")
		if err != nil || len(lots) != 1 || lots[0].ID != lot.ID || lots[0].Quantity != 1 {
			t.Fatalf("remaining valuation: %+v %v", lots, err)
		}
	})

	t.Run("later uncosted receipt does not block safe consumption", func(t *testing.T) {
		entry := newEntry("backdate-uncosted-receipt", 1)
		lot := record(entry, "backdate-uncosted-receipt-lot", "2020-01-01", 1, 1)
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: 1, EffectiveOn: "2020-02-01", Reason: "receipt", OperationKey: "backdate-uncosted-receipt-in", ExpectedRevision: 2}); err != nil {
			t.Fatal(err)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "backdate-uncosted-receipt-out", ExpectedRevision: 3, ActorID: owner.UserID})
		if err != nil || len(allocations) != 1 || allocations[0].LotID != lot.ID || allocations[0].Quantity != 1 || allocations[0].UnitCostMinor != 100 {
			tx.Rollback()
			t.Fatalf("safe consumption before uncosted receipt: %+v %v", allocations, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 1 || stock.Revision != 4 || len(movements) != 3 {
			t.Fatalf("stock after safe consumption: %+v movements=%+v err=%v", stock, movements, err)
		}
	})

	t.Run("backdated consumption cannot invalidate a later assignment", func(t *testing.T) {
		entry := newEntry("backdate-conflict", 2)
		first := record(entry, "backdate-conflict-first", "2020-01-01", 1, 1)
		second := record(entry, "backdate-conflict-second", "2020-01-02", 1, 2)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, later, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-05", Reason: "sale", OperationKey: "backdate-conflict-later", ExpectedRevision: 3, ActorID: owner.UserID})
		if err != nil || len(later) != 1 || later[0].LotID != first.ID {
			tx.Rollback()
			t.Fatalf("later allocation: %+v %v", later, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "backdate-conflict-earlier", ExpectedRevision: 4, ActorID: owner.UserID})
		if !errors.Is(err, ErrBackdatedCostConflict) || !errors.Is(err, ErrConflict) {
			tx.Rollback()
			t.Fatalf("invalidated later assignment: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 1 || stock.Revision != 4 || len(movements) != 2 {
			t.Fatalf("rejected consumption changed stock: %+v movements=%+v err=%v", stock, movements, err)
		}
		var count, lotID, quantity, cost int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*),MIN(lot_id),SUM(quantity),MIN(unit_cost_minor) FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2`, owner.WorkspaceID, entry).Scan(&count, &lotID, &quantity, &cost); err != nil || count != 1 || lotID != first.ID || quantity != 1 || cost != 100 {
			t.Fatalf("later allocation changed: count=%d lot=%d quantity=%d cost=%d err=%v", count, lotID, quantity, cost, err)
		}
		lots, err := fifo(entry, "2020-01-05")
		if err != nil || len(lots) != 1 || lots[0].ID != second.ID || lots[0].Quantity != 1 {
			t.Fatalf("valuation after rejected consumption: %+v %v", lots, err)
		}
	})

	t.Run("backdated consumption cannot create a later stock deficit", func(t *testing.T) {
		entry := newEntry("backdate-deficit", 2)
		lot := record(entry, "backdate-deficit-lot", "2020-01-01", 2, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, later, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 2, EffectiveOn: "2020-02-01", Reason: "sale", OperationKey: "backdate-deficit-later", ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil || len(later) != 1 || later[0].LotID != lot.ID || later[0].Quantity != 2 {
			tx.Rollback()
			t.Fatalf("later consumption: %+v %v", later, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-03", Reason: "sale", OperationKey: "backdate-deficit-earlier", ExpectedRevision: 3, ActorID: owner.UserID})
		if !errors.Is(err, ErrBackdatedCostConflict) || !errors.Is(err, ErrConflict) {
			tx.Rollback()
			t.Fatalf("later deficit: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 0 || stock.Revision != 3 || len(movements) != 2 {
			t.Fatalf("rejected deficit changed stock: %+v movements=%+v err=%v", stock, movements, err)
		}
		var count, quantity int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(quantity),0) FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2`, owner.WorkspaceID, entry).Scan(&count, &quantity); err != nil || count != 1 || quantity != 2 {
			t.Fatalf("rejected deficit changed allocations: count=%d quantity=%d err=%v", count, quantity, err)
		}
	})

	t.Run("ambiguous same-day consumption fails closed", func(t *testing.T) {
		entry := newEntry("backdate-same-day", 2)
		record(entry, "backdate-same-day-lot", "2020-01-01", 2, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-04", Reason: "sale", OperationKey: "backdate-same-day-first", ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-04", Reason: "sale", OperationKey: "backdate-same-day-second", ExpectedRevision: 3, ActorID: owner.UserID})
		if !errors.Is(err, ErrBackdatedCostConflict) {
			tx.Rollback()
			t.Fatalf("ambiguous same-day consumption: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 1 || stock.Revision != 3 || len(movements) != 2 {
			t.Fatalf("rejected same-day consumption changed stock: %+v movements=%+v err=%v", stock, movements, err)
		}
	})

	t.Run("backdated consumption cannot infer same-day acquisition order", func(t *testing.T) {
		entry := newEntry("backdate-source-day", 1)
		record(entry, "backdate-source-day-lot", "2020-01-02", 1, 1)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2020-01-02", Reason: "sale", OperationKey: "backdate-source-day-out", ExpectedRevision: 2, ActorID: owner.UserID})
		if !errors.Is(err, ErrBackdatedCostConflict) {
			tx.Rollback()
			t.Fatalf("ambiguous same-day acquisition: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 1 || stock.Revision != 2 || len(movements) != 1 {
			t.Fatalf("rejected acquisition-day consumption changed stock: %+v movements=%+v err=%v", stock, movements, err)
		}
	})

	t.Run("current-day consumption follows committed source", func(t *testing.T) {
		entry := newEntry("current-source-day", 0)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		day, err := today(ctx, tx, owner.WorkspaceID)
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: 1, EffectiveOn: day, Reason: "receipt", OperationKey: "current-source-day-in", ExpectedRevision: 1}); err != nil {
			t.Fatal(err)
		}
		lot := record(entry, "current-source-day-lot", day, 1, 2)
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: day, Reason: "sale", OperationKey: "current-source-day-out", ExpectedRevision: 3, ActorID: owner.UserID})
		if err != nil || len(allocations) != 1 || allocations[0].LotID != lot.ID || allocations[0].Quantity != 1 {
			tx.Rollback()
			t.Fatalf("current-day consumption: %+v %v", allocations, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("serialized current-day sales preserve FIFO snapshots", func(t *testing.T) {
		entry := newEntry("current-two-sales", 2)
		first := record(entry, "current-two-sales-first", "2020-01-01", 1, 1)
		second := record(entry, "current-two-sales-second", "2020-01-02", 1, 2)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		day, err := today(ctx, tx, owner.WorkspaceID)
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		_, firstSale, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: day, Reason: "first sale", OperationKey: "current-two-sales-out-first", ExpectedRevision: 3, ActorID: owner.UserID})
		if err != nil || len(firstSale) != 1 || firstSale[0].LotID != first.ID || firstSale[0].Quantity != 1 || firstSale[0].UnitCostMinor != 100 || firstSale[0].Currency != "USD" {
			tx.Rollback()
			t.Fatalf("first current-day sale: %+v %v", firstSale, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, secondSale, err := ConsumeFIFOInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: day, Reason: "second sale", OperationKey: "current-two-sales-out-second", ExpectedRevision: 4, ActorID: owner.UserID})
		if err != nil || len(secondSale) != 1 || secondSale[0].LotID != second.ID || secondSale[0].Quantity != 1 || secondSale[0].UnitCostMinor != 100 || secondSale[0].Currency != "USD" {
			tx.Rollback()
			t.Fatalf("second current-day sale: %+v %v", secondSale, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var lotID, sourceID, quantity, cost int64
		var currency, effective string
		if err := db.QueryRowContext(ctx, `SELECT lot_id,source_movement_id,quantity,unit_cost_minor,currency,effective_on FROM inventory_cost_allocations WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, firstSale[0].ID).Scan(&lotID, &sourceID, &quantity, &cost, &currency, &effective); err != nil || lotID != first.ID || sourceID != first.Sources[0].MovementID || quantity != 1 || cost != 100 || currency != "USD" || effective != day {
			t.Fatalf("first sale snapshot changed: lot=%d source=%d quantity=%d cost=%d currency=%s date=%s err=%v", lotID, sourceID, quantity, cost, currency, effective, err)
		}
		stock, movements, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 0 || stock.Revision != 5 || len(movements) != 3 {
			t.Fatalf("stock after current-day sales: %+v movements=%+v err=%v", stock, movements, err)
		}
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: day, Reason: "first sale return", OperationKey: "current-two-sales-return", ExpectedRevision: 5, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: firstSale[0].ID, Quantity: 1}})
		if err != nil {
			tx.Rollback()
			t.Fatalf("current-day return after another sale: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var returned, returnCost int64
		if err := db.QueryRowContext(ctx, `SELECT quantity,unit_cost_minor FROM inventory_cost_returns WHERE workspace_id=$1 AND allocation_id=$2`, owner.WorkspaceID, firstSale[0].ID).Scan(&returned, &returnCost); err != nil || returned != 1 || returnCost != 100 {
			t.Fatalf("current-day return snapshot: quantity=%d cost=%d err=%v", returned, returnCost, err)
		}
		stock, movements, err = s.Get(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || stock.Quantity != 1 || stock.Revision != 6 || len(movements) != 4 {
			t.Fatalf("stock after current-day return: %+v movements=%+v err=%v", stock, movements, err)
		}
	})

	t.Run("legacy unsourced lot requires reviewed attribution", func(t *testing.T) {
		entry := newEntry("legacy-unsourced", 1)
		lot := record(entry, "legacy-lot", "2020-01-02", 1, 1)
		if _, err := db.ExecContext(ctx, `DELETE FROM inventory_cost_lot_sources WHERE workspace_id=$1 AND lot_id=$2`, owner.WorkspaceID, lot.ID); err != nil {
			t.Fatal(err)
		}
		view, err := s.GetCostLots(ctx, actor, owner.WorkspaceID, entry)
		if err != nil || len(view.Lots) != 1 || len(view.Lots[0].Sources) != 0 {
			t.Fatalf("legacy attribution must remain unresolved: %+v %v", view, err)
		}
		if _, err := fifo(entry, "2020-01-03"); err == nil {
			t.Fatal("unsourced legacy lot valued")
		}
		correction := CostLotCorrectionInput{Quantity: 1, Sources: lot.Sources, UnitCost: "1.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-02", EffectiveOn: "2020-02-01", Reason: "reviewed opening record", Reference: "opening record", OperationKey: "legacy-reviewed", Attested: true, ExpectedRevision: 2}
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, lot.ID, correction); err != nil {
			t.Fatal(err)
		}
		if _, err := fifo(entry, "2020-01-03"); err == nil {
			t.Fatal("later review must not invent earlier attribution")
		}
		lots, err := fifo(entry, "2020-02-02")
		if err != nil || len(lots) != 1 || lots[0].UnitCostMinor != 100 {
			t.Fatalf("reviewed attribution: %+v %v", lots, err)
		}
	})

	t.Run("unknown age blocks historical valuation", func(t *testing.T) {
		entry := newEntry("unknown", 2)
		record(entry, "unknown-one", "2020-01-02", 1, 1)
		if _, err := fifo(entry, "2020-01-03"); !errors.Is(err, ErrUncostedStock) {
			t.Fatalf("unknown stock: %v", err)
		}
	})

	t.Run("consumption blocks historical valuation", func(t *testing.T) {
		entry := newEntry("consumed", 1)
		lot := record(entry, "consumed-one", "2020-01-02", 1, 1)
		if _, err := db.ExecContext(ctx, `UPDATE inventory_cost_lots SET consumed_quantity=1 WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, lot.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := fifo(entry, "2020-01-03"); !errors.Is(err, ErrConflict) {
			t.Fatalf("consumed historical stock: %v", err)
		}
	})

	t.Run("zero remaining consumption does not prove historical safety", func(t *testing.T) {
		entry := newEntry("returned", 1)
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: -1, EffectiveOn: "2020-01-03", Reason: "out", OperationKey: "returned-out", ExpectedRevision: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: 1, EffectiveOn: "2020-01-04", Reason: "back", OperationKey: "returned-back", ExpectedRevision: 2}); err != nil {
			t.Fatal(err)
		}
		lot := record(entry, "returned-cost", "2020-01-02", 1, 3)
		if _, err := fifo(entry, "2020-01-05"); !errors.Is(err, ErrConflict) {
			t.Fatalf("zero consumed counter with prior out and return must fail closed: %v", err)
		}
		correction := CostLotCorrectionInput{Quantity: 1, Sources: lot.Sources, UnitCost: "1.50", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-02", EffectiveOn: "2020-01-05", Reason: "correct invoice", Reference: "invoice", OperationKey: "returned-correction", Attested: true, ExpectedRevision: 4}
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, lot.ID, correction); !errors.Is(err, ErrConflict) {
			t.Fatalf("correction with ambiguous prior consumption must fail closed: %v", err)
		}
	})

	t.Run("later adjustments block historical valuation", func(t *testing.T) {
		for _, quantity := range []int64{-1, 1} {
			name := fmt.Sprintf("adjust-%d", quantity)
			entry := newEntry(name, 2)
			if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: quantity, EffectiveOn: "2020-02-01", Reason: "count", OperationKey: name + "-movement", ExpectedRevision: 1}); err != nil {
				t.Fatal(err)
			}
			record(entry, name+"-cost", "2020-01-02", 2+quantity, 2)
			lots, err := fifo(entry, "2020-01-03")
			if quantity < 0 && !errors.Is(err, ErrUncostedStock) {
				t.Fatalf("earlier units without cost: %+v %v", lots, err)
			}
			if quantity > 0 && (err != nil || len(lots) != 1 || lots[0].Quantity != 2) {
				t.Fatalf("later source excluded from cutoff: %+v %v", lots, err)
			}
		}
	})
}
