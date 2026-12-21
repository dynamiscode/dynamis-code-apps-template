package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestPositionSourceNamesSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testPositionSourceNames(t, db, config.SQLite)
}

func TestPositionSourceNamesPostgres(t *testing.T) {
	testPositionSourceNames(t, testdb.Postgres(t), config.Postgres)
}

func testPositionSourceNames(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "position-names@example.com", Password: "long-enough-password", WorkspaceName: "Position"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var member identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('position-names-member@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	grants := []identity.RoleGrant{
		{Permission: "finance_accounts:read"}, {Permission: "currencies:read"},
		{Permission: "payables:read"}, {Permission: "suppliers:read"}, {Permission: "expense_categories:read"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "position scoped", Grants: grants}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var role identity.WorkspaceRoleID
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err = auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	scoped := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	s := NewService(db, auth)
	var clients [3]int64
	for i := range clients {
		if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Same client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, user).Scan(&clients[i]); err != nil {
			t.Fatal(err)
		}
	}
	var receivables [2]Receivable
	for i, client := range clients[:2] {
		receivables[i], err = s.CreateReceivable(ctx, admin, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "1.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-02", Reason: "Agreement", OperationKey: "position-name-receivable-" + strconv.Itoa(i)})
		if err != nil {
			t.Fatal(err)
		}
	}
	account, err := s.Create(ctx, admin, owner.WorkspaceID, CreateInput{Name: "Main bank", Currency: "USD", OpeningAmount: "10.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "position-name-account"})
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := s.CreateSupplier(ctx, admin, owner.WorkspaceID, SupplierInput{Name: "Supplier name"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, admin, owner.WorkspaceID, 0, "Expense", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := s.CreatePayable(ctx, admin, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "2.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-01-03", DueOn: "2020-01-31", Reason: "Bill", CategoryID: category.ID.String(), OperationKey: "position-name-bill"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET document_number='INV-123' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, bill.ID); err != nil {
		t.Fatal(err)
	}
	for _, input := range []DebtInput{
		{Counterparty: "Entered lender", Direction: "owe", Principal: "1.00", Currency: "USD", Locale: "en", StartOn: "2020-01-04", Reason: "Existing debt", OperationKey: "position-name-debt-entered"},
		{ClientID: &clients[2], Direction: "owed", Principal: "1.00", Currency: "USD", Locale: "en", StartOn: "2020-01-05", Reason: "Existing debt", OperationKey: "position-name-debt-client"},
		{SupplierID: &supplier.ID, Direction: "owe", Principal: "1.00", Currency: "USD", Locale: "en", StartOn: "2020-01-06", Reason: "Existing debt", OperationKey: "position-name-debt-supplier"},
	} {
		if _, err = s.CreateDebt(ctx, admin, owner.WorkspaceID, input); err != nil {
			t.Fatalf("create debt %s: %v", input.OperationKey, err)
		}
	}
	report, err := s.Report(ctx, scoped, owner.WorkspaceID, "2020-02-01")
	if err != nil || len(report.Currencies) != 1 {
		t.Fatalf("report: %+v %v", report, err)
	}
	group := report.Currencies[0]
	if len(group.Accounts.Sources) != 1 || group.Accounts.Sources[0].ID != account.ID.String() || group.Accounts.Sources[0].Name != "Main bank" {
		t.Fatalf("account: %+v", group.Accounts.Sources)
	}
	if len(group.Receivables.Sources) != 2 || group.Receivables.Sources[0].ID == group.Receivables.Sources[1].ID {
		t.Fatalf("same-label receivables: %+v", group.Receivables.Sources)
	}
	for _, source := range group.Receivables.Sources {
		if source.Name != "Same client" || source.Date != "2020-01-02" {
			t.Fatalf("receivable: %+v", source)
		}
	}
	if len(group.Payables.Sources) != 1 || group.Payables.Sources[0].Name != "Supplier name" || group.Payables.Sources[0].Date != "2020-01-03" || group.Payables.Sources[0].DocumentNumber != "INV-123" {
		t.Fatalf("payable: %+v", group.Payables.Sources)
	}
	if len(group.Debts.Sources) != 3 || group.Debts.Sources[0].Name != "Entered lender" || group.Debts.Sources[0].Date != "2020-01-04" || group.Debts.Sources[1].Name != "Same client" || group.Debts.Sources[1].Date != "2020-01-05" || group.Debts.Sources[2].Name != "Supplier name" || group.Debts.Sources[2].Date != "2020-01-06" {
		t.Fatalf("debts: %+v", group.Debts.Sources)
	}
	body, err := json.Marshal(group.Receivables.Sources[0])
	if err != nil || !json.Valid(body) {
		t.Fatalf("source JSON: %s %v", body, err)
	}
	var encoded map[string]any
	if err = json.Unmarshal(body, &encoded); err != nil || encoded["name"] != "Same client" || encoded["date"] != "2020-01-02" {
		t.Fatalf("source JSON: %s %v", body, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE clients SET created_by_user_id=$1 WHERE workspace_id=$2 AND id=$3`, owner.UserID, owner.WorkspaceID, clients[2]); err != nil {
		t.Fatal(err)
	}
	denied, err := s.Report(ctx, scoped, owner.WorkspaceID, "2020-02-01")
	if !errors.Is(err, identity.ErrForbidden) || len(denied.Currencies) != 0 {
		t.Fatalf("hidden debt counterparty exposed report: %+v %v", denied, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE clients SET created_by_user_id=$1 WHERE workspace_id=$2 AND id=$3`, user, owner.WorkspaceID, clients[2]); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE clients SET created_by_user_id=$1 WHERE workspace_id=$2 AND id=$3`, owner.UserID, owner.WorkspaceID, clients[1]); err != nil {
		t.Fatal(err)
	}
	denied, err = s.Report(ctx, scoped, owner.WorkspaceID, "2020-02-01")
	if !errors.Is(err, identity.ErrForbidden) || len(denied.Currencies) != 0 {
		t.Fatalf("hidden client exposed report: %+v %v", denied, err)
	}
}

func TestPositionProviderSourceNameSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testPositionProviderSourceName(t, newReceiptFixture(t, db, config.SQLite))
}

func TestPositionProviderSourceNamePostgres(t *testing.T) {
	testPositionProviderSourceName(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testPositionProviderSourceName(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "40.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "position-collection", Reason: "Historical collection", OperationKey: "position-provider-collection"})
	if err != nil {
		t.Fatal(err)
	}
	var category transactions.CategoryID
	if err = f.db.QueryRowContext(ctx, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES($1,'Processing') RETURNING id`, f.workspace).Scan(&category); err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2021-01-03", Amount: "38.00", Currency: "USD", Locale: "en", Reference: "Bank deposit", Reason: "Historical deposit", OperationKey: "position-provider-settlement", Lines: []ProviderSettlementLineInput{{Kind: "fee", Amount: "2.00", CategoryID: category, Classification: "variable", Reference: "statement fee"}}})
	if err != nil {
		t.Fatal(err)
	}
	report, err := f.service.Report(ctx, f.actor, f.workspace, "2021-01-03")
	if err != nil || len(report.Currencies) != 1 || len(report.Currencies[0].Expenses) != 1 || len(report.Currencies[0].Expenses[0].Sources) != 1 {
		t.Fatalf("provider expense: %+v %v", report, err)
	}
	source := report.Currencies[0].Expenses[0].Sources[0]
	if source.Name != "Bank deposit" || source.DocumentNumber != "Bank deposit" || source.SourceType != "provider_settlement" {
		t.Fatalf("provider source: %+v", source)
	}
}

func TestPositionClassifiedExpenses(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "position-expenses@example.com", Password: "long-enough-password", WorkspaceName: "Expenses"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Expenses", false)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "expense-account"})
	if err != nil {
		t.Fatal(err)
	}
	createBill := func(key, amount, date, classification string) Payable {
		t.Helper()
		bill, e := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: amount, Currency: "USD", Locale: "en", EffectiveOn: date, DueOn: date, Reason: "Expense", CategoryID: category.ID.String(), OperationKey: key})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.ExecContext(ctx, `UPDATE finance_payables SET classification=$1,document_number=$2 WHERE workspace_id=$3 AND id=$4`, classification, key, owner.WorkspaceID, bill.ID); e != nil {
			t.Fatal(e)
		}
		return bill
	}
	partial := createBill("INV-partial", "10.01", "2020-01-02", "fixed")
	full := createBill("INV-full", "20.02", "2020-01-02", "fixed")
	variable := createBill("INV-variable", "7.50", "2020-01-02", "variable")
	canceled := createBill("INV-canceled", "4.00", "2020-01-02", "variable")
	createBill("INV-future", "6.00", "2020-03-01", "fixed")
	createBill("INV-unclassified", "9.00", "2020-01-02", "")
	inventory := createBill("INV-inventory", "8.00", "2020-01-02", "fixed")
	var purchasesInstalled bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "7d15de45-0427-4449-8000-000000000461").Scan(&purchasesInstalled); err != nil {
		t.Fatal(err)
	}
	if !purchasesInstalled {
		report, e := s.Report(ctx, actor, owner.WorkspaceID, "2020-01-15")
		if e != nil {
			t.Fatalf("finance-only report: %v", e)
		}
		var fixed int64
		for _, expense := range report.Currencies[0].Expenses {
			if expense.Classification == "fixed" {
				fixed = expense.RegisteredMinor
			}
		}
		if fixed != 3803 {
			t.Fatalf("finance-only fixed expenses = %d, want 3803", fixed)
		}
		if _, err = db.ExecContext(ctx, `CREATE TABLE inventory_purchases (workspace_id BIGINT NOT NULL, payable_id BIGINT)`); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO schema_migrations_streamed(stream,migration_id,checksum,position,applied_at) SELECT 'template',$1,'fixture',COALESCE(MAX(position),0)+1,'2020-01-01' FROM schema_migrations_streamed WHERE stream='template'`, "7d15de45-0427-4449-8000-000000000461"); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO inventory_purchases(workspace_id,payable_id) VALUES($1,$2)`, owner.WorkspaceID, inventory.ID); err != nil {
			t.Fatal(err)
		}
	} else {
		var entry, movement int64
		if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Stock') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO inventory_stock(workspace_id,entry_id,unit,opening_on) VALUES($1,$2,'unit','2020-01-01')`, owner.WorkspaceID, entry); err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRowContext(ctx, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES($1,$2,1,'2020-01-02','','opening',$3,'2020-01-02','inventory-opening',0,1,1) RETURNING id`, owner.WorkspaceID, entry, owner.UserID).Scan(&movement); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO inventory_purchases(workspace_id,entry_id,supplier_id,quantity,unit_cost_minor,currency,effective_on,due_on,reference,payable_id,movement_id,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,1,800,'USD','2020-01-02','2020-01-02','INV-inventory',$4,$5,$6,'2020-01-02','inventory-purchase','fixture','{}')`, owner.WorkspaceID, entry, supplier.ID, inventory.ID, movement, owner.UserID); err != nil {
			t.Fatal(err)
		}
	}

	for _, payment := range []struct {
		bill                                        Payable
		amount, outstanding, balance, revision, key string
	}{
		{partial, "4.00", "1001", "10000", "1", "partial-payment"},
		{full, "20.02", "2002", "9600", "2", "full-payment"},
		{variable, "2.50", "750", "7598", "3", "variable-payment"},
	} {
		_, err = s.PayPayable(ctx, actor, owner.WorkspaceID, PayablePaymentInput{PayableID: payment.bill.ID, AccountID: account.ID, Amount: payment.amount, Currency: "USD", Locale: "en", EffectiveOn: "2020-02-01", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Payment", OperationKey: payment.key, ExpectedOutstandingMinor: payment.outstanding, ExpectedAccountBalanceMinor: payment.balance, ExpectedAccountRevision: payment.revision})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, canceled.ID, PayableCorrection{Amount: "4.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-01-02", DueOn: "2020-01-02", CorrectionOn: "2020-02-01", Reason: "Canceled", OperationKey: "cancel-expense", CategoryID: category.ID.String(), Cancel: true, ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}

	source := func(bill Payable, document string, registered, paid, outstanding int64) PositionExpenseSource {
		return PositionExpenseSource{ID: strconv.FormatInt(bill.ID, 10), Name: "Supplier", DocumentNumber: document, RegisteredMinor: registered, PaidMinor: paid, OutstandingMinor: outstanding}
	}
	for _, tc := range []struct {
		date     string
		payables int64
		want     map[string]PositionExpense
	}{
		{"2020-01-15", 5853, map[string]PositionExpense{
			"fixed":    {Classification: "fixed", RegisteredMinor: 3003, OutstandingMinor: 3003, Sources: []PositionExpenseSource{source(partial, "INV-partial", 1001, 0, 1001), source(full, "INV-full", 2002, 0, 2002)}},
			"variable": {Classification: "variable", RegisteredMinor: 1150, OutstandingMinor: 1150, Sources: []PositionExpenseSource{source(variable, "INV-variable", 750, 0, 750), source(canceled, "INV-canceled", 400, 0, 400)}},
		}},
		{"2020-02-01", 2801, map[string]PositionExpense{
			"fixed":    {Classification: "fixed", RegisteredMinor: 3003, PaidMinor: 2402, OutstandingMinor: 601, Sources: []PositionExpenseSource{source(partial, "INV-partial", 1001, 400, 601), source(full, "INV-full", 2002, 2002, 0)}},
			"variable": {Classification: "variable", RegisteredMinor: 750, PaidMinor: 250, OutstandingMinor: 500, Sources: []PositionExpenseSource{source(variable, "INV-variable", 750, 250, 500)}},
		}},
	} {
		report, e := s.Report(ctx, actor, owner.WorkspaceID, tc.date)
		if e != nil {
			t.Fatalf("%s: %v", tc.date, e)
		}
		if report.AsOf != tc.date || len(report.Currencies) != 1 || report.Currencies[0].Currency != "USD" {
			t.Fatalf("%s: unexpected report: %+v", tc.date, report)
		}
		if report.Currencies[0].Payables.AmountMinor != tc.payables {
			t.Fatalf("%s: payables got %d, want %d", tc.date, report.Currencies[0].Payables.AmountMinor, tc.payables)
		}
		got := make(map[string]PositionExpense)
		for _, expense := range report.Currencies[0].Expenses {
			if _, exists := got[expense.Classification]; exists {
				t.Fatalf("%s: duplicate classification %q", tc.date, expense.Classification)
			}
			got[expense.Classification] = expense
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: expenses got %+v, want %+v", tc.date, got, tc.want)
		}
	}
	var stranger identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('expense-stranger@example.com','2020-01-01') RETURNING id`).Scan(&stranger); err != nil {
		t.Fatal(err)
	}
	report, err := s.Report(ctx, identity.Principal{UserID: stranger, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}, owner.WorkspaceID, "2020-02-01")
	if !errors.Is(err, identity.ErrForbidden) || len(report.Currencies) != 0 {
		t.Fatalf("denied report exposed expenses: %+v %v", report, err)
	}
}

func TestPositionHistoricalAndUnresolved(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "position@example.com", Password: "long-enough-password", WorkspaceName: "Position"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "12.34", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "position-account"})
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	r, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-02", Reason: "Historical agreement", OperationKey: "position-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at,correction_on) VALUES($1,$2,2,1200,'USD','2020-01-02','',false,'Correction','position-correction',$3,'2025-01-01','2020-02-01')`, owner.WorkspaceID, r.ID, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	bill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "3.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-01-02", DueOn: "2020-01-31", Reason: "Backdated", CategoryID: category.ID.String(), OperationKey: "position-bill"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayPayable(ctx, actor, owner.WorkspaceID, PayablePaymentInput{PayableID: bill.ID, AccountID: account.ID, Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-02-01", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Backdated", OperationKey: "position-payment", ExpectedOutstandingMinor: "300", ExpectedAccountBalanceMinor: "1234", ExpectedAccountRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Lender", Direction: "owe", Principal: "2.50", Currency: "USD", Locale: "en", StartOn: "2020-01-02", Reason: "Existing loan", OperationKey: "position-debt"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		date                               string
		account, receivable, payable, debt int64
	}{{"2020-01-01", 1234, 0, 0, 0}, {"2020-01-02", 1234, 1000, 300, -250}, {"2020-02-01", 1134, 1200, 200, -250}} {
		got, e := s.Report(ctx, actor, owner.WorkspaceID, tc.date)
		if e != nil {
			t.Fatalf("%s: %v", tc.date, e)
		}
		if len(got.Currencies) != 1 || got.Currencies[0].Accounts.AmountMinor != tc.account || got.Currencies[0].Receivables.AmountMinor != tc.receivable || got.Currencies[0].Payables.AmountMinor != tc.payable || got.Currencies[0].Debts.AmountMinor != tc.debt {
			t.Fatalf("%s: %+v", tc.date, got)
		}
		if len(got.Currencies[0].Accounts.Sources) != 1 || got.Currencies[0].Accounts.Sources[0].ID != account.ID.String() {
			t.Fatalf("account sources: %+v", got)
		}
	}
	today, err := s.Report(ctx, actor, owner.WorkspaceID, "")
	if err != nil || !validReceivableDate(today.AsOf) || today.AsOf < "2020-02-01" || len(today.Currencies) != 1 || today.Currencies[0].Receivables.AmountMinor != 1200 {
		t.Fatalf("default date: %+v %v", today, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_receivable_revisions SET correction_on=NULL WHERE workspace_id=$1 AND receivable_id=$2 AND revision=2`, owner.WorkspaceID, r.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Report(ctx, actor, owner.WorkspaceID, "2020-01-01")
	if !errors.Is(err, ErrPositionUnresolved) || len(got.Currencies) != 0 {
		t.Fatalf("legacy must fail closed: %+v %v", got, err)
	}
	if _, err = s.Report(ctx, actor, owner.WorkspaceID, "2023-02-29"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid date: %v", err)
	}
	var stranger identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('position-stranger@example.com','2020-01-01') RETURNING id`).Scan(&stranger); err != nil {
		t.Fatal(err)
	}
	denied := identity.Principal{UserID: stranger, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	got, err = s.Report(ctx, denied, owner.WorkspaceID, "2020-02-01")
	if !errors.Is(err, identity.ErrForbidden) || len(got.Currencies) != 0 {
		t.Fatalf("denied must not expose report: %+v %v", got, err)
	}
	foreign, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.Authorize(ctx, owner.UserID, foreign, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	got, err = s.Report(ctx, other, foreign, "2020-02-01")
	if err != nil || len(got.Currencies) != 0 {
		t.Fatalf("workspace isolation: %+v %v", got, err)
	}
}
