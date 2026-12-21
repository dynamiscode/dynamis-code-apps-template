package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripePartialCaptureSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripePartialCapture(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripePartialCapturePostgres(t *testing.T) {
	testStripePartialCapture(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripePartialCapture(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	for _, item := range []struct {
		event, object string
		received      int
	}{{"evt_partial", "pi_partial", 600}, {"evt_old", "pi_conflict", 800}, {"evt_new", "pi_conflict", 600}} {
		_, err := f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_test','test',$2,'payment_intent.succeeded','payment_intent',$3,'2021','2021',$4,'usd','succeeded')`, f.workspace, item.event, item.object, item.received)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []struct{ object, first, last string }{{"pi_partial", "evt_partial", "evt_partial"}, {"pi_conflict", "evt_old", "evt_new"}} {
		_, err := f.db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_test','test','payment_intent',$2,1000,'usd','succeeded','reviewed',$3,$4,'2021','2021')`, f.workspace, item.object, item.first, item.last)
		if err != nil {
			t.Fatal(err)
		}
	}
	input := ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "6.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "stripe", ProviderAccount: "acct_test", ProviderEnvironment: "test", ProviderObjectType: "payment_intent", ProviderReference: "pi_conflict", Reason: "Historical collection", OperationKey: "conflict"}
	if _, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting evidence authorized: %v", err)
	}
	input.ProviderReference, input.OperationKey = "pi_partial", "partial"
	if _, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, input); err != nil {
		t.Fatalf("verified partial capture rejected: %v", err)
	}
}
