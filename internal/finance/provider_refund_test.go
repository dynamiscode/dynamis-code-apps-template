package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestProviderRefundSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testProviderRefund(t, newReceiptFixture(t, db, config.SQLite))
}

func TestProviderRefundPostgres(t *testing.T) {
	testProviderRefund(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func TestLegacySettlementGrossAfterRefundSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testLegacySettlementGrossAfterRefund(t, newReceiptFixture(t, db, config.SQLite))
}

func TestLegacySettlementGrossAfterRefundPostgres(t *testing.T) {
	testLegacySettlementGrossAfterRefund(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testLegacySettlementGrossAfterRefund(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "100.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "legacy-gross-collection", Reason: "Historical", OperationKey: "legacy-gross-collection"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: collection.ID, Amount: "20.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reference: "legacy-gross-refund", Reason: "Historical", OperationKey: "legacy-gross-refund"})
	if err != nil {
		t.Fatal(err)
	}
	oldCollection, err := scanProviderCollection(f.db.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, f.workspace, collection.ID))
	if err != nil {
		t.Fatal(err)
	}
	if oldCollection.SettlementID != nil || oldCollection.Currency != "USD" || oldCollection.CollectedOn > "2021-01-03" {
		t.Fatalf("legacy writer would reject collection: %+v", oldCollection)
	}
	oldGross, err := positionAdd(0, oldCollection.AmountMinor)
	if err != nil {
		t.Fatal(err)
	}
	var refunded int64
	if err = f.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_provider_refunds WHERE workspace_id=$1 AND collection_id=$2`, f.workspace, collection.ID).Scan(&refunded); err != nil {
		t.Fatal(err)
	}
	netTransit := oldCollection.AmountMinor - refunded
	if oldGross != 10000 || netTransit != 8000 || oldGross == netTransit {
		t.Fatalf("legacy gross=%d, refundable transit=%d", oldGross, netTransit)
	}
}

func TestReceiptCorrectionAfterReceivableReductionSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testReceiptCorrectionAfterReceivableReduction(t, newReceiptFixture(t, db, config.SQLite))
}

func TestReceiptCorrectionAfterReceivableReductionPostgres(t *testing.T) {
	testReceiptCorrectionAfterReceivableReduction(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testReceiptCorrectionAfterReceivableReduction(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	receipt, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, f.input())
	if err != nil {
		t.Fatal(err)
	}
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "60.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-02", Provider: "manual", ProviderReference: "correction-history-collection", Reason: "Historical", OperationKey: "correction-history-collection"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: collection.ID, Amount: "60.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-01", Reference: "correction-history-refund", Reason: "Historical", OperationKey: "correction-history-refund"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.CorrectReceivable(ctx, f.actor, f.workspace, f.receivable.ID, ReceivableCorrection{Amount: "40.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", CorrectionOn: "2021-03-01", Reason: "Reduced amount", OperationKey: "correction-history-receivable", ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	corrected, err := f.service.CorrectReceipt(ctx, f.actor, f.workspace, ReceiptCorrection{ReceiptID: receipt.ID, EffectiveOn: "2021-04-01", Reason: "Receipt correction", OperationKey: "correction-history-receipt", ExpectedOutstandingMinor: "0", ExpectedBalanceMinor: "14000", ExpectedRevision: "2"})
	if err != nil || corrected.AmountMinor != -4000 {
		t.Fatalf("receipt correction after reduction: %+v %v", corrected, err)
	}
	current, _, err := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, "2021-04-01")
	if err != nil || current.OutstandingMinor != 4000 || current.AppliedMinor != 0 {
		t.Fatalf("corrected balance: %+v %v", current, err)
	}
}

func testProviderRefund(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "100.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "refund-collection", Reason: "Historical collection", OperationKey: "refund-collection"})
	if err != nil {
		t.Fatal(err)
	}
	input := ProviderRefundInput{CollectionID: collection.ID, Amount: "20.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reference: "refund-one", Reason: "Historical refund", OperationKey: "refund-one"}
	refund, err := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, input)
	if err != nil || refund.AmountMinor != 2000 || refund.AccountID != nil || refund.MovementID != nil {
		t.Fatalf("in-transit refund: %+v %v", refund, err)
	}
	replay, err := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, input)
	if err != nil || replay.ID != refund.ID {
		t.Fatalf("refund replay: %+v %v", replay, err)
	}
	changed := input
	changed.Amount = "21.00"
	if _, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	duplicate := input
	duplicate.OperationKey = "refund-duplicate"
	if _, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, duplicate); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate reference: %v", err)
	}
	tooMuch := input
	tooMuch.Amount, tooMuch.Reference, tooMuch.OperationKey = "80.01", "refund-over", "refund-over"
	if _, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, tooMuch); !errors.Is(err, ErrConflict) {
		t.Fatalf("refund exceeds collection: %v", err)
	}
	early := input
	early.EffectiveOn, early.Reference, early.OperationKey = "2020-12-31", "refund-early", "refund-early"
	if _, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, early); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("refund before collection: %v", err)
	}
	for _, c := range []struct {
		date                 string
		applied, outstanding int64
		status               string
	}{{"2021-01-01", 10000, 0, "paid"}, {"2021-01-02", 8000, 2000, "partial"}} {
		r, _, e := f.service.GetReceivable(ctx, f.actor, f.workspace, f.receivable.ID, c.date)
		if e != nil || r.AppliedMinor != c.applied || r.OutstandingMinor != c.outstanding || r.Status != c.status {
			t.Fatalf("receivable at %s: %+v %v", c.date, r, e)
		}
		list, e := f.service.ListReceivablesFiltered(ctx, f.actor, f.workspace, c.date, 1, 0, 0, c.status)
		if e != nil || len(list) != 1 || list[0].ID != f.receivable.ID {
			t.Fatalf("filtered receivable at %s: %+v %v", c.date, list, e)
		}
	}
	account, _, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 10000 || account.Revision != f.account.Revision {
		t.Fatalf("transit refund changed account: %+v %v", account, err)
	}
	settlement := ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: account.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2021-01-03", Amount: "80.00", Currency: "USD", Locale: "en", Reference: "net-deposit", Reason: "Historical settlement", OperationKey: "net-deposit"}
	result, err := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, settlement)
	if err != nil || result.GrossMinor != 8000 || result.NetMinor != 8000 {
		t.Fatalf("net settlement: %+v %v", result, err)
	}
	settled := ProviderRefundInput{CollectionID: collection.ID, AccountID: account.ID, ExpectedRevision: account.Revision + 1, Amount: "10.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-04", Reference: "refund-settled", Reason: "Historical refund", OperationKey: "refund-settled"}
	debit, err := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, settled)
	if err != nil || debit.AccountID == nil || *debit.AccountID != account.ID || debit.MovementID == nil {
		t.Fatalf("settled refund: %+v %v", debit, err)
	}
	account, _, err = f.service.Get(ctx, f.actor, f.workspace, account.ID)
	if err != nil || account.BalanceMinor != 17000 || account.Revision != settled.ExpectedRevision+1 {
		t.Fatalf("settled refund balance: %+v %v", account, err)
	}
	empty, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Empty", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Empty", OperationKey: "refund-empty"})
	if err != nil {
		t.Fatal(err)
	}
	insufficient := settled
	insufficient.AccountID, insufficient.ExpectedRevision = empty.ID, empty.Revision
	insufficient.Reference, insufficient.OperationKey = "refund-insufficient", "refund-insufficient"
	if _, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, insufficient); !errors.Is(err, ErrConflict) {
		t.Fatalf("insufficient refund funds: %v", err)
	}
	emptyAfter, _, err := f.service.Get(ctx, f.actor, f.workspace, empty.ID)
	if err != nil || emptyAfter.BalanceMinor != 0 || emptyAfter.Revision != empty.Revision {
		t.Fatalf("insufficient funds changed account: %+v %v", emptyAfter, err)
	}
	items, err := f.service.ListProviderRefunds(ctx, f.actor, f.workspace, collection.ID)
	if err != nil || len(items) != 2 {
		t.Fatalf("refund history after rollback: %+v %v", items, err)
	}

	raced, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "refund-race-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	raceCollection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: raced.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "refund-race-collection", Reason: "Historical", OperationKey: "refund-race-collection"})
	if err != nil {
		t.Fatal(err)
	}
	start, results := make(chan struct{}), make(chan error, 2)
	for _, key := range []string{"refund-race-a", "refund-race-b"} {
		go func(key string) {
			<-start
			_, e := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: raceCollection.ID, Amount: "7.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reference: key, Reason: "Historical", OperationKey: key})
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
			t.Fatalf("concurrent refund: %v", e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("concurrent refunds successes=%d conflicts=%d", success, conflicts)
	}

	stripeReceivable, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "refund-stripe-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_refund','test','evt_refund','payment_intent.succeeded','payment_intent','pi_refund','2021','2021',1000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_refund','test','payment_intent','pi_refund',1000,'usd','succeeded','reviewed','evt_refund','evt_refund','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	stripe, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: stripeReceivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "stripe", ProviderAccount: "acct_refund", ProviderEnvironment: "test", ProviderObjectType: "payment_intent", ProviderReference: "pi_refund", Reason: "Historical", OperationKey: "refund-stripe-collection"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_refund','test','evt_refund_bad','payment_intent.succeeded','payment_intent','pi_refund','2022','2022',999,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: stripe.ID, Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reference: "refund-held", Reason: "Historical", OperationKey: "refund-held"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("held evidence refund: %v", err)
	}
}

func TestRefundTransitiveHoldSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testRefundTransitiveHold(t, newReceiptFixture(t, db, config.SQLite))
}

func TestRefundTransitiveHoldPostgres(t *testing.T) {
	testRefundTransitiveHold(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func TestTransitRefundHistoryHeldSettlementSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testTransitRefundHistoryHeldSettlement(t, newReceiptFixture(t, db, config.SQLite))
}

func TestTransitRefundHistoryHeldSettlementPostgres(t *testing.T) {
	testTransitRefundHistoryHeldSettlement(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testTransitRefundHistoryHeldSettlement(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	manual, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "40.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "history-manual", Reason: "Historical", OperationKey: "history-manual"})
	if err != nil {
		t.Fatal(err)
	}
	refund, err := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: manual.ID, Amount: "10.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reference: "history-transit-refund", Reason: "Historical", OperationKey: "history-transit-refund"})
	if err != nil || refund.AccountID != nil {
		t.Fatalf("transit refund: %+v %v", refund, err)
	}
	receivable, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "history-stripe-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_history','test','evt_history','payment_intent.succeeded','payment_intent','pi_history','2021','2021',1000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_history','test','payment_intent','pi_history',1000,'usd','succeeded','reviewed','evt_history','evt_history','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	stripe, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: receivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "stripe", ProviderAccount: "acct_history", ProviderEnvironment: "test", ProviderObjectType: "payment_intent", ProviderReference: "pi_history", Reason: "Historical", OperationKey: "history-stripe"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{manual.ID, stripe.ID}, SettledOn: "2021-01-03", Amount: "40.00", Currency: "USD", Locale: "en", Reference: "history-settlement", Reason: "Historical", OperationKey: "history-settlement"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := f.service.ListProviderRefunds(ctx, f.actor, f.workspace, manual.ID)
	if err != nil || len(items) != 1 || items[0].ID != refund.ID || items[0].AccountID != nil {
		t.Fatalf("history before hold: %+v %v", items, err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_history','test','evt_history_bad','payment_intent.succeeded','payment_intent','pi_history','2022','2022',999,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	items, err = f.service.ListProviderRefunds(ctx, f.actor, f.workspace, manual.ID)
	if !errors.Is(err, ErrConflict) || len(items) != 0 {
		t.Fatalf("history exposed through held settlement: %+v %v", items, err)
	}
}

func testRefundTransitiveHold(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.service.RecordReceipt(ctx, f.actor, f.workspace, f.input()); err != nil {
		t.Fatal(err)
	}
	other, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Transfer destination", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "hold-destination"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.Transfer(ctx, f.actor, f.workspace, TransferInput{AccountID: f.account.ID, DestinationAccountID: other.ID, Amount: "20.00", Locale: "en", EffectiveOn: "2021-01-02", Reason: "Historical transfer", OperationKey: "hold-transfer", ExpectedBalanceMinor: "14000", ExpectedRevision: "2", ExpectedDestinationBalanceMinor: "0", ExpectedDestinationRevision: "1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_hold','test','evt_hold','payment_intent.succeeded','payment_intent','pi_hold','2021','2021',6000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_hold','test','payment_intent','pi_hold',6000,'usd','succeeded','reviewed','evt_hold','evt_hold','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "60.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "stripe", ProviderAccount: "acct_hold", ProviderEnvironment: "test", ProviderObjectType: "payment_intent", ProviderReference: "pi_hold", Reason: "Historical", OperationKey: "hold-stripe-collection"})
	if err != nil {
		t.Fatal(err)
	}
	receivable, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "hold-refund-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: receivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "hold-refund-collection", Reason: "Historical", OperationKey: "hold-refund-collection"})
	if err != nil {
		t.Fatal(err)
	}
	transitRefund, err := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: collection.ID, Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reference: "hold-transit-refund", Reason: "Historical", OperationKey: "hold-transit-refund"})
	if err != nil || transitRefund.AccountID != nil {
		t.Fatalf("transit refund: %+v %v", transitRefund, err)
	}
	bank, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Settlement bank", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "hold-settlement-bank"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: bank.ID, ExpectedRevision: bank.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2021-01-03", Amount: "9.00", Currency: "USD", Locale: "en", Reference: "hold-settlement", Reason: "Historical", OperationKey: "hold-settlement"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.Transfer(ctx, f.actor, f.workspace, TransferInput{AccountID: other.ID, DestinationAccountID: bank.ID, Amount: "1.00", Locale: "en", EffectiveOn: "2021-01-04", Reason: "Historical transfer", OperationKey: "hold-second-transfer", ExpectedBalanceMinor: "2000", ExpectedRevision: "2", ExpectedDestinationBalanceMinor: "900", ExpectedDestinationRevision: "2"})
	if err != nil {
		t.Fatal(err)
	}
	refunds, err := f.service.ListProviderRefunds(ctx, f.actor, f.workspace, collection.ID)
	if err != nil || len(refunds) != 1 || refunds[0].ID != transitRefund.ID || refunds[0].AccountID != nil {
		t.Fatalf("transit refund history before hold: %+v %v", refunds, err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_hold','test','evt_hold_bad','payment_intent.succeeded','payment_intent','pi_hold','2022','2022',5999,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []AccountID{f.account.ID, other.ID} {
		if _, _, err = f.service.Get(ctx, f.actor, f.workspace, id); !errors.Is(err, ErrConflict) {
			t.Fatalf("account %v should inherit evidence hold: %v", id, err)
		}
	}
	_, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: collection.ID, AccountID: other.ID, ExpectedRevision: other.Revision + 2, Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-04", Reference: "held-transitive-refund", Reason: "Historical", OperationKey: "held-transitive-refund"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("refund from transitively held account: %v", err)
	}
	refunds, err = f.service.ListProviderRefunds(ctx, f.actor, f.workspace, collection.ID)
	if !errors.Is(err, ErrConflict) || len(refunds) != 0 {
		t.Fatalf("held settlement account exposed transit refund history: %+v %v", refunds, err)
	}
}
