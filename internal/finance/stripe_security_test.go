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
	if err != nil || len(initial) != 1 {
		t.Fatalf("reviews=%+v error=%v", initial, err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, initial[0].ID, "unmatched", "first review"); err != nil {
		t.Fatal(err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, initial[0].ID, "reviewed", "second review"); err != nil {
		t.Fatal(err)
	}
	reader.err = errors.New("timeout")
	if err = ingest(strings.Replace(stripeTestBody, "evt_1", "evt_failure", 1)); err != nil {
		t.Fatal(err)
	}
	reviews, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 1 {
		t.Fatalf("reviews=%+v error=%v", reviews, err)
	}
	r := reviews[0]
	if r.AmountMinor == nil || *r.AmountMinor != 900 || r.Currency != "eur" || r.PaymentIntentID != "pi_verified" || r.ChargeID != "ch_verified" || r.ProviderStatus != "unknown" {
		t.Fatalf("verified evidence lost on timeout: %+v", r)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, _, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 100)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exported), "first review") || !strings.Contains(string(exported), "second review") {
		t.Fatalf("review history missing from authorized export: %s", exported)
	}
}
