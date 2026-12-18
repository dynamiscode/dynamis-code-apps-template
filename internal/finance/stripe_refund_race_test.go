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
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	service := NewStripeService(db, auth, &keys)
	reader := &racingRefundReader{started: make(chan struct{}), release: make(chan struct{})}
	service.reader = reader
	connection, err := service.Connect(ctx, actor, owner.WorkspaceID, StripeConnectInput{APIKey: "rk_test_synthetic", WebhookSecret: stripeTestSecret, Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	oldBody := strings.Replace(stripeTestBody, "evt_1", "evt_old", 1)
	newBody := strings.Replace(strings.Replace(stripeTestBody, "evt_1", "evt_new", 1), "1700000000", "1700000001", 1)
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
