package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestProviderSettlementSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testProviderSettlement(t, newReceiptFixture(t, db, config.SQLite))
}
func TestProviderSettlementPostgres(t *testing.T) {
	testProviderSettlement(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}
func testProviderSettlement(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	stripeReceivable, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "stripe-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	stripe := ProviderCollectionInput{ReceivableID: stripeReceivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "stripe", ProviderAccount: "acct_test", ProviderEnvironment: "test", ProviderObjectType: "payment_intent", ProviderReference: "pi_123", Reason: "Historical collection", OperationKey: "stripe-collection"}
	if _, err = f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, stripe); !errors.Is(err, ErrConflict) {
		t.Fatalf("unverified Stripe collection: %v", err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_test','test','evt_1','payment_intent.succeeded','payment_intent','pi_123','2021','2021',1000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_test','test','payment_intent','pi_123',1000,'usd','succeeded','reviewed','evt_1','evt_1','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	wrong := stripe
	wrong.Amount = "9.99"
	if _, err = f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, wrong); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched Stripe evidence: %v", err)
	}
	stripeCollection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, stripe)
	if err != nil {
		t.Fatal(err)
	}
	first := ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "40.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "collection-a", Reason: "Historical collection", OperationKey: "identify-a"}
	noReason := first
	noReason.Reason = ""
	if _, err = f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, noReason); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("backdated collection without reason: %v", err)
	}
	a, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, first)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := f.service.GetProviderCollection(ctx, f.actor, f.workspace, a.ID)
	if err != nil || pending.SettlementID != nil || pending.ID != a.ID {
		t.Fatalf("pending collection detail: %+v %v", pending, err)
	}
	again, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, first)
	if err != nil || again.ID != a.ID {
		t.Fatalf("collection retry: %+v %v", again, err)
	}
	first.OperationKey = "different"
	if _, err = f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, first); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate reference: %v", err)
	}
	bInput := first
	bInput.Amount = "60.00"
	bInput.ProviderReference = "collection-b"
	bInput.OperationKey = "identify-b"
	bInput.CollectedOn = "2021-01-02"
	b, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, bInput)
	if err != nil {
		t.Fatal(err)
	}
	extra := bInput
	extra.ProviderReference = "extra"
	extra.OperationKey = "extra"
	extra.Amount = "0.01"
	if _, err = f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, extra); !errors.Is(err, ErrConflict) {
		t.Fatalf("overpayment: %v", err)
	}
	before, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || before.BalanceMinor != 10000 {
		t.Fatalf("collection changed bank: %+v %v", before, err)
	}
	old, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, "2020-12-31")
	if err != nil || old.OutstandingMinor != 10000 {
		t.Fatalf("historical balance: %+v %v", old, err)
	}
	paid, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, "2021-01-02")
	if err != nil || paid.OutstandingMinor != 0 {
		t.Fatalf("collected balance: %+v %v", paid, err)
	}
	var categoryID transactions.CategoryID
	if err = f.db.QueryRowContext(ctx, `INSERT INTO transactions_expense_categories(workspace_id,name) VALUES($1,'Processing') RETURNING id`, f.workspace).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	settlement := ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{b.ID, a.ID}, SettledOn: "2021-01-03", Amount: "97.50", Currency: "USD", Locale: "en", Reference: "bank-deposit", Reason: "Historical deposit", OperationKey: "settle", Lines: []ProviderSettlementLineInput{{Kind: "fee", Amount: "2.00", CategoryID: categoryID, Classification: "variable", Reference: "fee statement"}, {Kind: "adjustment", Amount: "-0.50", Category: "rounding", Reference: "approved adjustment"}}}
	noSettlementReason := settlement
	noSettlementReason.Reason = ""
	if _, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, noSettlementReason); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("backdated settlement without reason: %v", err)
	}
	bad := settlement
	bad.Amount = "97.51"
	if _, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unreconciled: %v", err)
	}
	result, err := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, settlement)
	if err != nil {
		t.Fatal(err)
	}
	if result.GrossMinor != 10000 || result.NetMinor != 9750 || result.FeeMinor != 200 || result.AdjustmentMinor != -50 || len(result.Lines) != 2 {
		t.Fatalf("settlement: %+v", result)
	}
	retry, err := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, settlement)
	if err != nil || retry.ID != result.ID {
		t.Fatalf("settlement retry: %+v %v", retry, err)
	}
	detail, items, err := f.service.GetProviderSettlement(ctx, f.actor, f.workspace, result.ID)
	if err != nil || len(items) != 2 || len(detail.Lines) != 2 || detail.Lines[0].CategoryID != categoryID {
		t.Fatalf("settlement detail: %+v %+v %v", detail, items, err)
	}
	settled, err := f.service.GetProviderCollection(ctx, f.actor, f.workspace, a.ID)
	if err != nil || settled.SettlementID == nil || *settled.SettlementID != result.ID {
		t.Fatalf("settled collection detail: %+v %v", settled, err)
	}
	settlement.OperationKey = "settle-again"
	settlement.Reference = "different-deposit"
	if _, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, settlement); !errors.Is(err, ErrConflict) {
		t.Fatalf("double settlement: %v", err)
	}
	account, movements, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 19750 || account.Revision != f.account.Revision+1 || len(movements) != 2 {
		t.Fatalf("bank settlement: %+v %+v %v", account, movements, err)
	}
	transit, err := f.service.ListProviderCollections(ctx, f.actor, f.workspace, 0)
	if err != nil || len(transit) != 1 || transit[0].ID != stripeCollection.ID {
		t.Fatalf("remaining transit: %+v %v", transit, err)
	}
	denied := identity.Principal{UserID: 99999999, WorkspaceID: f.workspace, AuthMethod: "test"}
	if _, err = f.service.ListProviderCollections(ctx, denied, f.workspace, 0); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized: %v", err)
	}
	raced, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "raced-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, key := range []string{"race-a", "race-b"} {
		go func(key string) {
			<-start
			_, e := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: raced.ID, Amount: "7.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: key, Reason: "Historical collection", OperationKey: key})
			results <- e
		}(key)
	}
	close(start)
	success, conflicts := 0, 0
	for range 2 {
		e := <-results
		if e == nil {
			success++
		} else if errors.Is(e, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("concurrent collection: %v", e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("concurrent collection successes=%d conflicts=%d", success, conflicts)
	}
	stale := ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{stripeCollection.ID}, SettledOn: "2021-01-03", Amount: "10.00", Currency: "USD", Locale: "en", Reference: "stale-deposit", Reason: "Historical deposit", OperationKey: "stale-deposit"}
	if _, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale settlement: %v", err)
	}
	if _, err = f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Collision", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "provider-settlement:rollback"}); err != nil {
		t.Fatal(err)
	}
	rollback := stale
	rollback.ExpectedRevision = account.Revision
	rollback.Reference = "rollback-deposit"
	rollback.OperationKey = "rollback"
	if _, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, rollback); err == nil {
		t.Fatal("movement collision should roll back")
	}
	remaining, err := f.service.GetProviderCollectionsByIDs(ctx, f.actor, f.workspace, []int64{stripeCollection.ID})
	if err != nil || len(remaining) != 1 {
		t.Fatalf("rollback left collection settled: %+v %v", remaining, err)
	}
	unchanged, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || unchanged.BalanceMinor != account.BalanceMinor || unchanged.Revision != account.Revision {
		t.Fatalf("rollback changed account: %+v %v", unchanged, err)
	}
	start = make(chan struct{})
	results = make(chan error, 2)
	for _, key := range []string{"deposit-race-a", "deposit-race-b"} {
		go func(key string) {
			<-start
			v := stale
			v.ExpectedRevision = account.Revision
			v.OperationKey = key
			v.Reference = key
			_, e := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, v)
			results <- e
		}(key)
	}
	close(start)
	success, conflicts = 0, 0
	for range 2 {
		e := <-results
		if e == nil {
			success++
		} else if errors.Is(e, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("concurrent settlement: %v", e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("concurrent settlement successes=%d conflicts=%d", success, conflicts)
	}
}
