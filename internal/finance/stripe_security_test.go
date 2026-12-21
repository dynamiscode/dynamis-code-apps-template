package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeRefundFailureRetainsVerifiedEvidence(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		ctx := context.Background()
		db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err = database.Migrate(ctx, db, config.SQLite); err != nil {
			t.Fatal(err)
		}
		testStripeRefundFailureRetainsVerifiedEvidence(t, db, config.SQLite)
	})
	t.Run("postgres", func(t *testing.T) {
		testStripeRefundFailureRetainsVerifiedEvidence(t, testdb.Postgres(t), config.Postgres)
	})
}
func testStripeRefundFailureRetainsVerifiedEvidence(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-security@example.com", Password: "long-enough-password", WorkspaceName: "Stripe"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WebhooksManage)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	service := NewStripeService(db, auth, &keys)
	reader := &stripeServiceReader{refund: stripeResource{ID: "re_1", Object: "refund", Status: "succeeded", Amount: 900, Currency: "eur", PaymentIntent: "pi_verified", Charge: "ch_verified"}}
	service.reader = reader
	connection, err := service.Connect(ctx, actor, owner.WorkspaceID, StripeConnectInput{APIKey: "rk_test_synthetic", WebhookSecret: stripeTestSecret, Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ingest := func(body string) error {
		reader.recordEvent(body)
		return service.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body))
	}
	accountless := strings.Replace(stripeTestBody, `"account":"acct_1"`, `"account":null`, 1)
	reader.recordEvent(accountless)
	reader.eventErr = errors.New("provider unavailable")
	if err = service.Ingest(ctx, connection.EndpointToken, stripeTestSignature(accountless, time.Now().Unix()), []byte(accountless)); !errors.Is(err, errStripeUnavailable) {
		t.Fatalf("unverified account event accepted: %v", err)
	}
	reader.eventErr = nil
	other := reader.events["evt_1"]
	other.Currency = "gbp"
	reader.events["evt_1"] = other
	if err = service.Ingest(ctx, connection.EndpointToken, stripeTestSignature(accountless, time.Now().Unix()), []byte(accountless)); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("mismatched account event accepted: %v", err)
	}
	empty, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(empty) != 0 {
		t.Fatalf("unverified event became evidence: %+v %v", empty, err)
	}
	if err = ingest(accountless); err != nil {
		t.Fatal(err)
	}
	initial, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(initial) != 0 {
		t.Fatalf("ambiguous review exposed: %+v error=%v", initial, err)
	}
	var reviewID int64
	if err = db.QueryRowContext(ctx, `SELECT id FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND object_type='refund' AND object_id='re_1'`, owner.WorkspaceID).Scan(&reviewID); err != nil {
		t.Fatal(err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, reviewID, "reviewed", "ambiguous evidence"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("ambiguous review reconciled: %v", err)
	}
	reader.err = errors.New("timeout")
	if err = ingest(strings.Replace(stripeTestBody, "evt_1", "evt_failure", 1)); err != nil {
		t.Fatal(err)
	}
	reviews, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 0 {
		t.Fatalf("ambiguous timeout review exposed: %+v error=%v", reviews, err)
	}
	var amount int64
	var currency, paymentIntent, charge, status string
	if err = db.QueryRowContext(ctx, `SELECT amount_minor,currency,payment_intent_id,charge_id,provider_status FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, reviewID).Scan(&amount, &currency, &paymentIntent, &charge, &status); err != nil || amount != 900 || currency != "eur" || paymentIntent != "pi_verified" || charge != "ch_verified" || status != "unknown" {
		t.Fatalf("verified evidence lost on timeout: %d %q %q %q %q %v", amount, currency, paymentIntent, charge, status, err)
	}
	var rawPI, rawCharge string
	if err = db.QueryRowContext(ctx, `SELECT review_payment_intent_id,review_charge_id FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_failure'`, owner.WorkspaceID).Scan(&rawPI, &rawCharge); err != nil || rawPI != "pi_1" || rawCharge != "ch_1" {
		t.Fatalf("immutable event evidence lost: %q %q %v", rawPI, rawCharge, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 100)
	if err != nil || count != 0 || section["stripeUnresolvedRecords"] != true {
		t.Fatalf("ambiguous evidence indicator: section=%v count=%d err=%v", section, count, err)
	}
	payload, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"evt_failure", "pi_verified", "ch_verified", "re_1"} {
		if strings.Contains(string(payload), secret) {
			t.Fatalf("ambiguous evidence leaked %q: %s", secret, payload)
		}
	}
}
