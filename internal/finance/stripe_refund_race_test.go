package finance

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

type racingRefundReader struct {
	stripeServiceReader
	muRace  sync.Mutex
	first   bool
	started chan struct{}
	release chan struct{}
}

func (r *racingRefundReader) Refund(ctx context.Context, _, _ string) (stripeResource, error) {
	r.muRace.Lock()
	first := !r.first
	r.first = true
	r.muRace.Unlock()
	if first {
		close(r.started)
		select {
		case <-r.release:
			return stripeResource{ID: "re_1", Object: "refund", Status: "pending", Amount: 500, Currency: "usd", PaymentIntent: "pi_old", Charge: "ch_old"}, nil
		case <-ctx.Done():
			return stripeResource{}, ctx.Err()
		}
	}
	return stripeResource{ID: "re_1", Object: "refund", Status: "succeeded", Amount: 900, Currency: "eur", PaymentIntent: "pi_new", Charge: "ch_new"}, nil
}

func TestStripeConcurrentRefundUpdatesDoNotRegress(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		ctx := context.Background()
		db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := database.Migrate(ctx, db, config.SQLite); err != nil {
			t.Fatal(err)
		}
		testStripeConcurrentRefundUpdatesDoNotRegress(t, db, config.SQLite)
	})
	t.Run("postgres", func(t *testing.T) {
		testStripeConcurrentRefundUpdatesDoNotRegress(t, testdb.Postgres(t), config.Postgres)
	})
}

func testStripeConcurrentRefundUpdatesDoNotRegress(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-race@example.com", Password: "long-enough-password", WorkspaceName: "Stripe"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WebhooksManage)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	receivable, err := NewService(db, auth).CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "receivable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_1','test','payment_intent','pi_new','Historical','refund-race-collection','hash',$3,'2021')`, owner.WorkspaceID, receivable.ID, actor.UserID); err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	service := NewStripeService(db, auth, &keys)
	reader := &racingRefundReader{started: make(chan struct{}), release: make(chan struct{})}
	service.reader = reader
	connection, err := service.Connect(ctx, actor, owner.WorkspaceID, StripeConnectInput{APIKey: "rk_test_synthetic", WebhookSecret: stripeTestSecret, Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	baseBody := strings.NewReplacer("pi_1", "pi_new", "ch_1", "ch_new").Replace(stripeTestBody)
	oldBody := strings.Replace(baseBody, "evt_1", "evt_old", 1)
	newBody := strings.Replace(strings.Replace(baseBody, "evt_1", "evt_new", 1), "1700000000", "1700000001", 1)
	reader.recordEvent(oldBody)
	reader.recordEvent(newBody)
	ingest := func(body string) error {
		return service.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body))
	}
	oldResult := make(chan error, 1)
	go func() { oldResult <- ingest(oldBody) }()
	select {
	case <-reader.started:
	case err := <-oldResult:
		t.Fatalf("old request did not reach refund fetch: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := ingest(newBody); err != nil {
		t.Fatalf("new request: %v", err)
	}
	assertCurrent := func(latest string) {
		t.Helper()
		reviews, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
		if err != nil || len(reviews) != 1 {
			t.Fatalf("reviews: %+v, %v", reviews, err)
		}
		r := reviews[0]
		if r.ObjectID != "re_1" || r.ProviderStatus != "succeeded" || r.AmountMinor == nil || *r.AmountMinor != 900 || r.Currency != "eur" || r.PaymentIntentID != "pi_new" || r.ChargeID != "ch_new" || r.OriginalEventID != "evt_new" || r.LatestEventID != latest {
			t.Fatalf("newest refund evidence was replaced: %+v", r)
		}
	}
	assertCurrent("evt_new")
	close(reader.release)
	err = <-oldResult
	var serialization interface{ SQLState() string }
	if !errors.Is(err, ErrConflict) && !(errors.As(err, &serialization) && serialization.SQLState() == "40001") {
		t.Fatalf("old request must fail with conflict or serialization error: %v", err)
	}
	assertCurrent("evt_new")
	if err := ingest(oldBody); err != nil {
		t.Fatalf("replay with current provider state: %v", err)
	}
	assertCurrent("evt_old")
}

func TestStripeIntakeVersusRefundSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeIntakeVersusRefund(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeIntakeVersusRefundPostgres(t *testing.T) {
	testStripeIntakeVersusRefund(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripeIntakeVersusRefund(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var id int64
	err := f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_1','test','payment_intent','pi_refund_race','Historical','old-refund-race','hash',$3,'2021') RETURNING id`, f.workspace, f.receivable.ID, f.actor.UserID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	attestation := StripeCollectionAttestation{Amount: "10.00", Currency: "USD", Locale: "en", EvidenceReference: "Statement", Reason: "Reviewed", Attested: true, OperationKey: "refund-race-review"}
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
	body := `{"id":"evt_refund_race_conflict","type":"payment_intent.succeeded","account":"acct_1","livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"pi_refund_race","object":"payment_intent","status":"succeeded","amount":1000,"amount_received":900,"currency":"usd"}}}`
	reader.recordEvent(body)
	input := ProviderRefundInput{CollectionID: id, Amount: "1.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-02", Reference: "refund-race-reference", Reason: "Historical", OperationKey: "refund-race"}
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
		_, e := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, input)
		results <- outcome{false, e}
	}()
	close(start)
	var retry, refunded bool
	for range 2 {
		r := <-results
		var state interface{ SQLState() string }
		if r.err != nil && !errors.Is(r.err, ErrConflict) && !(errors.As(r.err, &state) && state.SQLState() == "40001") {
			t.Fatalf("concurrent refund/intake: %v", r.err)
		}
		if r.intake && r.err != nil {
			retry = true
		}
		if !r.intake && r.err == nil {
			refunded = true
		}
	}
	if retry {
		if err = stripe.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body)); err != nil {
			t.Fatalf("retry intake: %v", err)
		}
	}
	var events, refunds, movements int
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_refund_race_conflict'`, f.workspace).Scan(&events); err != nil || events != 1 {
		t.Fatalf("conflicting event: %d %v", events, err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_provider_refunds WHERE workspace_id=$1 AND operation_key='refund-race'`, f.workspace).Scan(&refunds); err != nil {
		t.Fatal(err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1 AND operation_key='provider-refund:refund-race'`, f.workspace).Scan(&movements); err != nil {
		t.Fatal(err)
	}
	if refunded && refunds != 1 || !refunded && refunds != 0 || movements != 0 {
		t.Fatalf("transit refund not atomic: success=%v refunds=%d movements=%d", refunded, refunds, movements)
	}
	input.Reference, input.OperationKey = "refund-after-evidence", "refund-after-evidence"
	if _, err = f.service.RecordProviderRefund(ctx, f.actor, f.workspace, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("refund accepted after conflicting evidence committed: %v", err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_provider_refunds WHERE workspace_id=$1 AND operation_key='refund-after-evidence'`, f.workspace).Scan(&refunds); err != nil || refunds != 0 {
		t.Fatalf("refund committed after evidence: %d %v", refunds, err)
	}
}
