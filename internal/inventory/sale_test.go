package inventory

import (
	"context"
	"database/sql"
	"errors"
	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"testing"
)

func TestSaleSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testSale(t, db, config.SQLite)
}
func TestSalePostgres(t *testing.T) { testSale(t, testdb.Postgres(t), config.Postgres) }
func testSale(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "sale-test@example.com", Password: "long-enough-password", WorkspaceName: "Sale"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Sale item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	var price int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','2.00','USD','Default','') RETURNING id`, entry).Scan(&price); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	in := SaleInput{PriceID: price, Quantity: 1, ExpectedRevision: 1, AgreedPrice: "0.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-02-01", Reason: "complimentary", OperationKey: "sale"}
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, in); !errors.Is(err, ErrUncostedStock) {
		t.Fatalf("uncosted stock: %v", err)
	}
	_, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: 1, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 1), UnitCost: "1.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "cost", Attested: true, ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	in.ExpectedRevision = 2
	sale, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, in)
	if err != nil || sale.Stock.Quantity != 0 || sale.AgreedPriceMinor != 0 || sale.ListedPriceMinor == nil || *sale.ListedPriceMinor != 200 {
		t.Fatalf("sale: %+v %v", sale, err)
	}
	replay, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, in)
	if err != nil || replay.ID != sale.ID {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	changed := in
	changed.Quantity = 2
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	var receipts int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&receipts); err != nil || receipts != 0 {
		t.Fatalf("unexpected receipts: %d %v", receipts, err)
	}
	correction, err := s.CorrectSale(ctx, actor, owner.WorkspaceID, entry, sale.ID, SaleCorrectionInput{EffectiveOn: "2020-02-02", Reason: "cancel", OperationKey: "cancel", ExpectedRevision: 3})
	if err != nil || correction.Stock.Quantity != 1 || correction.CorrectionOf != sale.ID {
		t.Fatalf("correction: %+v %v", correction, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	original, found, err := s.saleExportSource(ctx, tx, actor, owner.WorkspaceID, entry, sale.MovementID)
	if err != nil || !found || original != 0 {
		t.Fatalf("sale source: %d %v %v", original, found, err)
	}
	original, found, err = s.saleExportSource(ctx, tx, actor, owner.WorkspaceID, entry, correction.MovementID)
	if err != nil || !found || original != sale.MovementID {
		t.Fatalf("correction source: %d %v %v", original, found, err)
	}
	_, found, err = s.saleExportSource(ctx, tx, actor, owner.WorkspaceID+1, entry, sale.MovementID)
	if err != nil || found {
		t.Fatalf("cross-workspace source: %v %v", found, err)
	}
	_, _, err = s.saleExportSource(ctx, tx, identity.Principal{}, owner.WorkspaceID, entry, sale.MovementID)
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("denied source: %v", err)
	}
	sections, count, err := s.exportSales(ctx, tx, actor, owner.WorkspaceID, map[string]any{}, 0, 1)
	if err != nil || sections != nil || count != 1 {
		t.Fatalf("bounded source export: %v %d %v", sections, count, err)
	}
}
