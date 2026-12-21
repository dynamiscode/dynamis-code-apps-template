package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestClosingSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testClosing(t, db, config.SQLite)
}

func TestClosingPostgres(t *testing.T) {
	testClosing(t, testdb.Postgres(t), config.Postgres)
}

func testClosing(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "closing@example.com", Password: "long-enough-password", WorkspaceName: "Closing"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	create := func(name, amount string) Account {
		t.Helper()
		a, e := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: name, Currency: "USD", OpeningAmount: amount, Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Statement", OperationKey: name})
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	bank, cash := create("Bank", "5150.00"), create("Cash", "0")
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Expenses", false)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	receivable, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "80.00", Currency: "USD", Locale: "en", IssueOn: "2020-11-01", Reason: "Invoice", OperationKey: "receivable"})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := s.IdentifyProviderCollection(ctx, actor, owner.WorkspaceID, ProviderCollectionInput{ReceivableID: receivable.ID, Amount: "80.00", Currency: "USD", Locale: "en", CollectedOn: "2020-11-29", Provider: "manual", ProviderReference: "collection", Reason: "Historical collection", OperationKey: "collection"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SettleProviderCollections(ctx, actor, owner.WorkspaceID, ProviderSettlementInput{AccountID: bank.ID, ExpectedRevision: bank.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2020-11-30", Amount: "80.00", Currency: "USD", Locale: "en", Reference: "Deposit", Reason: "Historical deposit", OperationKey: "deposit"})
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	bill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-11-01", DueOn: "2020-12-01", Reason: "Bill", CategoryID: category.ID.String(), OperationKey: "bill"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayPayable(ctx, actor, owner.WorkspaceID, PayablePaymentInput{PayableID: bill.ID, AccountID: bank.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2020-12-01", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Historical payment", OperationKey: "payment", ExpectedOutstandingMinor: "10000", ExpectedAccountBalanceMinor: "523000", ExpectedAccountRevision: "2"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Transfer(ctx, actor, owner.WorkspaceID, TransferInput{AccountID: bank.ID, DestinationAccountID: cash.ID, Amount: "200.00", Locale: "en", EffectiveOn: "2020-12-01", OperationKey: "transfer", ExpectedBalanceMinor: "513000", ExpectedRevision: "3", ExpectedDestinationBalanceMinor: "0", ExpectedDestinationRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if err = currency.NewService(db, auth).SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "123.45", Currency: "EUR", Locale: "en", IssueOn: "2020-11-01", Reason: "Invoice", OperationKey: "euro-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "67.89", Currency: "EUR", Locale: "en", EffectiveOn: "2020-11-01", DueOn: "2020-12-01", Reason: "Bill", CategoryID: category.ID.String(), OperationKey: "euro-bill"})
	if err != nil {
		t.Fatal(err)
	}
	closing := func(account AccountID, period, start, end string) ClosingReport {
		t.Helper()
		r, e := s.Closing(ctx, actor, owner.WorkspaceID, account, period, start, end)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	obligation := func(r ClosingReport, code string) ClosingObligationCurrency {
		t.Helper()
		if r.Obligations.Status != "available" {
			t.Fatalf("obligations unavailable: %+v", r.Obligations)
		}
		for _, group := range r.Obligations.Currencies {
			if group.Currency == code {
				return group
			}
		}
		t.Fatalf("missing obligation currency %s: %+v", code, r.Obligations)
		return ClosingObligationCurrency{}
	}
	november := closing(bank.ID, "month", "", "2020-11-30")
	euro := obligation(november, "EUR")
	if euro.Decimals != 2 || euro.Receivables.AmountMinor != 12345 || euro.Payables.AmountMinor != 6789 || len(euro.Receivables.Sources) != 1 || len(euro.Payables.Sources) != 1 {
		t.Fatalf("EUR obligations: %+v", euro)
	}
	if november.Closing.AmountMinor != 523000 || november.Receipts.AmountMinor != 8000 || len(november.Closing.Sources) != 2 || obligation(november, "USD").Payables.AmountMinor != 10000 {
		t.Fatalf("November: %+v", november)
	}
	cashNovember := closing(cash.ID, "month", "", "2020-11-30")
	if cashNovember.Closing.AmountMinor != 0 {
		t.Fatalf("November cash: %+v", cashNovember)
	}
	december := closing(bank.ID, "day", "", "2020-12-01")
	cashDecember := closing(cash.ID, "day", "", "2020-12-01")
	if december.Opening.AmountMinor != 523000 || december.Payments.AmountMinor != -10000 || december.Transfers.AmountMinor != -20000 || december.Closing.AmountMinor != 493000 || cashDecember.Closing.AmountMinor != 20000 || cashDecember.Transfers.AmountMinor != 20000 || obligation(december, "USD").Payables.AmountMinor != 0 {
		t.Fatalf("December: bank=%+v cash=%+v", december, cashDecember)
	}
	earlier := closing(bank.ID, "day", "", "2020-11-28")
	if obligation(earlier, "USD").Receivables.AmountMinor != 8000 || earlier.Closing.AmountMinor != 515000 {
		t.Fatalf("historical collection: %+v", earlier)
	}
	collected := closing(bank.ID, "day", "", "2020-11-29")
	if obligation(collected, "USD").Receivables.AmountMinor != 0 || collected.Closing.AmountMinor != 515000 {
		t.Fatalf("collection before deposit: %+v", collected)
	}
	if december.Transfers.AmountMinor+cashDecember.Transfers.AmountMinor != 0 || len(december.Transfers.Sources) != 1 || december.Transfers.Sources[0].CounterpartAccountID != cash.ID {
		t.Fatalf("transfer drilldown: %+v %+v", december.Transfers, cashDecember.Transfers)
	}
	later, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-12-01", Reason: "Invoice", OperationKey: "later-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.RecordReceipt(ctx, actor, owner.WorkspaceID, ReceiptInput{ReceivableID: later.ID, AccountID: bank.ID, Amount: "10.00", Locale: "en", EffectiveOn: "2020-12-02", PaymentMethod: "cash", Reference: "later-receipt", Reason: "Historical receipt", OperationKey: "later-receipt", ExpectedOutstandingMinor: "1000", ExpectedBalanceMinor: "493000", ExpectedRevision: "4"})
	if err != nil {
		t.Fatal(err)
	}
	beforeReceipt := closing(bank.ID, "day", "", "2020-12-01")
	afterReceipt := closing(bank.ID, "day", "", "2020-12-02")
	if obligation(beforeReceipt, "USD").Receivables.AmountMinor != 1000 || beforeReceipt.Closing.AmountMinor != 493000 || obligation(afterReceipt, "USD").Receivables.AmountMinor != 0 || afterReceipt.Receipts.AmountMinor != 1000 || afterReceipt.Closing.AmountMinor != 494000 {
		t.Fatalf("dated receipt: before=%+v after=%+v", beforeReceipt, afterReceipt)
	}
	for _, tc := range []struct{ period, want string }{{"day", "2020-12-15"}, {"seven", "2020-12-09"}, {"fifteen", "2020-12-01"}, {"month", "2020-12-01"}, {"custom", "2020-12-03"}} {
		got := closing(bank.ID, tc.period, "2020-12-03", "2020-12-15")
		if got.Start != tc.want || got.End != "2020-12-15" {
			t.Fatalf("%s dates: %+v", tc.period, got)
		}
	}
	for _, tc := range []struct{ period, start, end string }{{"custom", "2019-12-31", "2020-01-01"}, {"custom", "2020-12-02", "2020-12-01"}, {"custom", "2020-02-30", "2020-12-01"}, {"unknown", "", "2020-12-01"}} {
		if _, err := s.Closing(ctx, actor, owner.WorkspaceID, bank.ID, tc.period, tc.start, tc.end); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid dates %+v: %v", tc, err)
		}
	}
	large := create("Large", "90071992547409.93")
	exact := closing(large.ID, "day", "", "2020-01-01")
	encoded, err := json.Marshal(exact)
	if err != nil || !strings.Contains(string(encoded), `"amountMinor":"9007199254740993"`) {
		t.Fatalf("exact JSON: %s %v", encoded, err)
	}

	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var member identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('closing-member@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "closing restricted", Grants: []identity.RoleGrant{{Permission: "finance_accounts:read"}, {Permission: "currencies:read"}}}}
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
	restricted, err := s.Closing(ctx, scoped, owner.WorkspaceID, large.ID, "day", "", "2020-01-01")
	if err != nil || restricted.Obligations.Status != "restricted" || len(restricted.Obligations.Currencies) != 0 || restricted.Closing.AmountMinor != 9007199254740993 {
		t.Fatalf("restricted obligations: %+v %v", restricted, err)
	}
	denied, err := s.Closing(ctx, scoped, owner.WorkspaceID, bank.ID, "day", "", "2020-12-01")
	if !errors.Is(err, identity.ErrForbidden) || denied.Closing.AmountMinor != 0 {
		t.Fatalf("restricted movements: %+v %v", denied, err)
	}
	if choices, err := s.ClosingAccountChoices(ctx, scoped, owner.WorkspaceID, false, 1); !errors.Is(err, identity.ErrForbidden) || len(choices) != 0 {
		t.Fatalf("choices exposed inaccessible sources: %+v %v", choices, err)
	}

	var heldSettlement int64
	if err := db.QueryRowContext(ctx, `INSERT INTO finance_provider_settlements(workspace_id,account_id,gross_minor,fee_minor,adjustment_minor,adjustment_reason,net_minor,currency,settled_on,reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,0,0,'',1000,'USD','2020-12-03','Historical','Historical','held-closing-deposit','hash',$3,'2020') RETURNING id`, owner.WorkspaceID, bank.ID, owner.UserID).Scan(&heldSettlement); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,settlement_id,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2020-12-02','stripe','acct_test','test','payment_intent','pi_closing_mixed','Historical',$3,'held-closing-collection','hash',$4,'2020')`, owner.WorkspaceID, later.ID, heldSettlement, owner.UserID); err != nil {
		t.Fatal(err)
	}
	choices, err := s.ClosingAccountChoices(ctx, actor, owner.WorkspaceID, false, 1)
	if err != nil || len(choices) != 3 {
		t.Fatalf("choices with hold: %+v %v", choices, err)
	}
	for _, account := range []AccountID{bank.ID, cash.ID} {
		got, err := s.Closing(ctx, actor, owner.WorkspaceID, account, "day", "", "2020-12-15")
		if !errors.Is(err, ErrConflict) || got.Closing.AmountMinor != 0 {
			t.Fatalf("held or linked closing disclosed amount: %+v %v", got, err)
		}
	}
	safe, err := s.Closing(ctx, actor, owner.WorkspaceID, large.ID, "day", "", "2020-12-15")
	if err != nil || safe.Closing.AmountMinor != 9007199254740993 || safe.Obligations.Status != "unresolved" || len(safe.Obligations.Currencies) != 0 {
		t.Fatalf("safe closing with held obligations: %+v %v", safe, err)
	}
	if choices, err = s.ClosingAccountChoices(ctx, scoped, owner.WorkspaceID, false, 1); !errors.Is(err, identity.ErrForbidden) || len(choices) != 0 {
		t.Fatalf("hold bypassed source access: %+v %v", choices, err)
	}
}
