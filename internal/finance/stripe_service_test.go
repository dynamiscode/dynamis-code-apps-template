package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

type stripeServiceReader struct {
	mu           sync.Mutex
	refund       stripeResource
	err          error
	calls        int
	accountCalls int
	onAccount    func()
	events       map[string]StripeSnapshot
	eventErr     error
}

func (r *stripeServiceReader) Account(context.Context, string) (stripeResource, error) {
	r.accountCalls++
	if r.onAccount != nil {
		r.onAccount()
	}
	return stripeResource{ID: "acct_1", Object: "account"}, nil
}
func (r *stripeServiceReader) recordEvent(body string) {
	event, err := VerifyStripeSnapshot([]byte(body), stripeTestSignature(body, time.Now().Unix()), stripeTestSecret, time.Now())
	if err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.events == nil {
		r.events = make(map[string]StripeSnapshot)
	}
	r.events[event.EventID] = event
}
func (r *stripeServiceReader) Event(_ context.Context, _ string, eventID string) (StripeSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.eventErr != nil {
		return StripeSnapshot{}, r.eventErr
	}
	event, ok := r.events[eventID]
	if !ok {
		return StripeSnapshot{}, errStripeUnavailable
	}
	return event, nil
}
func (r *stripeServiceReader) Refund(context.Context, string, string) (stripeResource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	return r.refund, r.err
}

func TestStripeIntakeLifecycle(t *testing.T) {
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
		testStripeIntakeLifecycle(t, db, config.SQLite)
	})
	t.Run("postgres", func(t *testing.T) { testStripeIntakeLifecycle(t, testdb.Postgres(t), config.Postgres) })
}
func testStripeIntakeLifecycle(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-intake@example.com", Password: "long-enough-password", WorkspaceName: "Stripe"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WebhooksManage)
	if err != nil {
		t.Fatal(err)
	}
	var clientID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Stripe client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	finance := NewService(db, auth)
	receivable, err := finance.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: clientID, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "stripe-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1250,'USD','2021-01-01','stripe','acct_1','test','payment_intent','pi_1','Historical','stripe-collection','hash',$3,'2021')`, owner.WorkspaceID, receivable.ID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	service := NewStripeService(db, auth, &keys)
	reader := &stripeServiceReader{refund: stripeResource{ID: "re_1", Object: "refund", Status: "pending", Amount: 1250, Currency: "usd", PaymentIntent: "pi_1", Charge: "ch_1"}}
	service.reader = reader
	if _, err = service.Connect(ctx, actor, owner.WorkspaceID, StripeConnectInput{APIKey: "sk_test_synthetic", WebhookSecret: stripeTestSecret, Environment: "test"}); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("unrestricted key accepted: %v", err)
	}
	connection, err := service.Connect(ctx, actor, owner.WorkspaceID, StripeConnectInput{APIKey: "rk_test_synthetic", WebhookSecret: stripeTestSecret, Environment: "test"})
	if err != nil || connection.EndpointToken == "" {
		t.Fatalf("connect: %+v %v", connection, err)
	}
	stored, err := service.Connection(ctx, actor, owner.WorkspaceID)
	if err != nil || stored.EndpointToken != "" || stored.AccountID != "acct_1" {
		t.Fatalf("connection: %+v %v", stored, err)
	}
	if _, err = service.Reviews(ctx, actor, owner.WorkspaceID, 0); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("invalid page: %v", err)
	}
	if _, err = service.Reviews(ctx, actor, owner.WorkspaceID, 10001); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("oversized page: %v", err)
	}
	if reviews, err := service.Reviews(ctx, actor, owner.WorkspaceID, 2); err != nil || len(reviews) != 0 {
		t.Fatalf("empty page: %+v %v", reviews, err)
	}
	ingest := func(body string) error {
		reader.recordEvent(body)
		return service.Ingest(ctx, connection.EndpointToken, stripeTestSignature(body, time.Now().Unix()), []byte(body))
	}
	if err = ingest(strings.Replace(stripeTestBody, `"account":"acct_1"`, `"account":"acct_other"`, 1)); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("foreign account: %v", err)
	}
	if err = ingest(strings.Replace(stripeTestBody, `"livemode":false,`, "", 1)); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("missing mode: %v", err)
	}
	if err = ingest(strings.Replace(stripeTestBody, `"livemode":false`, `"livemode":true`, 1)); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("wrong environment: %v", err)
	}
	if err = ingest(stripeTestBody); err != nil {
		t.Fatal(err)
	}
	if err = ingest(stripeTestBody); err != nil {
		t.Fatal(err)
	}
	reviews, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 1 || reviews[0].ProviderStatus != "pending" {
		t.Fatalf("reviews: %+v %v", reviews, err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := service.Reviews(ctx, otherActor, other, 1)
	if err != nil || len(foreign) != 0 {
		t.Fatalf("cross-workspace reviews: %+v %v", foreign, err)
	}
	if err = service.Reconcile(ctx, otherActor, other, reviews[0].ID, "reviewed", "foreign"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace reconcile: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id,managing_workspace_id,created_at) VALUES ($1,$2,$3)`, owner.WorkspaceID, other, stripeNow()); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO managed_feature_restrictions (workspace_id,feature) VALUES ($1,'finance')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	beforeCalls := reader.calls
	if err = ingest(strings.Replace(stripeTestBody, "evt_1", "evt_disabled", 1)); !errors.Is(err, identity.ErrForbidden) || reader.calls != beforeCalls {
		t.Fatalf("disabled feature called provider: %v", err)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM managed_workspace_relationships WHERE workspace_id=$1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	reader.refund.Amount = 0
	if err = ingest(strings.Replace(stripeTestBody, "evt_1", "evt_partial", 1)); err != nil {
		t.Fatal(err)
	}
	partial, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(partial) != 1 || partial[0].ProviderStatus != "unknown" {
		t.Fatalf("partial refund response: %+v %v", partial, err)
	}
	reader.refund.Amount = 1250
	reader.refund.Status = "succeeded"
	old := strings.Replace(strings.Replace(stripeTestBody, "evt_1", "evt_reordered", 1), "1700000000", "1600000000", 1)
	if err = ingest(old); err != nil {
		t.Fatal(err)
	}
	reviews, err = service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 1 || reviews[0].ProviderStatus != "succeeded" || reviews[0].LatestEventID != "evt_reordered" {
		t.Fatalf("reordered refund: %+v %v", reviews, err)
	}
	raceBody := strings.Replace(stripeTestBody, "evt_1", "evt_race", 1)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _ = ingest(raceBody) }()
	}
	wg.Wait()
	if err = ingest(raceBody); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_events WHERE workspace_id=$1 AND event_id=$2`, owner.WorkspaceID, "evt_race").Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate event count: %d %v", count, err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, reviews[0].ID, "matched", "bank statement"); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("unlinked match: %v", err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, reviews[0].ID, "unmatched", "first evidence"); err != nil {
		t.Fatal(err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, reviews[0].ID, "reviewed", "bank statement"); err != nil {
		t.Fatal(err)
	}
	unsupported := strings.Replace(strings.Replace(stripeTestBody, "evt_1", "evt_unsupported", 1), "refund.updated", "refund.future", 1)
	if err = ingest(unsupported); err != nil {
		t.Fatal(err)
	}
	reviews, err = service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 1 || reviews[0].ProviderStatus != "succeeded" || reviews[0].ReconciliationStatus != "reviewed" {
		t.Fatalf("unsupported update replaced evidence: %+v %v", reviews, err)
	}
	var unsupportedID int64
	if err = db.QueryRowContext(ctx, `SELECT id FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND object_type='event' AND object_id='evt_unsupported'`, owner.WorkspaceID).Scan(&unsupportedID); err != nil {
		t.Fatal(err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, unsupportedID, "reviewed", "unknown event"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("unsupported review exposed: %v", err)
	}
	reader.err = errors.New("timeout")
	if err = ingest(strings.Replace(stripeTestBody, "evt_1", "evt_2", 1)); err != nil {
		t.Fatal(err)
	}
	reviews, err = service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 1 || reviews[0].ProviderStatus != "unknown" || reviews[0].ReconciliationStatus != "unknown" || reviews[0].LatestEventID != "evt_2" {
		t.Fatalf("timeout review: %+v %v", reviews, err)
	}
	var rawPI, rawCharge string
	if err = db.QueryRowContext(ctx, `SELECT review_payment_intent_id,review_charge_id FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_2'`, owner.WorkspaceID).Scan(&rawPI, &rawCharge); err != nil || rawPI != "pi_1" || rawCharge != "ch_1" {
		t.Fatalf("timeout lost immutable event references: %q %q %v", rawPI, rawCharge, err)
	}
	for i := range 51 {
		body := fmt.Sprintf(`{"id":"evt_extra_%d","type":"payment_intent.succeeded","account":"acct_1","livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"pi_extra_%d","object":"payment_intent","status":"succeeded","amount":1000,"amount_received":900,"currency":"usd"}}}`, i, i)
		if err = ingest(body); err != nil {
			t.Fatal(err)
		}
	}
	first, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(first) != 51 {
		t.Fatalf("first page: %d %v", len(first), err)
	}
	second, err := service.Reviews(ctx, actor, owner.WorkspaceID, 2)
	if err != nil || len(second) != 2 || first[50].ID != second[0].ID {
		t.Fatalf("second page: %+v %v", second, err)
	}
	dispute := `{"id":"evt_dispute_closed","type":"charge.dispute.closed","account":"acct_1","livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"dp_1","object":"dispute","status":"won","amount":1250,"currency":"usd","charge":"ch_1"}}}`
	if err = ingest(dispute); err != nil {
		t.Fatal(err)
	}
	earlier := strings.Replace(strings.Replace(strings.Replace(dispute, "evt_dispute_closed", "evt_dispute_created", 1), "charge.dispute.closed", "charge.dispute.created", 1), `"status":"won"`, `"status":"needs_response"`, 1)
	if err = ingest(earlier); err != nil {
		t.Fatal(err)
	}
	var disputeID int64
	var disputeStatus string
	if err = db.QueryRowContext(ctx, `SELECT id,provider_status FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND object_type='dispute' AND object_id='dp_1'`, owner.WorkspaceID).Scan(&disputeID, &disputeStatus); err != nil || disputeStatus != "unknown" {
		t.Fatalf("dispute not retained: %q %v", disputeStatus, err)
	}
	if err = service.Reconcile(ctx, actor, owner.WorkspaceID, disputeID, "reviewed", "dispute"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("unlinked dispute exposed: %v", err)
	}
	var disputePI sql.NullString
	if err = db.QueryRowContext(ctx, `SELECT review_payment_intent_id,review_charge_id FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_dispute_closed'`, owner.WorkspaceID).Scan(&disputePI, &rawCharge); err != nil || disputePI.Valid || rawCharge != "ch_1" {
		t.Fatalf("dispute event references: %+v %q %v", disputePI, rawCharge, err)
	}
	disputeReviews, err := service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(disputeReviews) != 51 {
		t.Fatalf("dispute review page: %+v %v", disputeReviews, err)
	}
	for _, review := range disputeReviews {
		if review.ID == disputeID || review.ID == unsupportedID {
			t.Fatalf("unlinked review exposed: %+v", review)
		}
	}
	if err = service.Disconnect(ctx, actor, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var auditCount int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id=$1 AND actor_user_id=$2 AND outcome='success' AND event_type IN ('finance.stripe.connected','finance.stripe.disconnected','finance.stripe.reviewed')`, owner.WorkspaceID, owner.UserID).Scan(&auditCount); err != nil || auditCount != 4 {
		t.Fatalf("audit trail: %d %v", auditCount, err)
	}
	rows, err := db.QueryContext(ctx, `SELECT metadata FROM audit_events WHERE workspace_id=$1 AND event_type='finance.stripe.reviewed' ORDER BY id`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var history []string
	for rows.Next() {
		var metadata string
		if err = rows.Scan(&metadata); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		history = append(history, metadata)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	if len(history) != 2 || !strings.Contains(history[0], stripeHash("first evidence")) || !strings.Contains(history[1], stripeHash("bank statement")) || strings.Contains(strings.Join(history, ""), "evidence") || strings.Contains(strings.Join(history, ""), "bank statement") || strings.Contains(strings.Join(history, ""), stripeTestSecret) {
		t.Fatalf("redacted review history: %v", history)
	}
	if err = ingest(stripeTestBody); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("disconnected intake: %v", err)
	}
	var api, secret *string
	if err = db.QueryRowContext(ctx, `SELECT encrypted_api_key,encrypted_webhook_secret FROM finance_stripe_connections WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&api, &secret); err != nil || api != nil || secret != nil {
		t.Fatalf("credentials retained: %v %v %v", api, secret, err)
	}
	reviews, err = service.Reviews(ctx, actor, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 51 {
		t.Fatalf("history lost: %+v %v", reviews, err)
	}
	before := reader.accountCalls
	input := StripeConnectInput{APIKey: "rk_test_synthetic", WebhookSecret: stripeTestSecret, Environment: "test"}
	if _, err = service.Connect(ctx, identity.Principal{}, owner.WorkspaceID, input); err == nil || reader.accountCalls != before {
		t.Fatalf("unauthorized provider access: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE workspace_members SET role='member' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Connect(ctx, actor, owner.WorkspaceID, input); !errors.Is(err, identity.ErrForbidden) || reader.accountCalls != before {
		t.Fatalf("revoked configuration access: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE workspace_members SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	reader.onAccount = func() {
		if err := service.Disconnect(ctx, actor, owner.WorkspaceID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = service.Connect(ctx, actor, owner.WorkspaceID, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("disconnect during verification: %v", err)
	}
	stored, err = service.Connection(ctx, actor, owner.WorkspaceID)
	if err != nil || stored.Active {
		t.Fatalf("connection revived after disconnect: %+v %v", stored, err)
	}
}
