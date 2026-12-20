package inventory

import (
	"context"
	"database/sql"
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

func TestConsumptionTwoLotsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testConsumptionTwoLots(t, db, config.SQLite)
}

func TestConsumptionTwoLotsPostgres(t *testing.T) {
	testConsumptionTwoLots(t, testdb.Postgres(t), config.Postgres)
}

func testConsumptionTwoLots(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "fifo-consumption@example.com", Password: "long-enough-password", WorkspaceName: "FIFO consumption"}, identity.AuditContext{})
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
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'FIFO item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	if _, err = service.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "pieces", EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	purchase := PurchaseInput{Quantity: 2, UnitCost: "1.25", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-01", Reason: "First lot", OperationKey: "first", SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: 1}
	first, err := service.Purchase(ctx, actor, owner.WorkspaceID, entry, purchase)
	if err != nil {
		t.Fatal(err)
	}
	purchase.Quantity, purchase.UnitCost, purchase.EffectiveOn, purchase.DueOn, purchase.Reason, purchase.OperationKey, purchase.ExpectedRevision = 3, "2.50", "2021-01-02", "2021-01-02", "Second lot", "second", 2
	second, err := service.Purchase(ctx, actor, owner.WorkspaceID, entry, purchase)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().Format("2006-01-02")
	input := ConsumptionInput{Quantity: 3, EffectiveOn: day, Reason: "Use", CategoryID: category.ID.String(), Classification: "variable", ExpectedRevision: 3, OperationKey: "consume"}
	consumed, err := service.Consume(ctx, actor, owner.WorkspaceID, entry, input, 0)
	if err != nil || consumed.Stock.Quantity != 2 || len(consumed.Amounts) != 1 || consumed.Amounts[0].Currency != "USD" || consumed.Amounts[0].AmountMinor != 500 {
		t.Fatalf("consume: %+v %v", consumed, err)
	}
	rows, err := db.QueryContext(ctx, `SELECT lot_id,quantity,unit_cost_minor FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3 ORDER BY recorded_order`, owner.WorkspaceID, entry, consumed.MovementID)
	if err != nil {
		t.Fatal(err)
	}
	var lots [2][3]int64
	index := 0
	for rows.Next() {
		if index == len(lots) {
			rows.Close()
			t.Fatal("unexpected extra allocation")
		}
		if err = rows.Scan(&lots[index][0], &lots[index][1], &lots[index][2]); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		index++
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	if index != 2 || lots[0] != [3]int64{first.ID, 2, 125} || lots[1] != [3]int64{second.ID, 1, 250} {
		t.Fatalf("FIFO allocations: %+v", lots)
	}
	replay, err := service.Consume(ctx, actor, owner.WorkspaceID, entry, input, 0)
	if err != nil || replay.ID != consumed.ID {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	correction := ConsumptionInput{EffectiveOn: day, Reason: "Undo", ExpectedRevision: 4, OperationKey: "correction"}
	returned, err := service.Consume(ctx, actor, owner.WorkspaceID, entry, correction, consumed.ID)
	if err != nil || returned.Stock.Quantity != 5 || len(returned.Amounts) != 1 || returned.Amounts[0].AmountMinor != 500 || returned.CorrectionOf != consumed.ID {
		t.Fatalf("correction: %+v %v", returned, err)
	}
	returnedAgain, err := service.Consume(ctx, actor, owner.WorkspaceID, entry, correction, consumed.ID)
	if err != nil || returnedAgain.ID != returned.ID {
		t.Fatalf("correction replay: %+v %v", returnedAgain, err)
	}
	var returnCount, returnQuantity, remainingFirst, remainingSecond int64
	if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM inventory_cost_returns WHERE workspace_id=$1 AND movement_id=$2),(SELECT COALESCE(SUM(quantity),0) FROM inventory_cost_returns WHERE workspace_id=$1 AND movement_id=$2),(SELECT consumed_quantity FROM inventory_purchase_lots WHERE workspace_id=$1 AND purchase_id=$3),(SELECT consumed_quantity FROM inventory_purchase_lots WHERE workspace_id=$1 AND purchase_id=$4)`, owner.WorkspaceID, returned.MovementID, first.ID, second.ID).Scan(&returnCount, &returnQuantity, &remainingFirst, &remainingSecond); err != nil {
		t.Fatal(err)
	}
	if returnCount != 2 || returnQuantity != 3 || remainingFirst != 0 || remainingSecond != 0 {
		t.Fatalf("returns: count=%d quantity=%d consumed=%d/%d", returnCount, returnQuantity, remainingFirst, remainingSecond)
	}
}
