package inventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"strings"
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
	in := SaleInput{PriceID: price, Quantity: 1, ExpectedRevision: 1, ExpectedPriceRevision: 1, AgreedPrice: "0.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-02-01", Reason: "complimentary", OperationKey: "sale"}
	missingReason := in
	missingReason.Reason = ""
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, missingReason); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("backdated sale requires reason: %v", err)
	}
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, in); !errors.Is(err, ErrUncostedStock) {
		t.Fatalf("uncosted stock: %v", err)
	}
	_, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: 1, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 1), UnitCost: "1.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "cost", Attested: true, ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	in.ExpectedRevision = 2
	stalePrice := in
	stalePrice.ExpectedPriceRevision = 99
	if _, err = s.RecordSale(ctx, actor, owner.WorkspaceID, entry, stalePrice); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale catalog price: %v", err)
	}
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
	var allocationSourceType, returnSourceType string
	var allocationSourceID, returnSourceID int64
	if err = db.QueryRowContext(ctx, `SELECT source_type,source_id FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, owner.WorkspaceID, entry, sale.MovementID).Scan(&allocationSourceType, &allocationSourceID); err != nil || allocationSourceType != "sale" || allocationSourceID != sale.ID {
		t.Fatalf("allocation source link: %q %d %v", allocationSourceType, allocationSourceID, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT source_type,source_id FROM inventory_cost_returns WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, owner.WorkspaceID, entry, correction.MovementID).Scan(&returnSourceType, &returnSourceID); err != nil || returnSourceType != "sale" || returnSourceID != correction.ID {
		t.Fatalf("return source link: %q %d %v", returnSourceType, returnSourceID, err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other sales"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var otherEntry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Other') RETURNING id`, other).Scan(&otherEntry); err != nil {
		t.Fatal(err)
	}
	var otherPrice int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','2.00','USD','Default','') RETURNING id`, otherEntry).Scan(&otherPrice); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, otherActor, other, otherEntry, EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2020-01-01", OperationKey: "other-opening"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordCostLot(ctx, otherActor, other, otherEntry, CostLotInput{Quantity: 1, Sources: testCostSources(t, ctx, s, otherActor, other, otherEntry, 1), UnitCost: "1.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "other-secret-reference", OperationKey: "other-cost", Attested: true, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	otherSale := in
	otherSale.PriceID, otherSale.OperationKey, otherSale.Reason = otherPrice, "other-sale", "other-tenant-marker"
	if _, err = s.RecordSale(ctx, otherActor, other, otherEntry, otherSale); err != nil {
		t.Fatal(err)
	}
	var readerID identity.UserID
	var memberID identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,'2020-01-01T00:00:00Z') RETURNING id`, "sale-reader@example.com").Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01T00:00:00Z') RETURNING id`, owner.WorkspaceID, readerID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'sale-reader',1,'Sale reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"inventory:read"},{"Permission":"catalog_entries:read"},{"Permission":"currencies:read"},{"Permission":"members:read"},{"Permission":"exports:create"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'sale-reader')`, owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	original, found, err := s.saleExportSource(ctx, tx, actor, owner.WorkspaceID, entry, sale.ID)
	if err != nil || !found || original.kind != "sale" || original.id != sale.ID || original.movementID != sale.MovementID || original.originalID != 0 || original.originalMovementID != 0 {
		t.Fatalf("sale source: %+v %v %v", original, found, err)
	}
	original, found, err = s.saleExportSource(ctx, tx, actor, owner.WorkspaceID, entry, correction.ID)
	if err != nil || !found || original.kind != "sale" || original.id != correction.ID || original.movementID != correction.MovementID || original.originalID != sale.ID || original.originalMovementID != sale.MovementID {
		t.Fatalf("correction source: %+v %v %v", original, found, err)
	}
	_, found, err = s.saleExportSource(ctx, tx, actor, owner.WorkspaceID+1, entry, sale.ID)
	if err != nil || found {
		t.Fatalf("cross-workspace source: %v %v", found, err)
	}
	_, _, err = s.saleExportSource(ctx, tx, reader, owner.WorkspaceID, entry, sale.ID)
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("source without prices access: %v", err)
	}
	sections, count, err := s.exportSales(ctx, tx, actor, owner.WorkspaceID, map[string]any{}, 0, 1)
	if err != nil || sections != nil || count != 1 {
		t.Fatalf("bounded source export: %v %d %v", sections, count, err)
	}
	sections, count, err = s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000)
	if err != nil || sections == nil {
		t.Fatalf("authorized sale export: %v %v", sections, err)
	}
	raw, err := json.Marshal(sections)
	if err != nil || !strings.Contains(string(raw), `"inventorySales"`) || !strings.Contains(string(raw), `"inventoryCostAllocations"`) || !strings.Contains(string(raw), `"inventoryCostReturns"`) || !strings.Contains(string(raw), `"sourceType":"sale"`) || strings.Contains(string(raw), "other-tenant-marker") || strings.Contains(string(raw), "other-secret-reference") {
		t.Fatalf("sale export: %s %v", raw, err)
	}
	bounded, boundedCount, err := s.ExportSection(ctx, tx, actor, owner.WorkspaceID, count)
	if err != nil || bounded != nil || boundedCount != count {
		t.Fatalf("bounded sale export: %v count=%d want=%d err=%v", bounded, boundedCount, count, err)
	}
	denied, _, err := s.ExportSection(ctx, tx, reader, owner.WorkspaceID, 1000)
	if !errors.Is(err, identity.ErrForbidden) || denied != nil {
		t.Fatalf("denied sale export: %v %v", denied, err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_cost_allocations SET source_type=NULL,source_id=NULL WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, owner.WorkspaceID, entry, sale.MovementID); err != nil {
		t.Fatal(err)
	}
	if legacy, _, err := s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000); !errors.Is(err, identity.ErrForbidden) || legacy != nil {
		t.Fatalf("legacy allocation source link must deny export: %v %v", legacy, err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_cost_allocations SET source_type='sale',source_id=$4 WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, owner.WorkspaceID, entry, sale.MovementID, sale.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_cost_returns SET source_type='other' WHERE workspace_id=$1 AND movement_id=$2`, owner.WorkspaceID, correction.MovementID); err != nil {
		t.Fatal(err)
	}
	if unknown, _, err := s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000); !errors.Is(err, identity.ErrForbidden) || unknown != nil {
		t.Fatalf("unknown return source link must deny export: %v %v", unknown, err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_cost_returns SET source_type='sale' WHERE workspace_id=$1 AND movement_id=$2`, owner.WorkspaceID, correction.MovementID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM inventory_cost_returns WHERE workspace_id=$1 AND movement_id=$2`, owner.WorkspaceID, correction.MovementID); err != nil {
		t.Fatal(err)
	}
	invalid, _, err := s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000)
	if !errors.Is(err, identity.ErrForbidden) || invalid != nil {
		t.Fatalf("missing return provenance must deny export: %v %v", invalid, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	body, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil || !strings.Contains(string(body), `"inventorySales"`) || strings.Contains(string(body), "other-tenant-marker") {
		t.Fatalf("workspace sale export: %s %v", body, err)
	}
	body, err = exporter.Export(ctx, reader, owner.WorkspaceID, identity.AuditContext{})
	if !errors.Is(err, identity.ErrForbidden) || len(body) != 0 {
		t.Fatalf("workspace denied export returned partial output: %q %v", body, err)
	}
	limited := portability.NewService(db, driver, auth, 1, 4<<20, nil)
	limited.AddSource(s)
	body, err = limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if !errors.Is(err, portability.ErrLimit) || len(body) != 0 {
		t.Fatalf("bounded workspace export returned partial output: %q %v", body, err)
	}
	byteLimited := portability.NewService(db, driver, auth, 1000, 64, nil)
	byteLimited.AddSource(s)
	body, err = byteLimited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if !errors.Is(err, portability.ErrLimit) || len(body) != 0 {
		t.Fatalf("byte-bounded workspace export returned partial output: %q %v", body, err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, key := range []string{"race-one", "race-two"} {
		go func(key string) {
			<-start
			attempt := in
			attempt.ExpectedRevision = correction.Stock.Revision
			attempt.EffectiveOn = "2020-02-03"
			attempt.OperationKey = key
			_, err := s.RecordSale(ctx, actor, owner.WorkspaceID, entry, attempt)
			results <- err
		}(key)
	}
	close(start)
	success, conflicts := 0, 0
	for range 2 {
		switch err := <-results; {
		case err == nil:
			success++
		case errors.Is(err, ErrConflict):
			conflicts++
		default:
			t.Fatalf("final-unit sale: %v", err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("final-unit sale: %d successes, %d conflicts", success, conflicts)
	}
}
