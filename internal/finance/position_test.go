package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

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
