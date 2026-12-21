package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestDebtExportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testDebtExport(t, db, config.SQLite)
}
func TestDebtExportPostgres(t *testing.T) { testDebtExport(t, testdb.Postgres(t), config.Postgres) }

func TestLargePrincipalExportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testLargePrincipalExport(t, db, config.SQLite)
}

func TestLargePrincipalExportPostgres(t *testing.T) {
	testLargePrincipalExport(t, testdb.Postgres(t), config.Postgres)
}

func testLargePrincipalExport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "large-debt-export@example.com", Password: "long-enough-password", WorkspaceName: "Export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "90071992547409.93", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "90071992547409.93", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Statement", Reason: "Recorded from statement", OperationKey: "movement", ExpectedBalanceMinor: "9007199254740993", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(document), `"amountMinor":"-9007199254740993"`) {
		t.Fatal("principal amount was not exported exactly as a decimal string")
	}
}
func testDebtExport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "debt-export@example.com", Password: "long-enough-password", WorkspaceName: "Export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "50.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: "account"})
	if err != nil {
		t.Fatal(err)
	}
	movement, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "10.00", Locale: "en", EffectiveOn: "2024-01-02", Reference: "Repayment evidence", Reason: "Recorded from statement", OperationKey: "movement-secret", ExpectedBalanceMinor: "5000", ExpectedRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	debt, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Lender export", Direction: "owe", Principal: "25.00", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Evidence", OperationKey: "debt-secret"})
	if err != nil {
		t.Fatal(err)
	}
	installment, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, DebtInstallmentInput{DueOn: "2024-02-01", Principal: "15.00", Locale: "en", OperationKey: "installment-secret", ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, DebtRepaymentInput{MovementID: movement, Amount: "10.00", Locale: "en", OperationKey: "repayment-secret", ExpectedRevision: 2, Allocations: []DebtAllocationInput{{InstallmentID: installment.ID, Amount: "5.00"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CorrectDebtRepayment(ctx, actor, owner.WorkspaceID, PrincipalCorrection{AccountID: account.ID, MovementID: movement, EffectiveOn: "2024-01-03", Reason: "Correction evidence", OperationKey: "correction-secret", ExpectedBalanceMinor: "4000", ExpectedRevision: "2"}); err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Lender export", "Repayment evidence", "Correction evidence", "principalMovements", "debtRepaymentReversals", "debtInstallments", "debtInstallmentChanges", "debtAllocationChanges", "debtInstallmentAllocations", `"amountMinor":"500"`} {
		if !strings.Contains(string(document), expected) {
			t.Fatalf("missing %q", expected)
		}
	}
	for _, secret := range []string{"movement-secret", "debt-secret", "repayment-secret", "correction-secret", "installment-secret"} {
		if strings.Contains(string(document), secret) {
			t.Fatalf("export disclosed operation key %q", secret)
		}
	}
	limited := portability.NewService(db, driver, auth, 1, 4<<20, nil)
	limited.AddSource(s)
	if partial, err := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("limited export: %d bytes %v", len(partial), err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Hidden counterparty',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{ClientID: &client, Direction: "owe", Principal: "1.00", Currency: "USD", Locale: "en", StartOn: "2024-01-01", Reason: "Evidence", OperationKey: "hidden-debt"}); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('debt-export-reader@example.com','2024-01-01') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2024-01-01') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'debt-export-reader',1,'Debt reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"finance_accounts:read"},{"Permission":"currencies:read"},{"Permission":"members:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'debt-export-reader')`, owner.WorkspaceID, member); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	sections, _, err := s.ExportSection(ctx, tx, reader, owner.WorkspaceID, 1000)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "Hidden counterparty") || !strings.Contains(string(encoded), "Lender export") {
		t.Fatalf("export visibility: %s", encoded)
	}
}
