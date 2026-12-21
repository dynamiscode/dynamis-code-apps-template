package inventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestPurchaseExportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testPurchaseExport(t, db, config.SQLite)
}

func TestPurchaseExportPostgres(t *testing.T) {
	testPurchaseExport(t, testdb.Postgres(t), config.Postgres)
}

func testPurchaseExport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "purchase-export@example.com", Password: "long-enough-password", WorkspaceName: "Purchase export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err := db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Export item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'manual',NULL,'USD','Standard','')`, entry); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	if _, err := service.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 2, EffectiveOn: "2021-01-01", OperationKey: "export-opening"}); err != nil {
		t.Fatal(err)
	}
	financeService := finance.NewService(db, auth)
	supplier, err := financeService.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Export supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	purchase, err := service.Purchase(ctx, actor, owner.WorkspaceID, entry, PurchaseInput{
		Quantity: 1, UnitCost: "90071992547409.93", Currency: "USD", Locale: "en",
		EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Backdated",
		Reference: "supplier invoice", SupplierID: supplier.ID, CategoryID: category.ID.String(),
		OperationKey: "private-operation-key", ExpectedRevision: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	export := func(actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		return service.ExportSection(ctx, tx, actor, workspace, limit)
	}
	sections, count, err := export(actor, owner.WorkspaceID, 6)
	if err != nil || count != 5 {
		t.Fatalf("purchase export count=%d err=%v", count, err)
	}
	encoded, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Purchases []struct {
			ID            int64  `json:"id"`
			SupplierID    string `json:"supplierId"`
			UnitCostMinor string `json:"unitCostMinor"`
			PayableID     int64  `json:"payableId"`
			MovementID    int64  `json:"movementId"`
			Reference     string `json:"reference"`
		} `json:"inventoryPurchases"`
		Lots []struct {
			PurchaseID    int64  `json:"purchaseId"`
			UnitCostMinor string `json:"unitCostMinor"`
		} `json:"inventoryPurchaseLots"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Purchases) != 1 || result.Purchases[0].ID != purchase.ID || result.Purchases[0].SupplierID != supplier.ID.String() || result.Purchases[0].PayableID != purchase.PayableID || result.Purchases[0].MovementID == 0 || result.Purchases[0].Reference != "supplier invoice" || result.Purchases[0].UnitCostMinor != "9007199254740993" || len(result.Lots) != 1 || result.Lots[0].PurchaseID != purchase.ID || result.Lots[0].UnitCostMinor != "9007199254740993" {
		t.Fatalf("purchase export: %s", encoded)
	}
	if strings.Contains(string(encoded), "private-") {
		t.Fatalf("export leaked replay data: %s", encoded)
	}
	if partial, count, err := export(actor, owner.WorkspaceID, 5); err != nil || partial != nil || count != 5 {
		t.Fatalf("bounded export: %v count=%d err=%v", partial, count, err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(currency.NewService(db, auth))
	exporter.AddSource(catalog.NewService(db, auth, nil))
	exporter.AddSource(transactions.NewService(db, auth))
	exporter.AddSource(financeService)
	exporter.AddSource(service)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatalf("workspace export: %v", err)
	}
	var full map[string]json.RawMessage
	if err := json.Unmarshal(document, &full); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"inventoryPurchases", "inventoryPurchaseLots", "catalogEntries", "suppliers", "financePayables"} {
		if len(full[key]) == 0 || string(full[key]) == "[]" {
			t.Fatalf("workspace export missing %s: %s", key, document)
		}
	}
	limited := portability.NewService(db, driver, auth, 1000, 1, nil)
	limited.AddSource(service)
	if partial, err := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("byte-limited export: %d bytes, %v", len(partial), err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherSections, _, err := export(otherActor, other, 5)
	if err != nil {
		t.Fatal(err)
	}
	otherJSON, err := json.Marshal(otherSections)
	if err != nil || strings.Contains(string(otherJSON), "supplier invoice") {
		t.Fatalf("cross-workspace export: %s %v", otherJSON, err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,$2) RETURNING id`, "purchase-export-reader@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,$4) RETURNING id`, owner.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'purchase-export-reader',1,'Inventory reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"inventory:read"},{"Permission":"catalog_entries:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'purchase-export-reader')`, owner.WorkspaceID, member); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if partial, _, err := export(reader, owner.WorkspaceID, 6); !errors.Is(err, identity.ErrForbidden) || partial != nil {
		t.Fatalf("export with hidden purchase references: %v %v", partial, err)
	}
	account, err := financeService.Create(ctx, actor, owner.WorkspaceID, finance.CreateInput{Name: "Cash", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "purchase-export-account"})
	if err != nil {
		t.Fatal(err)
	}
	immediate, err := service.Purchase(ctx, actor, owner.WorkspaceID, entry, PurchaseInput{
		Quantity: 1, UnitCost: "10.00", Currency: "USD", Locale: "en",
		EffectiveOn: "2021-02-01", Reason: "Backdated", Reference: "cash invoice",
		SupplierID: supplier.ID, AccountID: account.ID, CategoryID: category.ID.String(),
		PaymentMethod: "cash", OperationKey: "private-immediate", ExpectedRevision: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	document, err = exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatalf("immediate purchase workspace export: %v", err)
	}
	var paid struct {
		Purchases []struct {
			ID                int64  `json:"id"`
			AccountMovementID string `json:"accountMovementId"`
		} `json:"inventoryPurchases"`
		Movements []struct {
			ID string `json:"id"`
		} `json:"financeAccountMovements"`
	}
	if err := json.Unmarshal(document, &paid); err != nil {
		t.Fatal(err)
	}
	movementID := finance.MovementID(immediate.AccountMovementID).String()
	foundPurchase, foundMovement := false, false
	for _, p := range paid.Purchases {
		foundPurchase = foundPurchase || (p.ID == immediate.ID && p.AccountMovementID == movementID)
	}
	for _, m := range paid.Movements {
		foundMovement = foundMovement || m.ID == movementID
	}
	if !foundPurchase || !foundMovement {
		t.Fatalf("missing linked immediate purchase or movement: %s", document)
	}
}
