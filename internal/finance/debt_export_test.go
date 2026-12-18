package finance

import (
	"context"
	"database/sql"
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
	if _, err := s.RepayDebt(ctx, actor, owner.WorkspaceID, debt.ID, DebtRepaymentInput{MovementID: movement, Amount: "10.00", Locale: "en", OperationKey: "repayment-secret", ExpectedRevision: 1}); err != nil {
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
	for _, expected := range []string{"Lender export", "Repayment evidence", "Correction evidence", "principalMovements", "debtRepaymentReversals"} {
		if !strings.Contains(string(document), expected) {
			t.Fatalf("missing %q", expected)
		}
	}
	for _, secret := range []string{"movement-secret", "debt-secret", "repayment-secret", "correction-secret"} {
		if strings.Contains(string(document), secret) {
			t.Fatalf("export disclosed operation key %q", secret)
		}
	}
	limited := portability.NewService(db, driver, auth, 1, 4<<20, nil)
	limited.AddSource(s)
	if partial, err := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("limited export: %d bytes %v", len(partial), err)
	}
}
