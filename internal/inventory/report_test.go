package inventory

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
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

func TestCurrentInventoryReportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCurrentInventoryReport(t, db, config.SQLite)
}

func TestCurrentInventoryReportPostgres(t *testing.T) {
	testCurrentInventoryReport(t, testdb.Postgres(t), config.Postgres)
}

func testCurrentInventoryReport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "inventory-report@example.com", Password: "long-enough-password", WorkspaceName: "Inventory report"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if err = currency.NewService(db, auth).SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Report item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	var priceID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_prices(entry_id,mode,amount,currency,variant,eligibility) VALUES($1,'fixed','5.00','USD','Standard','') RETURNING id`, entry).Scan(&priceID); err != nil {
		t.Fatal(err)
	}
	_ = priceID
	threshold := int64(10)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "units", Quantity: 10, Threshold: &threshold, EffectiveOn: "2020-01-01", OperationKey: "report-opening"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, entry, CostLotInput{Quantity: 10, Sources: testCostSources(t, ctx, s, actor, owner.WorkspaceID, entry, 10), UnitCost: "2.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "invoice", OperationKey: "report-cost", Attested: true, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	var uncosted catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Uncosted item') RETURNING id`, owner.WorkspaceID).Scan(&uncosted); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, uncosted, EnableInput{Unit: "units", Quantity: 2, EffectiveOn: "2020-01-01", OperationKey: "report-uncosted"}); err != nil {
		t.Fatal(err)
	}
	var mixed catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Mixed currency item') RETURNING id`, owner.WorkspaceID).Scan(&mixed); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, mixed, EnableInput{Unit: "units", Quantity: 5, EffectiveOn: "2020-01-01", OperationKey: "report-mixed"}); err != nil {
		t.Fatal(err)
	}
	firstMixedSources := testCostSources(t, ctx, s, actor, owner.WorkspaceID, mixed, 2)
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, mixed, CostLotInput{Quantity: 2, Sources: firstMixedSources, UnitCost: "2.00", Currency: "USD", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "usd-lot", OperationKey: "report-mixed-usd", Attested: true, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	secondMixedSources := testCostSources(t, ctx, s, actor, owner.WorkspaceID, mixed, 3)
	if _, err = s.RecordCostLot(ctx, actor, owner.WorkspaceID, mixed, CostLotInput{Quantity: 3, Sources: secondMixedSources, UnitCost: "1.50", Currency: "EUR", Locale: "en", AcquiredOn: "2020-01-01", Reason: "invoice", Reference: "eur-lot", OperationKey: "report-mixed-eur", Attested: true, ExpectedRevision: 2}); err != nil {
		t.Fatal(err)
	}
	table, err := s.CurrentInventoryReport(ctx, actor, owner.WorkspaceID, "name_asc")
	if err != nil {
		t.Fatal(err)
	}
	if table.Title != "Current inventory" || table.Role != "owner" || len(table.Rows) != 4 {
		t.Fatalf("inventory report: %+v", table)
	}
	rowsByName := func(name string) [][]string {
		t.Helper()
		var result [][]string
		for _, candidate := range table.Rows {
			if candidate[1] == name {
				result = append(result, candidate)
			}
		}
		return result
	}
	reportRows := rowsByName("Report item")
	if len(reportRows) != 1 {
		t.Fatalf("report item rows: %+v", reportRows)
	}
	row := reportRows[0]
	if row[3] != "10" || row[4] != "10" || row[5] != "yes" || row[6] != "USD" || row[7] != "2.00" || row[8] != "20.00" || row[9] != "valued" || row[10] != "5.00" || row[11] != "fixed" || row[12] != "USD" || row[13] != "Standard" {
		t.Fatalf("costed inventory row: %v", row)
	}
	uncostedRows := rowsByName("Uncosted item")
	if len(uncostedRows) != 1 || uncostedRows[0][3] != "2" || uncostedRows[0][7] != "" || uncostedRows[0][8] != "" || uncostedRows[0][9] != "unavailable" {
		t.Fatalf("uncosted inventory row: %+v", uncostedRows)
	}
	mixedRows := rowsByName("Mixed currency item")
	if len(mixedRows) != 2 {
		t.Fatalf("mixed currency rows: %+v", mixedRows)
	}
	if mixedRows[0][6] != "EUR" || mixedRows[0][3] != "3" || mixedRows[0][7] != "1.50" || mixedRows[0][8] != "4.50" || mixedRows[1][6] != "USD" || mixedRows[1][3] != "2" || mixedRows[1][7] != "2.00" || mixedRows[1][8] != "4.00" {
		t.Fatalf("mixed currency quantities or totals duplicated: %+v", mixedRows)
	}
	ordered, err := s.CurrentInventoryReport(ctx, actor, owner.WorkspaceID, "quantity_desc")
	if err != nil || len(ordered.Rows) != 4 || ordered.Rows[0][1] != "Report item" {
		t.Fatalf("ordered inventory report: %+v %v", ordered, err)
	}
	if _, err = s.CurrentInventoryReport(ctx, actor, owner.WorkspaceID, "bogus"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid order: %v", err)
	}
	var deniedUser int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password_hash,created_at) SELECT 'inventory-report-denied@example.com',password_hash,created_at FROM users WHERE id=$1 RETURNING id`, owner.UserID).Scan(&deniedUser); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,'viewer','2021-01-01')`, owner.WorkspaceID, deniedUser); err != nil {
		t.Fatal(err)
	}
	denied := identity.Principal{UserID: identity.UserID(deniedUser), WorkspaceID: owner.WorkspaceID, Role: identity.Viewer}
	if _, err = s.CurrentInventoryReport(ctx, denied, owner.WorkspaceID, ""); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized inventory report: %v", err)
	}
	inventoryReader := func(email, roleID, grants string) identity.Principal {
		t.Helper()
		var user identity.UserID
		if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,'2024-01-01') RETURNING id`, email).Scan(&user); err != nil {
			t.Fatal(err)
		}
		var member identity.MemberID
		if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2024-01-01') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,$2,1,$3,'[]',$4)`, owner.WorkspaceID, roleID, roleID, grants); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,$3)`, owner.WorkspaceID, member, roleID); err != nil {
			t.Fatal(err)
		}
		return identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	}
	reader := inventoryReader("inventory-report-reader@example.com", "report-inventory-reader", `[{"Permission":"inventory:read"},{"Permission":"catalog_entries:read"},{"Permission":"prices:read"},{"Permission":"currencies:read"}]`)
	if _, err = s.CurrentInventoryReport(ctx, reader, owner.WorkspaceID, ""); err != nil {
		t.Fatalf("inventory reader report: %v", err)
	}
	partial := inventoryReader("inventory-report-partial@example.com", "report-inventory-partial", `[{"Permission":"inventory:read"},{"Permission":"catalog_entries:read"},{"Permission":"currencies:read"}]`)
	if _, err = s.CurrentInventoryReport(ctx, partial, owner.WorkspaceID, ""); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("partial inventory reader report: %v", err)
	}
}

func TestExpenseReportExcludesInventoryPurchaseSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testExpenseReportExcludesInventoryPurchase(t, db, config.SQLite)
}

func TestExpenseReportExcludesInventoryPurchasePostgres(t *testing.T) {
	testExpenseReportExcludesInventoryPurchase(t, testdb.Postgres(t), config.Postgres)
}

func testExpenseReportExcludesInventoryPurchase(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "inventory-expense-report@example.com", Password: "long-enough-password", WorkspaceName: "Inventory expense report"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	fs := finance.NewService(db, auth)
	supplier, err := fs.CreateSupplier(ctx, actor, owner.WorkspaceID, finance.SupplierInput{Name: "Purchase supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Purchases", false)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Stock item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "pieces", Quantity: 3, EffectiveOn: "2020-01-01", OperationKey: "expense-report-stock"}); err != nil {
		t.Fatal(err)
	}
	purchase, err := s.Purchase(ctx, actor, owner.WorkspaceID, entry, PurchaseInput{Quantity: 2, UnitCost: "1.25", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Stock", Reference: "Invoice 1", OperationKey: "expense-report-purchase", SupplierID: supplier.ID, CategoryID: category.ID.String(), ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := fs.CreatePayable(ctx, actor, owner.WorkspaceID, finance.PayableInput{SupplierID: supplier.ID, Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Ordinary", CategoryID: category.ID.String(), OperationKey: "expense-report-ordinary"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET classification='fixed' WHERE workspace_id=$1 AND id IN ($2,$3)`, owner.WorkspaceID, purchase.PayableID, ordinary.ID); err != nil {
		t.Fatal(err)
	}
	expenses, err := fs.ReportView(ctx, actor, owner.WorkspaceID, finance.ReportExpenses, finance.ReportRequest{Support: "supported"})
	if err != nil {
		t.Fatal(err)
	}
	if len(expenses.Rows) != 1 || expenses.Rows[0][9] != "1.00" || expenses.Rows[0][2] != strconv.FormatInt(ordinary.ID, 10) {
		t.Fatalf("inventory purchase leaked into expense report: %+v", expenses.Rows)
	}
	bills, err := fs.ReportView(ctx, actor, owner.WorkspaceID, finance.ReportSupplierBills, finance.ReportRequest{})
	if err != nil || len(bills.Rows) != 2 {
		t.Fatalf("supplier bills report: %+v %v", bills, err)
	}
}
