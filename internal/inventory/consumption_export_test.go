package inventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestConsumptionExportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testConsumptionExport(t, db, config.SQLite)
}

func TestConsumptionExportPostgres(t *testing.T) {
	testConsumptionExport(t, testdb.Postgres(t), config.Postgres)
}

func testConsumptionExport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "consumption-export@example.com", Password: "long-enough-password", WorkspaceName: "Consumption export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	makeConsumption := func(workspace identity.WorkspaceID, principal identity.Principal, name string) Consumption {
		t.Helper()
		category, e := transactions.NewService(db, auth).ChangeCategory(ctx, principal, workspace, 0, "Materials", false)
		if e != nil {
			t.Fatal(e)
		}
		var entry catalog.EntryID
		if e = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,$2) RETURNING id`, workspace, name).Scan(&entry); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Enable(ctx, principal, workspace, entry, EnableInput{Unit: "pieces", Quantity: 2, EffectiveOn: "2021-01-01", OperationKey: "opening"}); e != nil {
			t.Fatal(e)
		}
		sources := testCostSources(t, ctx, s, principal, workspace, entry, 2)
		if _, e = s.RecordCostLot(ctx, principal, workspace, entry, CostLotInput{Quantity: 2, Sources: sources, UnitCost: "1.25", Currency: "USD", Locale: "en", AcquiredOn: "2020-12-01", Reference: "invoice", Reason: "Supported cost", Attested: true, OperationKey: "lot", ExpectedRevision: 1}); e != nil {
			t.Fatal(e)
		}
		value, e := s.Consume(ctx, principal, workspace, entry, ConsumptionInput{Quantity: 2, EffectiveOn: "2021-02-01", Reason: "Internal use", CategoryID: category.ID.String(), Classification: "variable", ExpectedRevision: 2, OperationKey: "private-consumption-operation"}, 0)
		if e != nil {
			t.Fatal(e)
		}
		return value
	}
	first := makeConsumption(owner.WorkspaceID, actor, "Exported item")
	correction, err := s.Consume(ctx, actor, owner.WorkspaceID, catalog.EntryID(first.EntryID), ConsumptionInput{EffectiveOn: "2021-03-01", Reason: "Correction", ExpectedRevision: 3, OperationKey: "private-correction-operation"}, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	var allocationSourceType, returnSourceType string
	var allocationSourceID, returnSourceID int64
	if err = db.QueryRowContext(ctx, `SELECT source_type,source_id FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, owner.WorkspaceID, first.EntryID, first.MovementID).Scan(&allocationSourceType, &allocationSourceID); err != nil || allocationSourceType != "consumption" || allocationSourceID != first.ID {
		t.Fatalf("allocation source link: %q %d %v", allocationSourceType, allocationSourceID, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT source_type,source_id FROM inventory_cost_returns WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, owner.WorkspaceID, first.EntryID, correction.MovementID).Scan(&returnSourceType, &returnSourceID); err != nil || returnSourceType != "consumption" || returnSourceID != correction.ID {
		t.Fatalf("return source link: %q %d %v", returnSourceType, returnSourceID, err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherConsumption := makeConsumption(other, otherActor, "Other private item")

	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Consumptions []struct {
			ID, MovementID int64
			CorrectionOf   *int64
		} `json:"inventoryConsumptions"`
		Amounts []struct {
			ConsumptionID int64
			AmountMinor   string
		} `json:"inventoryConsumptionAmounts"`
		Allocations []struct{ MovementID int64 } `json:"inventoryCostAllocations"`
		Returns     []struct{ MovementID int64 } `json:"inventoryCostReturns"`
	}
	if err = json.Unmarshal(document, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Consumptions) != 2 || result.Consumptions[0].ID != first.ID || result.Consumptions[1].ID != correction.ID || result.Consumptions[1].CorrectionOf == nil || *result.Consumptions[1].CorrectionOf != first.ID || len(result.Amounts) != 2 || result.Amounts[0].AmountMinor != "250" || len(result.Allocations) != 1 || result.Allocations[0].MovementID != first.MovementID || len(result.Returns) != 1 || result.Returns[0].MovementID != correction.MovementID {
		t.Fatalf("export missing source history: %s", document)
	}
	if !strings.Contains(string(document), `"sourceType":"consumption"`) {
		t.Fatalf("export missing persisted source links: %s", document)
	}
	if strings.Contains(string(document), "Other private item") || strings.Contains(string(document), "private-consumption-operation") || strings.Contains(string(document), "private-correction-operation") {
		t.Fatalf("export leaked unrelated or replay data: %s", document)
	}
	otherDocument, err := exporter.Export(ctx, otherActor, other, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var otherResult struct {
		Consumptions []struct {
			ID int64 `json:"id"`
		} `json:"inventoryConsumptions"`
	}
	if err = json.Unmarshal(otherDocument, &otherResult); err != nil || len(otherResult.Consumptions) != 1 || otherResult.Consumptions[0].ID != otherConsumption.ID {
		t.Fatalf("cross-workspace export contained wrong consumption: %s, %v", otherDocument, err)
	}
	for _, limit := range []struct{ records, bytes int }{{1, 4 << 20}, {1000, 1}} {
		limited := portability.NewService(db, driver, auth, limit.records, limit.bytes, nil)
		limited.AddSource(s)
		if partial, e := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(e, portability.ErrLimit) || len(partial) != 0 {
			t.Fatalf("bounded export returned partial output: %d, %v", len(partial), e)
		}
	}
	var readerID identity.UserID
	var memberID identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('consumption-reader@example.com','2020-01-01T00:00:00Z') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01T00:00:00Z') RETURNING id`, owner.WorkspaceID, readerID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'consumption-reader',1,'Inventory reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"inventory:read"},{"Permission":"catalog_entries:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'consumption-reader')`, owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, e := s.ExportSection(ctx, tx, reader, owner.WorkspaceID, 1000)
	tx.Rollback()
	if !errors.Is(e, identity.ErrForbidden) || sections != nil {
		t.Fatalf("denied source export returned partial data: %v %v", sections, e)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_cost_allocations SET source_type=NULL,source_id=NULL WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, owner.WorkspaceID, first.EntryID, first.MovementID); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	legacySections, _, legacyErr := s.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1000)
	tx.Rollback()
	if !errors.Is(legacyErr, identity.ErrForbidden) || legacySections != nil {
		t.Fatalf("legacy consumption source link must deny export: %v %v", legacySections, legacyErr)
	}

	report := finance.NewService(db, auth)
	for _, check := range []struct {
		day  string
		want int64
	}{{"2021-01-31", 0}, {"2021-02-28", 250}, {"2021-03-02", 0}} {
		position, e := report.Report(ctx, actor, owner.WorkspaceID, check.day)
		if e != nil {
			t.Fatal(e)
		}
		var total int64
		for _, group := range position.Currencies {
			if group.Currency == "USD" {
				for _, expense := range group.Expenses {
					if expense.Classification == "variable" {
						total += expense.RegisteredMinor
						if expense.PaidMinor != 0 || expense.OutstandingMinor != 0 {
							t.Fatalf("consumption created cash or payable: %+v", expense)
						}
						for _, source := range expense.Sources {
							if source.SourceType == "inventory_consumption" && source.CatalogEntryID != catalog.EntryID(first.EntryID).String() {
								t.Fatalf("consumption linked to wrong catalog item: %+v", source)
							}
						}
					}
				}
			}
		}
		if total != check.want {
			t.Fatalf("%s recognized %d, want %d", check.day, total, check.want)
		}
	}
	if _, err = db.ExecContext(ctx, `UPDATE inventory_consumption_amounts SET amount_minor=amount_minor+1 WHERE workspace_id=$1 AND consumption_id=$2`, owner.WorkspaceID, first.ID); err != nil {
		t.Fatal(err)
	}
	if partial, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) || len(partial) != 0 {
		t.Fatalf("inconsistent source export returned partial output: %d, %v", len(partial), err)
	}
	if _, err := report.Report(ctx, actor, owner.WorkspaceID, "2021-02-28"); !errors.Is(err, finance.ErrPositionUnresolved) {
		t.Fatalf("inconsistent source report: %v", err)
	}
}
