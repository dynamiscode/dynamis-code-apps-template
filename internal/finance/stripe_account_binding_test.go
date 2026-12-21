package finance

import (
	"context"
	"database/sql"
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

type accountBindingReader struct {
	events map[string]map[string]StripeSnapshot
	outage bool
}

func (r *accountBindingReader) Account(_ context.Context, key string) (stripeResource, error) {
	switch key {
	case "rk_test_account_a":
		return stripeResource{ID: "acct_a", Object: "account"}, nil
	case "rk_test_account_b":
		return stripeResource{ID: "acct_b", Object: "account"}, nil
	default:
		return stripeResource{}, errors.New("unknown account")
	}
}

func (r *accountBindingReader) Event(_ context.Context, key, eventID string) (StripeSnapshot, error) {
	if r.outage {
		return StripeSnapshot{}, errors.New("provider unavailable")
	}
	if event, ok := r.events[key][eventID]; ok {
		return event, nil
	}
	return StripeSnapshot{}, errors.New("event not found for account")
}

func (r *accountBindingReader) Refund(_ context.Context, key, id string) (stripeResource, error) {
	if key != "rk_test_account_a" || id != "re_1" {
		return stripeResource{}, errors.New("refund not found for account")
	}
	return stripeResource{ID: "re_1", Object: "refund", Status: "succeeded", Amount: 1250, Currency: "usd", PaymentIntent: "pi_1", Charge: "ch_1"}, nil
}

func TestStripeAccountlessEventAccountBinding(t *testing.T) {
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
		testStripeAccountlessEventAccountBinding(t, db, config.SQLite)
	})
	t.Run("postgres", func(t *testing.T) {
		testStripeAccountlessEventAccountBinding(t, testdb.Postgres(t), config.Postgres)
	})
}

func testStripeAccountlessEventAccountBinding(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-binding@example.com", Password: "long-enough-password", WorkspaceName: "Account A"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actorA, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WebhooksManage)
	if err != nil {
		t.Fatal(err)
	}
	workspaceB, err := auth.CreateWorkspace(ctx, actorA, identity.WorkspaceCreateInput{Name: "Account B"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actorB, err := auth.Authorize(ctx, owner.UserID, workspaceB, identity.WebhooksManage)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	service := NewStripeService(db, auth, &keys)
	reader := &accountBindingReader{events: map[string]map[string]StripeSnapshot{
		"rk_test_account_a": {},
		"rk_test_account_b": {},
	}}
	service.reader = reader
	connectionA, err := service.Connect(ctx, actorA, owner.WorkspaceID, StripeConnectInput{APIKey: "rk_test_account_a", WebhookSecret: stripeTestSecret, Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	connectionB, err := service.Connect(ctx, actorB, workspaceB, StripeConnectInput{APIKey: "rk_test_account_b", WebhookSecret: stripeTestSecret, Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if connectionA.AccountID != "acct_a" || connectionB.AccountID != "acct_b" {
		t.Fatalf("unexpected connected accounts: %+v %+v", connectionA, connectionB)
	}
	var clientID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Stripe client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	finance := NewService(db, auth)
	receivable, err := finance.CreateReceivable(ctx, actorA, owner.WorkspaceID, ReceivableInput{ClientID: clientID, Amount: "100.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "stripe-binding-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1250,'USD','2021-01-01','stripe','acct_a','test','payment_intent','pi_1','Historical','stripe-binding-collection','hash',$3,'2021')`, owner.WorkspaceID, receivable.ID, owner.UserID); err != nil {
		t.Fatal(err)
	}

	body := strings.Replace(stripeTestBody, `"account":"acct_1",`, "", 1)
	snapshot, err := VerifyStripeSnapshot([]byte(body), stripeTestSignature(body, time.Now().Unix()), stripeTestSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	reader.events["rk_test_account_a"][snapshot.EventID] = snapshot
	ingest := func(token, payload string) error {
		return service.Ingest(ctx, token, stripeTestSignature(payload, time.Now().Unix()), []byte(payload))
	}
	assertEmpty := func(t *testing.T, workspace identity.WorkspaceID, actor identity.Principal) {
		t.Helper()
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_events WHERE workspace_id=$1`, workspace).Scan(&count); err != nil || count != 0 {
			t.Fatalf("workspace events count=%d error=%v", count, err)
		}
		reviews, err := service.Reviews(ctx, actor, workspace, 1)
		if err != nil || len(reviews) != 0 {
			t.Fatalf("workspace reviews=%+v error=%v", reviews, err)
		}
	}

	if err := ingest(connectionB.EndpointToken, body); !errors.Is(err, errStripeUnavailable) {
		t.Fatalf("foreign account event without provider record: %v", err)
	}
	assertEmpty(t, workspaceB, actorB)
	foreign := snapshot
	foreign.Currency = "eur"
	reader.events["rk_test_account_b"][snapshot.EventID] = foreign
	if err := ingest(connectionB.EndpointToken, body); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("foreign account event with different provider record: %v", err)
	}
	assertEmpty(t, workspaceB, actorB)

	reader.outage = true
	if err := ingest(connectionA.EndpointToken, body); !errors.Is(err, errStripeUnavailable) {
		t.Fatalf("provider outage must be retryable: %v", err)
	}
	reader.outage = false
	assertEmpty(t, owner.WorkspaceID, actorA)

	mutations := []struct {
		name   string
		change func(*StripeSnapshot)
	}{
		{"event ID", func(s *StripeSnapshot) { s.EventID = "evt_other" }},
		{"event type", func(s *StripeSnapshot) { s.EventType = "refund.created" }},
		{"account", func(s *StripeSnapshot) { s.Account = "acct_b" }},
		{"mode", func(s *StripeSnapshot) { s.Livemode = true }},
		{"created", func(s *StripeSnapshot) { s.Created++ }},
		{"API version", func(s *StripeSnapshot) { s.APIVersion = "other" }},
		{"object ID", func(s *StripeSnapshot) { s.ObjectID = "re_other" }},
		{"object type", func(s *StripeSnapshot) { s.ObjectType = "charge" }},
		{"status", func(s *StripeSnapshot) { s.Status = "failed" }},
		{"amount", func(s *StripeSnapshot) { amount := int64(999); s.Amount = &amount }},
		{"currency", func(s *StripeSnapshot) { s.Currency = "eur" }},
		{"payment intent", func(s *StripeSnapshot) { s.PaymentIntent = "pi_other" }},
		{"charge", func(s *StripeSnapshot) { s.Charge = "ch_other" }},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := snapshot
			mutation.change(&changed)
			reader.events["rk_test_account_a"][snapshot.EventID] = changed
			if err := ingest(connectionA.EndpointToken, body); !errors.Is(err, ErrStripeInvalid) {
				t.Fatalf("mismatched provider event accepted: %v", err)
			}
			assertEmpty(t, owner.WorkspaceID, actorA)
		})
	}
	reader.events["rk_test_account_a"][snapshot.EventID] = snapshot
	liveBody := strings.Replace(body, `"livemode":false`, `"livemode":true`, 1)
	if err := ingest(connectionA.EndpointToken, liveBody); !errors.Is(err, ErrStripeInvalid) {
		t.Fatalf("live event accepted by test connection: %v", err)
	}
	assertEmpty(t, owner.WorkspaceID, actorA)

	if err := ingest(connectionA.EndpointToken, body); err != nil {
		t.Fatalf("valid accountless event: %v", err)
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_events WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&eventCount); err != nil || eventCount != 1 {
		t.Fatalf("account A events count=%d error=%v", eventCount, err)
	}
	reviews, err := service.Reviews(ctx, actorA, owner.WorkspaceID, 1)
	if err != nil || len(reviews) != 1 || reviews[0].AmountMinor == nil || *reviews[0].AmountMinor != 1250 || reviews[0].Currency != "usd" || reviews[0].PaymentIntentID != "pi_1" || reviews[0].ChargeID != "ch_1" {
		t.Fatalf("account A review=%+v error=%v", reviews, err)
	}
	assertEmpty(t, workspaceB, actorB)
}
