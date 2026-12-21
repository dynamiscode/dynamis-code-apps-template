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

func TestStripeIntakeVersusReviewSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeIntakeVersusReview(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeIntakeVersusReviewPostgres(t *testing.T) {
	testStripeIntakeVersusReview(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripeIntakeVersusReview(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_1','test','payment_intent','pi_race','Historical','legacy-race','hash',$3,'2021') RETURNING id`, f.workspace, f.receivable.ID, f.actor.UserID).Scan(&id); err != nil {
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
	body := `{"id":"evt_conflict_race","type":"payment_intent.succeeded","account":"acct_1","livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"pi_race","object":"payment_intent","status":"succeeded","amount":1000,"amount_received":900,"currency":"usd"}}}`
	reader.recordEvent(body)
	start := make(chan struct{})
	type outcome struct {
		intake bool
		err    error
	}
	result := make(chan outcome, 2)
	go func() {
		<-start
		result <- outcome{true, stripe.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body))}
	}()
	go func() {
		<-start
		result <- outcome{false, f.service.AttestStripeCollection(ctx, f.actor, f.workspace, id, StripeCollectionAttestation{Amount: "10.00", Currency: "USD", Locale: "en", EvidenceReference: "Statement", Reason: "Reviewed", Attested: true, OperationKey: "race-review"})}
	}()
	close(start)
	intakeFailed := false
	for range 2 {
		got := <-result
		var state interface{ SQLState() string }
		if got.err != nil && !errors.Is(got.err, ErrConflict) && !(errors.As(got.err, &state) && state.SQLState() == "40001") {
			t.Fatalf("concurrent review/intake: %v", got.err)
		}
		if got.intake && got.err != nil {
			intakeFailed = true
		}
	}
	if intakeFailed {
		if err = stripe.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body)); err != nil {
			t.Fatalf("retry intake: %v", err)
		}
	}
	var events int
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_conflict_race'`, f.workspace).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Fatalf("conflicting event not persisted: %d", events)
	}
	receipt := f.input()
	receipt.ExpectedOutstandingMinor = "9000"
	if _, err = f.service.RecordReceipt(ctx, f.actor, f.workspace, receipt); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting intake left receivable writable: %v", err)
	}
}
