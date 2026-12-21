package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeExceptionMatchSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeExceptionMatch(t, newReceiptFixture(t, db, config.SQLite))
}

func TestStripeExceptionMatchPostgres(t *testing.T) {
	testStripeExceptionMatch(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func testStripeExceptionMatch(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_currency,received_status) VALUES($1,'acct_exception','test','evt_exception','payment_intent.succeeded','payment_intent','pi_exception','2021-01-01T00:00:00Z','2021','usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	var reviewID int64
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_exception','test','payment_intent','pi_exception',1000,'usd','succeeded','unknown','evt_exception','evt_exception','2021','2021') RETURNING id`, f.workspace).Scan(&reviewID)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	stripe := NewStripeService(f.db, f.auth, &keys)
	input := ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Reason: "Historical", OperationKey: "exception-match", ExpectedStripeEventID: "evt_exception", ExpectedOutstandingMinor: "10000"}
	denied := identity.Principal{UserID: 99999999, WorkspaceID: f.workspace, AuthMethod: "test"}
	for _, id := range []int64{reviewID, reviewID + 1000} {
		if _, err = stripe.MatchReview(ctx, denied, f.workspace, id, input); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("unauthorized review leaked existence: %v", err)
		}
	}
	if _, err = stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("missing received evidence: %v", err)
	}
	var status string
	var count int
	if err = f.db.QueryRowContext(ctx, `SELECT reconciliation_status FROM finance_stripe_object_reviews WHERE id=$1`, reviewID).Scan(&status); err != nil || status != "unknown" {
		t.Fatalf("failed match changed review: %s %v", status, err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_provider_collections WHERE workspace_id=$1`, f.workspace).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed match created collection: %d %v", count, err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_exception','test','evt_valid','payment_intent.succeeded','payment_intent','pi_valid','2021-01-01T00:00:00Z','2021',1000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_exception','test','payment_intent','pi_valid',1000,'usd','succeeded','unknown','evt_valid','evt_valid','2021','2021') RETURNING id`, f.workspace).Scan(&reviewID)
	if err != nil {
		t.Fatal(err)
	}
	input.ExpectedStripeEventID = "evt_valid"
	stale := input
	stale.ExpectedStripeEventID = "evt_stale"
	if _, err = stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale event accepted: %v", err)
	}
	stale = input
	stale.ExpectedOutstandingMinor = "9999"
	if _, err = stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale outstanding accepted: %v", err)
	}
	collection, err := stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, input)
	if err != nil {
		t.Fatalf("match failed: %v", err)
	}
	retry, err := stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, input)
	if err != nil || retry.ID != collection.ID {
		t.Fatalf("idempotent retry: %+v %v", retry, err)
	}
	duplicate := input
	duplicate.OperationKey = "exception-duplicate"
	if _, err = stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, duplicate); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate object accepted: %v", err)
	}
	reviews, err := stripe.Reviews(ctx, f.actor, f.workspace, 1)
	if err != nil || len(reviews) != 1 || reviews[0].ObjectID != "pi_exception" {
		t.Fatalf("incorrect pending queue: %+v %v", reviews, err)
	}
	if err = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_review_history WHERE workspace_id=$1 AND review_id=$2`, f.workspace, reviewID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("review history: %d %v", count, err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_exception','test','evt_race','payment_intent.succeeded','payment_intent','pi_exception_race','2021-01-01T00:00:00Z','2021',1000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_exception','test','payment_intent','pi_exception_race',1000,'usd','succeeded','unknown','evt_race','evt_race','2021','2021') RETURNING id`, f.workspace).Scan(&reviewID)
	if err != nil {
		t.Fatal(err)
	}
	input.ExpectedStripeEventID = "evt_race"
	input.ExpectedOutstandingMinor = "9000"
	results := make(chan error, 2)
	start := make(chan struct{})
	for _, key := range []string{"exception-race-1", "exception-race-2"} {
		raceInput := input
		raceInput.OperationKey = key
		go func() {
			<-start
			_, err := stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, raceInput)
			results <- err
		}()
	}
	close(start)
	var successes, conflicts int
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("concurrent match failed unexpectedly: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent matches: %d successes, %d conflicts", successes, conflicts)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_exception','test','evt_cross_path','payment_intent.succeeded','payment_intent','pi_cross_path','2021-01-01T00:00:00Z','2021',1000,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.QueryRowContext(ctx, `INSERT INTO finance_stripe_object_reviews(workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES($1,'acct_exception','test','payment_intent','pi_cross_path',1000,'usd','succeeded','reviewed','evt_cross_path','evt_cross_path','2021','2021') RETURNING id`, f.workspace).Scan(&reviewID)
	if err != nil {
		t.Fatal(err)
	}
	input.ExpectedStripeEventID = "evt_cross_path"
	input.ExpectedOutstandingMinor = "8000"
	input.OperationKey = "exception-cross-queue"
	legacy := input
	legacy.Provider = "stripe"
	legacy.ProviderAccount = "acct_exception"
	legacy.ProviderEnvironment = "test"
	legacy.ProviderObjectType = "payment_intent"
	legacy.ProviderReference = "pi_cross_path"
	legacy.OperationKey = "exception-cross-legacy"
	start = make(chan struct{})
	go func() {
		<-start
		_, err := stripe.MatchReview(ctx, f.actor, f.workspace, reviewID, input)
		results <- err
	}()
	go func() {
		<-start
		_, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, legacy)
		results <- err
	}()
	close(start)
	successes, conflicts = 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("cross-path match failed unexpectedly: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("cross-path matches: %d successes, %d conflicts", successes, conflicts)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_exception','test','evt_valid_conflict','payment_intent.succeeded','payment_intent','pi_valid','2021-01-02T00:00:00Z','2021',900,'usd','succeeded')`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `UPDATE finance_stripe_object_reviews SET latest_event_id='evt_valid_conflict',reconciliation_status='unknown' WHERE workspace_id=$1 AND object_id='pi_valid'`, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	reviews, err = stripe.Reviews(ctx, f.actor, f.workspace, 1)
	if err != nil {
		t.Fatal(err)
	}
	var held bool
	for _, review := range reviews {
		if review.ObjectID == "pi_valid" {
			held = review.AlreadyLinked && review.ReconciliationRequired && review.LinkedReceivableID != nil && *review.LinkedReceivableID == f.receivable.ID
		}
	}
	if !held {
		t.Fatalf("contradictory linked collection missing hold: %+v", reviews)
	}
}
