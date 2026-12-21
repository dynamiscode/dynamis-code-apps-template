package inventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestCostLotExportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCostLotExport(t, db, config.SQLite)
}

func TestCostLotExportPostgres(t *testing.T) {
	testCostLotExport(t, testdb.Postgres(t), config.Postgres)
}

func testCostLotExport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "cost-export@example.com", Password: "long-enough-password", WorkspaceName: "Cost export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Cost export item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	if _, err = service.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 2, EffectiveOn: "2021-01-01", OperationKey: "cost-export-opening"}); err != nil {
		t.Fatal(err)
	}
	var fileID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO files(workspace_id,owner_user_id,object_key,original_name,size,status,created_at,updated_at) VALUES($1,$2,'cost-export-evidence','invoice',1,'ready','2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	sources := testCostSources(t, ctx, service, actor, owner.WorkspaceID, entry, 2)
	if _, err = service.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: 2, Sources: sources, UnitCost: "1.23", Currency: "USD", Locale: "en", AcquiredOn: "2020-12-01", Reference: "invoice 42", Reason: "Historical cost", Attested: true, EvidenceFileID: fileID, OperationKey: "private-cost-operation", ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other cost export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var otherEntry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Other item') RETURNING id`, other).Scan(&otherEntry); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Enable(ctx, otherActor, other, otherEntry, EnableInput{Unit: "units", Quantity: 1, EffectiveOn: "2021-01-01", OperationKey: "other-opening"}); err != nil {
		t.Fatal(err)
	}
	otherSources := testCostSources(t, ctx, service, otherActor, other, otherEntry, 1)
	if _, err = service.RecordCostLot(ctx, otherActor, other, otherEntry, CostLotInput{Quantity: 1, Sources: otherSources, UnitCost: "1.00", Currency: "USD", Locale: "en", AcquiredOn: "2021-01-01", Reference: "other-private-reference", Reason: "reviewed", Attested: true, OperationKey: "other-lot", ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	consume := func(workspace identity.WorkspaceID, entry catalog.EntryID, operation string) []CostAllocation {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, allocations, err := ConsumeFIFOInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2021-01-02", Reason: "sale", OperationKey: operation, ExpectedRevision: 2, ActorID: owner.UserID})
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return allocations
	}
	consume(other, otherEntry, "other-private-sale")
	var readerID identity.UserID
	var memberID identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,'2020-01-01') RETURNING id`, "cost-export-reader@example.com").Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01') RETURNING id`, owner.WorkspaceID, readerID, identity.Member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'cost-export-reader',1,'Inventory reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"inventory:read"},{"Permission":"catalog_entries:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'cost-export-reader')`, owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	exportAs := func(principal identity.Principal, limit int) (map[string]any, int, error) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		return service.ExportSection(ctx, tx, principal, owner.WorkspaceID, limit)
	}
	export := func(limit int) (map[string]any, int, error) {
		return exportAs(actor, limit)
	}
	if sections, _, err := exportAs(reader, 20); err != nil || sections == nil {
		t.Fatalf("reader export without provenance: %v %v", sections, err)
	}
	sections, count, err := export(6)
	if err != nil || count != 5 {
		t.Fatalf("export count=%d err=%v", count, err)
	}
	data, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Lots []struct {
			ID            int64  `json:"id"`
			UnitCostMinor string `json:"unitCostMinor"`
			AcquiredOn    string `json:"acquiredOn"`
			RecordedOrder int64  `json:"recordedOrder"`
		} `json:"inventoryCostLots"`
		Sources []struct {
			LotID      int64 `json:"lotId"`
			Revision   int64 `json:"revision"`
			MovementID int64 `json:"movementId"`
			Quantity   int64 `json:"quantity"`
		} `json:"inventoryCostLotSources"`
		Revisions []struct {
			Reference         string `json:"reference"`
			Attested          bool   `json:"attested"`
			EvidenceFileID    string `json:"evidenceFileId"`
			EvidenceAvailable *bool  `json:"evidenceAvailable"`
		} `json:"inventoryCostLotRevisions"`
	}
	if err = json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Lots) != 1 || result.Lots[0].UnitCostMinor != "123" || result.Lots[0].AcquiredOn != "2020-12-01" || result.Lots[0].RecordedOrder <= 0 || len(result.Revisions) != 1 || result.Revisions[0].Reference != "invoice 42" || !result.Revisions[0].Attested || result.Revisions[0].EvidenceFileID != id.EncodeKey(id.TypeFile, fileID) || result.Revisions[0].EvidenceAvailable == nil || !*result.Revisions[0].EvidenceAvailable || strings.Contains(string(data), "private-cost-operation") {
		t.Fatalf("unexpected export: %s", data)
	}
	if len(result.Sources) != 1 || result.Sources[0].LotID != result.Lots[0].ID || result.Sources[0].Revision != 1 || result.Sources[0].MovementID != sources[0].MovementID || result.Sources[0].Quantity != 2 || strings.Contains(string(data), "other-private-reference") {
		t.Fatalf("unexpected source export: %s", data)
	}
	if partial, count, err := export(5); err != nil || partial != nil || count != 5 {
		t.Fatalf("bounded export: %v count=%d err=%v", partial, count, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE files SET status='failed' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, fileID); err != nil {
		t.Fatal(err)
	}
	sections, _, err = export(6)
	if err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	result.Revisions = nil
	if err = json.Unmarshal(data, &result); err != nil || len(result.Revisions) != 1 || result.Revisions[0].EvidenceFileID != "" || result.Revisions[0].EvidenceAvailable == nil || *result.Revisions[0].EvidenceAvailable {
		t.Fatalf("unavailable evidence: %s, %v", data, err)
	}
	allocations := consume(owner.WorkspaceID, entry, "private-sale")
	if sections, _, err := export(20); !errors.Is(err, identity.ErrForbidden) || sections != nil {
		t.Fatalf("allocation export must fail closed: %v %v", sections, err)
	}
	if sections, _, err := exportAs(reader, 20); !errors.Is(err, identity.ErrForbidden) || sections != nil {
		t.Fatalf("inventory reader must not receive a partial export with unresolved provenance: %v %v", sections, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ReturnCostAllocationsInTx(ctx, tx, owner.WorkspaceID, entry, CostMovementInput{Quantity: 1, EffectiveOn: "2021-01-03", Reason: "return", OperationKey: "private-return", ExpectedRevision: 3, ActorID: owner.UserID}, []CostReturnInput{{AllocationID: allocations[0].ID, Quantity: 1}})
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if sections, _, err := export(20); !errors.Is(err, identity.ErrForbidden) || sections != nil {
		t.Fatalf("return export must fail closed: %v %v", sections, err)
	}
}
