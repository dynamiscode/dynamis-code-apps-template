package finance

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeIntakeVersusSettlementSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeIntakeVersusSettlement(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeIntakeVersusSettlementPostgres(t *testing.T) {
	testStripeIntakeVersusSettlement(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripeIntakeVersusSettlement(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var id int64
	err := f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_1','test','payment_intent','pi_settle_race','Historical','old-settle-race','hash',$3,'2021') RETURNING id`, f.workspace, f.receivable.ID, f.actor.UserID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	attestation := StripeCollectionAttestation{Amount: "10.00", Currency: "USD", Locale: "en", EvidenceReference: "Statement", Reason: "Reviewed", Attested: true, OperationKey: "settle-race-review"}
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, attestation); err != nil {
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
	body := `{"id":"evt_settle_conflict","type":"payment_intent.succeeded","account":"acct_1","livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"pi_settle_race","object":"payment_intent","status":"succeeded","amount":1000,"amount_received":900,"currency":"usd"}}}`
	reader.recordEvent(body)
	settlement := ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{id}, SettledOn: "2021-01-03", Amount: "10.00", Currency: "USD", Locale: "en", Reference: "race bank statement", Reason: "Historical", OperationKey: "settle-race"}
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
		_, e := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, settlement)
		results <- outcome{false, e}
	}()
	close(start)
	var retry, settled bool
	for range 2 {
		r := <-results
		var state interface{ SQLState() string }
		if r.err != nil && !errors.Is(r.err, ErrConflict) && !(errors.As(r.err, &state) && state.SQLState() == "40001") {
			t.Fatalf("concurrent settlement/intake: %v", r.err)
		}
		if r.intake && r.err != nil {
			retry = true
		}
		if !r.intake && r.err == nil {
			settled = true
		}
	}
	if retry {
		if err = stripe.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body)); err != nil {
			t.Fatalf("retry intake: %v", err)
		}
	}
	var events, settlements, movements int
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_settle_conflict'`, f.workspace).Scan(&events); err != nil || events != 1 {
		t.Fatalf("conflicting event: %d %v", events, err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_provider_settlements WHERE workspace_id=$1 AND operation_key='settle-race'`, f.workspace).Scan(&settlements); err != nil {
		t.Fatal(err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1 AND operation_key='provider-settlement:settle-race'`, f.workspace).Scan(&movements); err != nil {
		t.Fatal(err)
	}
	if settled && (settlements != 1 || movements != 1) || !settled && (settlements != 0 || movements != 0) {
		t.Fatalf("settlement not atomic: success=%v settlements=%d movements=%d", settled, settlements, movements)
	}
	if _, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{id}, SettledOn: "2021-01-03", Amount: "10.00", Currency: "USD", Locale: "en", Reference: "second race bank statement", Reason: "Historical", OperationKey: "settle-race-again"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting intake left collection settleable: %v", err)
	}
}
