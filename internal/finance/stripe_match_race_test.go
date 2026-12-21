package finance

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeIntakeVersusMatchSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeIntakeVersusMatch(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeIntakeVersusMatchPostgres(t *testing.T) {
	testStripeIntakeVersusMatch(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripeIntakeVersusMatch(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_1','test','evt_match_original','payment_intent.succeeded','payment_intent','pi_match_race','2021','2021',1000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_1','test','payment_intent','pi_match_race',1000,'usd','succeeded','reviewed','evt_match_original','evt_match_original','2021','2021')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	stripe := NewStripeService(f.db, f.auth, &keys)
	reader := &stripeServiceReader{}
	stripe.reader = reader
	connection, err := stripe.Connect(ctx, f.actor, f.workspace, StripeConnectInput{APIKey: "rk_test_synthetic", WebhookSecret: stripeTestSecret, Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"id":"evt_match_conflict","type":"payment_intent.succeeded","account":"acct_1","livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"pi_match_race","object":"payment_intent","status":"succeeded","amount":1000,"amount_received":900,"currency":"usd"}}}`
	reader.recordEvent(body)
	input := ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "stripe", ProviderAccount: "acct_1", ProviderEnvironment: "test", ProviderObjectType: "payment_intent", ProviderReference: "pi_match_race", Reason: "Historical", OperationKey: "race-match"}
	type outcome struct {
		intake bool
		err    error
	}
	results := make(chan outcome, 2)
	start := make(chan struct{})
	go func() {
		<-start
		results <- outcome{true, stripe.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body))}
	}()
	go func() {
		<-start
		_, e := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, input)
		results <- outcome{false, e}
	}()
	close(start)
	var retry, matched bool
	for range 2 {
		r := <-results
		var state interface{ SQLState() string }
		if r.err != nil && !errors.Is(r.err, ErrConflict) && !(errors.As(r.err, &state) && state.SQLState() == "40001") {
			t.Fatalf("concurrent match/intake: %v", r.err)
		}
		if r.intake && r.err != nil {
			retry = true
		}
		if !r.intake && r.err == nil {
			matched = true
		}
	}
	if retry {
		if err = stripe.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body)); err != nil {
			t.Fatalf("retry intake: %v", err)
		}
	}
	var events int
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_match_conflict'`, f.workspace).Scan(&events); err != nil || events != 1 {
		t.Fatalf("conflicting event not persisted: %d %v", events, err)
	}
	var id int64
	err = f.db.QueryRowContext(ctx, `SELECT id FROM finance_provider_collections WHERE workspace_id=$1 AND operation_key='race-match'`, f.workspace).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if matched {
			t.Fatal("successful match not persisted")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{id}, SettledOn: "2021-01-03", Amount: "10.00", Currency: "USD", Locale: "en", Reference: "race deposit", Reason: "Historical", OperationKey: "race-match-settlement"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting intake left matched collection settleable: %v", err)
	}
}
