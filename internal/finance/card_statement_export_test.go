package finance

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCardStatementExportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testCardStatementExport(t, db, config.SQLite)
}

func TestCardStatementExportPostgres(t *testing.T) {
	testCardStatementExport(t, testdb.Postgres(t), config.Postgres)
}

func testCardStatementExport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-statement-export@example.com", Password: "long-enough-password", WorkspaceName: "Export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Card fees", false)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Bank opening", OperationKey: "bank"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Card", Currency: "USD", Amount: "100.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Card opening", Reason: "Opening", Attested: true, OperationKey: "card"})
	if err != nil {
		t.Fatal(err)
	}
	payment := CardPaymentInput{AccountID: int64(account.ID), Amount: "20.00", Locale: "en", EffectiveOn: "2021-01-01", Reference: "payment evidence", Reason: "Recorded payment", OperationKey: "payment-secret-key", ExpectedAccountBalanceMinor: "10000", ExpectedAccountRevision: strconv.FormatInt(account.Revision, 10), Revision: card.Revision}
	if _, err = s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, payment); err != nil {
		t.Fatal(err)
	}
	statement := CardStatementInput{StatementOn: "2021-02-01", IssuerBalance: "85.00", AvailableCredit: "50.00", AnnualRate: "12.5", MinimumPayment: "5.00", DueOn: "2021-03-01", Reference: "issuer evidence", AdjustmentType: "fee", CategoryID: int64(category.ID), Classification: "variable", Reason: "Issuer fee", OperationKey: "statement-secret-key", Locale: "en", Revision: card.Revision + 1}
	if _, err = s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, statement); err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`"financeCardPayments"`, `"financeCardStatements"`, `"financeCardStatementAdjustments"`, `"reference":"payment evidence"`, `"reference":"issuer evidence"`, `"amountMinor":"500"`, `"minimumPaymentMinor":"500"`, `"classification":"variable"`, `"effectiveOn":"2021-02-01"`} {
		if !strings.Contains(string(document), expected) {
			t.Fatalf("missing %s in export", expected)
		}
	}
	for _, secret := range []string{"payment-secret-key", "statement-secret-key", `"requestHash"`, `"operationKey"`} {
		if strings.Contains(string(document), secret) {
			t.Fatalf("export exposes %s", secret)
		}
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherDocument, err := exporter.Export(ctx, otherActor, other, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"payment evidence", "issuer evidence", "Issuer fee"} {
		if strings.Contains(string(otherDocument), private) {
			t.Fatalf("other workspace received %s", private)
		}
	}
	var readerID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('card-statement-reader@example.com','2020') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020')`, owner.WorkspaceID, readerID, identity.Member); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	readerTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	restricted, _, err := s.exportCards(ctx, readerTx, reader, owner.WorkspaceID, nil, 0, 1000)
	if err != nil || restricted != nil {
		t.Fatalf("restricted export: %v %v", restricted, err)
	}
	if err = readerTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err := s.exportCards(ctx, tx, actor, owner.WorkspaceID, nil, 0, 3)
	if err != nil || sections != nil || count != 3 {
		t.Fatalf("bounded export: %v %d %v", sections, count, err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}
