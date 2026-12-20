package inventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCostLotsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCostLots(t, db, config.SQLite)
}

func TestCostLotsPostgres(t *testing.T) { testCostLots(t, testdb.Postgres(t), config.Postgres) }

func testCostSources(t *testing.T, ctx context.Context, s *Service, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, quantity int64) []LotSourceInput {
	t.Helper()
	lots, err := s.GetCostLots(ctx, actor, workspace, entry)
	if err != nil {
		t.Fatal(err)
	}
	var sources []LotSourceInput
	for _, source := range lots.Sources {
		n := min(quantity, source.AvailableQuantity)
		if n > 0 {
			sources = append(sources, LotSourceInput{MovementID: source.MovementID, Quantity: n})
			quantity -= n
		}
		if quantity == 0 {
			return sources
		}
	}
	t.Fatalf("insufficient test source capacity: %d", quantity)
	return nil
}

func testCostLots(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "inventory-cost@example.com", Password: "long-enough-password", WorkspaceName: "Costs"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 2, EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	currencyService := currency.NewService(db, auth)
	configured := []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "JPY", Decimals: 0}, {Code: "BHD", Decimals: 3}}
	if err = currencyService.SetCurrencies(ctx, actor, owner.WorkspaceID, configured); err != nil {
		t.Fatal(err)
	}
	costView, err := s.GetCostLots(ctx, actor, owner.WorkspaceID, entry)
	if err != nil {
		t.Fatal(err)
	}
	precision := make(map[string]int, len(costView.Currencies))
	for _, c := range costView.Currencies {
		precision[c.Code] = c.Decimals
	}
	jpy, hasJPY := precision["JPY"]
	if len(precision) != 3 || !hasJPY || jpy != 0 || precision["USD"] != 2 || precision["BHD"] != 3 {
		t.Fatalf("configured currency precision = %+v", costView.Currencies)
	}
	if _, err = db.ExecContext(ctx, `UPDATE workspace_currencies SET decimals=4 WHERE workspace_id=$1 AND code='BHD'`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	costView, err = s.GetCostLots(ctx, actor, owner.WorkspaceID, entry)
	if err != nil {
		t.Fatalf("mixed currency precision: %v", err)
	}
	precision = make(map[string]int, len(costView.Currencies))
	for _, c := range costView.Currencies {
		precision[c.Code] = c.Decimals
	}
	jpy, hasJPY = precision["JPY"]
	_, hasBHD := precision["BHD"]
	if len(precision) != 2 || !hasJPY || jpy != 0 || precision["USD"] != 2 || hasBHD {
		t.Fatalf("available currency precision = %+v", costView.Currencies)
	}
	if _, err = db.ExecContext(ctx, `UPDATE workspace_currencies SET decimals=3 WHERE workspace_id=$1 AND code='BHD'`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err = currencyService.SetCurrencies(ctx, actor, owner.WorkspaceID, configured[:1]); err != nil {
		t.Fatal(err)
	}
	in := CostLotInput{Quantity: 1, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 1), UnitCost: "1.25", Currency: "USD", Locale: "en", AcquiredOn: "2019-01-01", Reference: "invoice", Reason: "opening evidence", OperationKey: "cost-one", Attested: true, ExpectedRevision: 1}
	bad := in
	bad.UnitCost = "1.001"
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("precision: %v", err)
	}
	bad = in
	bad.Attested = false
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("attestation: %v", err)
	}
	bad = in
	bad.EvidenceFileID = 999999
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, bad); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("missing file: %v", err)
	}
	bad = in
	bad.Currency = "EUR"
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("disabled currency: %v", err)
	}
	var fileID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO files(workspace_id,owner_user_id,object_key,original_name,size,status,created_at,updated_at) VALUES($1,$2,'cost-evidence','invoice',1,'ready','2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	in.EvidenceFileID = fileID
	first, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, in)
	if err != nil || first.UnitCostMinor != 125 || first.EvidenceFileID != fileID {
		t.Fatalf("record: %+v %v", first, err)
	}
	replay, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, in)
	if err != nil || replay.ID != first.ID {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	bad = in
	bad.Quantity = 2
	bad.Sources = []LotSourceInput{{MovementID: in.Sources[0].MovementID, Quantity: 2}}
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	lots, err := s.GetCostLots(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || lots.UncostedQuantity != 1 || lots.Stock.Revision != 2 {
		t.Fatalf("stock: %+v %v", lots, err)
	}
	if len(lots.Lots) != 1 || lots.Lots[0].EvidenceAvailable == nil || !*lots.Lots[0].EvidenceAvailable || lots.Lots[0].EvidenceFileID != fileID {
		t.Fatalf("accessible evidence: %+v", lots.Lots)
	}
	if _, err = db.ExecContext(ctx, `UPDATE files SET status='failed' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, fileID); err != nil {
		t.Fatal(err)
	}
	unavailable, err := s.GetCostLots(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || len(unavailable.Lots) != 1 || unavailable.Lots[0].EvidenceAvailable == nil || *unavailable.Lots[0].EvidenceAvailable || unavailable.Lots[0].EvidenceFileID != 0 {
		t.Fatalf("unavailable evidence: %+v %v", unavailable, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE files SET status='ready' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, fileID); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	day, err := today(ctx, tx, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_stock SET revision=revision WHERE workspace_id=$1 AND entry_id=$2`, owner.WorkspaceID, entry); err != nil {
		t.Fatal(err)
	}
	_, err = FIFOCostLotsInTx(ctx, tx, owner.WorkspaceID, entry, day)
	tx.Rollback()
	if !errors.Is(err, ErrUncostedStock) {
		t.Fatalf("unknown stock must block FIFO: %v", err)
	}
	fs := finance.NewService(db, auth)
	supplier, err := fs.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := s.Purchase(ctx, actor, owner.WorkspaceID, entry, PurchaseInput{Quantity: 1, UnitCost: "2.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-01-01", DueOn: "2020-01-31", Reason: "Backdated purchase", OperationKey: "purchase", SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: 2})
	if err != nil {
		t.Fatal(err)
	}
	in.Quantity = 2
	in.Sources = []LotSourceInput{{MovementID: first.Sources[0].MovementID, Quantity: 2}}
	in.OperationKey = "too-many"
	in.ExpectedRevision = 3
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, in); !errors.Is(err, ErrConflict) {
		t.Fatalf("double costing: %v", err)
	}
	in.Quantity = 1
	in.Sources = testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 1)
	in.OperationKey = "cost-two"
	in.AcquiredOn = "2020-01-01"
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, in); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	day, err = today(ctx, tx, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_stock SET revision=revision WHERE workspace_id=$1 AND entry_id=$2`, owner.WorkspaceID, entry); err != nil {
		t.Fatal(err)
	}
	fifo, err := FIFOCostLotsInTx(ctx, tx, owner.WorkspaceID, entry, day)
	tx.Rollback()
	if err != nil || len(fifo) != 3 || fifo[0].ID != first.ID || fifo[1].Source != "purchase" || fifo[1].ID != purchase.ID || fifo[2].Source != "explicit" {
		t.Fatalf("FIFO: %+v %v", fifo, err)
	}
	if _, err = s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: -1, EffectiveOn: "2020-01-02", Reason: "count", OperationKey: "unsafe", ExpectedRevision: 4}); !errors.Is(err, ErrConflict) {
		t.Fatalf("valued adjustment: %v", err)
	}
	correction := CostLotCorrectionInput{Quantity: 1, Sources: first.Sources, UnitCost: "1.50", Currency: "USD", Locale: "en", AcquiredOn: "2019-01-01", EffectiveOn: "2020-02-01", Reason: "correct invoice", Reference: "invoice 2", OperationKey: "correct", Attested: true, ExpectedRevision: 4}
	corrected, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, first.ID, correction)
	if err != nil || corrected.UnitCostMinor != 150 || corrected.EvidenceAvailable != nil {
		t.Fatalf("correct: %+v %v", corrected, err)
	}
	encoded, err := json.Marshal(corrected)
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err = json.Unmarshal(encoded, &response); err != nil {
		t.Fatal(err)
	}
	if _, exists := response["evidenceAvailable"]; exists {
		t.Fatalf("no evidence must omit availability: %s", encoded)
	}
	var revisions int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND lot_id=$2`, owner.WorkspaceID, first.ID).Scan(&revisions); err != nil || revisions != 2 {
		t.Fatalf("revision history: %d %v", revisions, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE inventory_cost_lots SET consumed_quantity=1 WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, first.ID); err != nil {
		t.Fatal(err)
	}
	correction.OperationKey = "consumed"
	correction.ExpectedRevision = 5
	if _, err = s.CorrectCostLot(ctx, actor, owner.WorkspaceID, entry, first.ID, correction); !errors.Is(err, ErrConflict) {
		t.Fatalf("consumed correction: %v", err)
	}

	var futureEntry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Future') RETURNING id`, owner.WorkspaceID).Scan(&futureEntry); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, futureEntry, EnableInput{Unit: "units", Quantity: 2, EffectiveOn: "2020-01-01", OperationKey: "future-opening"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Adjust(ctx, actor, owner.WorkspaceID, futureEntry, AdjustInput{Quantity: -1, EffectiveOn: "9999-01-01", Reason: "scheduled count", OperationKey: "future-adjust", ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	future := in
	future.Quantity = 2
	future.Sources = testCostSources(t, ctx, s, actor, owner.WorkspaceID, futureEntry, 2)
	future.EvidenceFileID = 0
	future.OperationKey = "future-cost"
	future.ExpectedRevision = 2
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, futureEntry, future); !errors.Is(err, ErrConflict) {
		t.Fatalf("future over-allocation: %v", err)
	}
	var count, revision int64
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_cost_lots WHERE workspace_id=$1 AND entry_id=$2),(SELECT revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2)`, owner.WorkspaceID, futureEntry).Scan(&count, &revision); err != nil || count != 0 || revision != 2 {
		t.Fatalf("failed allocation must roll back: count=%d revision=%d err=%v", count, revision, err)
	}
	future.Quantity = 1
	future.Sources = testCostSources(t, ctx, s, actor, owner.WorkspaceID, futureEntry, 1)
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, futureEntry, future); err != nil {
		t.Fatalf("safe future allocation: %v", err)
	}

	var memberID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('cost-member@example.com','2020-01-01') RETURNING id`).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01')`, owner.WorkspaceID, memberID, identity.Member); err != nil {
		t.Fatal(err)
	}
	member := identity.Principal{UserID: memberID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err = s.GetCostLots(ctx, member, owner.WorkspaceID, entry); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member read: %v", err)
	}
	future.OperationKey = "member-cost"
	future.ExpectedRevision = 3
	if _, err = s.RecordCostLot(ctx, member, owner.WorkspaceID, futureEntry, future); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member write: %v", err)
	}

	var raceEntry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Race') RETURNING id`, owner.WorkspaceID).Scan(&raceEntry); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, raceEntry, EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "race-opening"}); err != nil {
		t.Fatal(err)
	}
	future.Sources = testCostSources(t, ctx, s, actor, owner.WorkspaceID, raceEntry, 1)
	results := make(chan error, 2)
	for _, key := range []string{"race-a", "race-b"} {
		request := future
		request.OperationKey = key
		request.ExpectedRevision = 1
		go func() { _, e := s.RecordCostLot(ctx, actor, owner.WorkspaceID, raceEntry, request); results <- e }()
	}
	succeeded, conflicts := 0, 0
	for range 2 {
		e := <-results
		if e == nil {
			succeeded++
		} else if errors.Is(e, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("concurrent allocation: %v", e)
		}
	}
	if succeeded != 1 || conflicts != 1 {
		t.Fatalf("concurrent allocation: %d successes, %d conflicts", succeeded, conflicts)
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(quantity),0) FROM inventory_cost_lots WHERE workspace_id=$1 AND entry_id=$2`, owner.WorkspaceID, raceEntry).Scan(&count, &revision); err != nil || count != 1 || revision != 1 {
		t.Fatalf("race persisted count=%d quantity=%d err=%v", count, revision, err)
	}

	t.Run("partial multi-source allocation and correction", func(t *testing.T) {
		var item catalog.EntryID
		if err := db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Sources') RETURNING id`, owner.WorkspaceID).Scan(&item); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Enable(ctx, actor, owner.WorkspaceID, item, EnableInput{Unit: "units", Quantity: 3, EffectiveOn: "2020-01-01", OperationKey: "sources-opening"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Adjust(ctx, actor, owner.WorkspaceID, item, AdjustInput{Quantity: 2, EffectiveOn: "2020-01-02", Reason: "count", OperationKey: "sources-adjust", ExpectedRevision: 1}); err != nil {
			t.Fatal(err)
		}
		var opening, adjustment int64
		if err := db.QueryRowContext(ctx, `SELECT (SELECT id FROM inventory_movements WHERE workspace_id=$1 AND operation_key='sources-opening'),(SELECT id FROM inventory_movements WHERE workspace_id=$1 AND operation_key='sources-adjust')`, owner.WorkspaceID).Scan(&opening, &adjustment); err != nil {
			t.Fatal(err)
		}
		input := CostLotInput{Quantity: 3, Sources: []LotSourceInput{{MovementID: opening, Quantity: 2}, {MovementID: adjustment, Quantity: 1}}, UnitCost: "2.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reference: "reviewed", Reason: "opening records", Attested: true, OperationKey: "sources-lot", ExpectedRevision: 2}
		for _, sources := range [][]LotSourceInput{
			nil,
			{{MovementID: opening, Quantity: 2}},
			{{MovementID: opening, Quantity: 1}, {MovementID: opening, Quantity: 2}},
			{{MovementID: opening, Quantity: 3}, {MovementID: adjustment, Quantity: 0}},
		} {
			bad := input
			bad.Sources = sources
			if _, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, item, bad); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid allocation %+v: %v", sources, err)
			}
		}
		lot, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, item, input)
		if err != nil {
			t.Fatal(err)
		}
		view, err := s.GetCostLots(ctx, actor, owner.WorkspaceID, item)
		if err != nil || len(view.Sources) != 2 || len(view.Lots) != 1 || len(view.Lots[0].Sources) != 2 || view.Sources[0].AvailableQuantity != 1 || view.Sources[1].AvailableQuantity != 1 {
			t.Fatalf("partial sources: %+v %v", view, err)
		}
		over := input
		over.Quantity = 2
		over.Sources = []LotSourceInput{{MovementID: opening, Quantity: 2}}
		over.ExpectedRevision = 3
		over.OperationKey = "sources-over"
		if _, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, item, over); !errors.Is(err, ErrConflict) {
			t.Fatalf("source over-allocation: %v", err)
		}
		var count, revision int64
		if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_cost_lots WHERE workspace_id=$1 AND entry_id=$2),(SELECT revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2)`, owner.WorkspaceID, item).Scan(&count, &revision); err != nil || count != 1 || revision != 3 {
			t.Fatalf("over-allocation rollback: lots=%d revision=%d err=%v", count, revision, err)
		}
		correction := CostLotCorrectionInput{Quantity: 3, Sources: []LotSourceInput{{MovementID: opening, Quantity: 1}, {MovementID: adjustment, Quantity: 2}}, UnitCost: "2.50", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", EffectiveOn: "2020-02-01", Reference: "reviewed", Reason: "correct allocation", Attested: true, OperationKey: "sources-correction", ExpectedRevision: 3}
		if _, err := s.CorrectCostLot(ctx, actor, owner.WorkspaceID, item, lot.ID, correction); err != nil {
			t.Fatal(err)
		}
		view, err = s.GetCostLots(ctx, actor, owner.WorkspaceID, item)
		if err != nil || view.Sources[0].AvailableQuantity != 2 || view.Sources[1].AvailableQuantity != 0 || len(view.Lots[0].Sources) != 2 {
			t.Fatalf("corrected source capacity: %+v %v", view, err)
		}
		var oldQuantity int64
		if err := db.QueryRowContext(ctx, `SELECT quantity FROM inventory_cost_lot_sources WHERE workspace_id=$1 AND lot_id=$2 AND revision=1 AND movement_id=$3`, owner.WorkspaceID, lot.ID, opening).Scan(&oldQuantity); err != nil || oldQuantity != 2 {
			t.Fatalf("original attribution: %d %v", oldQuantity, err)
		}
		foreign := input
		foreign.Quantity = 1
		foreign.Sources = []LotSourceInput{{MovementID: first.Sources[0].MovementID, Quantity: 1}}
		foreign.OperationKey = "sources-wrong-entry"
		foreign.ExpectedRevision = 4
		if _, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, item, foreign); err == nil {
			t.Fatal("accepted another item's source")
		}
		other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other source workspace"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
		if err != nil {
			t.Fatal(err)
		}
		var otherEntry catalog.EntryID
		if err := db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Other source') RETURNING id`, other).Scan(&otherEntry); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Enable(ctx, otherActor, other, otherEntry, EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "other-source-opening"}); err != nil {
			t.Fatal(err)
		}
		foreign.Sources = testCostSources(t, ctx, s, otherActor, other, otherEntry, 1)
		foreign.OperationKey = "sources-wrong-workspace"
		if _, err := s.RecordCostLot(ctx, actor, owner.WorkspaceID, item, foreign); err == nil {
			t.Fatal("accepted another workspace's source")
		}
	})
}
