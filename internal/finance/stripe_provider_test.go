package finance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStripeReaderUsesReadOnlyVersionedRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if r.Method != http.MethodGet || r.Header.Get("Stripe-Version") != stripeAPIVersion || !ok || user != "rk_test_synthetic" || password != "" {
			t.Errorf("unexpected Stripe request")
		}
		switch r.URL.Path {
		case "/v1/account":
			_, _ = w.Write([]byte(`{"id":"acct_synthetic","object":"account"}`))
		case "/v1/refunds/re_synthetic":
			_, _ = w.Write([]byte(`{"id":"re_synthetic","object":"refund","status":"succeeded","amount":123,"currency":"usd"}`))
		case "/v1/events/evt_1":
			_, _ = w.Write([]byte(`{"object":"event",` + stripeTestBody[1:]))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	reader := &stripeHTTPReader{client: server.Client(), base: server.URL}
	account, err := reader.Account(context.Background(), "rk_test_synthetic")
	if err != nil || account.ID != "acct_synthetic" {
		t.Fatalf("account = %+v, err = %v", account, err)
	}
	refund, err := reader.Refund(context.Background(), "rk_test_synthetic", "re_synthetic")
	if err != nil || refund.Status != "succeeded" || refund.Amount != 123 {
		t.Fatalf("refund = %+v, err = %v", refund, err)
	}
	_, err = reader.Refund(context.Background(), "rk_test_synthetic", "re_../account")
	if err == nil {
		t.Fatal("accepted an invalid refund ID")
	}
	event, err := reader.Event(context.Background(), "rk_test_synthetic", "evt_1")
	if err != nil || event.EventID != "evt_1" || event.EventType != "refund.updated" ||
		event.Account != "acct_1" || event.Livemode || event.Created != 1700000000 ||
		event.APIVersion != StripeSnapshotAPIVersion || event.ObjectID != "re_1" ||
		event.ObjectType != "refund" || event.Status != "succeeded" ||
		event.Amount == nil || *event.Amount != 1250 || event.Currency != "usd" ||
		event.PaymentIntent != "pi_1" || event.Charge != "ch_1" || event.RequiresReview {
		t.Fatalf("event = %+v, err = %v", event, err)
	}
}

func TestStripeReaderEventRejectsBadResponses(t *testing.T) {
	valid := `{"object":"event",` + stripeTestBody[1:]
	tests := []struct {
		name, body string
		status     int
	}{
		{"malformed", `{`, http.StatusOK},
		{"trailing JSON", valid + `{}`, http.StatusOK},
		{"wrong object", strings.Replace(valid, `"object":"event"`, `"object":"refund"`, 1), http.StatusOK},
		{"missing object", stripeTestBody, http.StatusOK},
		{"wrong ID", strings.Replace(valid, `"evt_1"`, `"evt_other"`, 1), http.StatusOK},
		{"missing livemode", strings.Replace(valid, `"livemode":false,`, "", 1), http.StatusOK},
		{"invalid created", strings.Replace(valid, `"created":1700000000`, `"created":"bad"`, 1), http.StatusOK},
		{"unsupported version", strings.Replace(valid, StripeSnapshotAPIVersion, "2020-01-01", 1), http.StatusOK},
		{"oversized", valid + strings.Repeat(" ", 1<<20), http.StatusOK},
		{"provider error", "secret provider response", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			reader := &stripeHTTPReader{client: server.Client(), base: server.URL}
			_, err := reader.Event(context.Background(), "rk_test_synthetic", "evt_1")
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestStripeReaderEventRejectsInvalidPaths(t *testing.T) {
	reader := &stripeHTTPReader{}
	for _, id := range []string{"", "evt_", "re_1", "evt_../account", "evt_1?x=1", "evt_1#x", "evt_1%2faccount"} {
		if _, err := reader.Event(context.Background(), "key", id); err == nil {
			t.Errorf("accepted event ID %q", id)
		}
	}
}

func TestStripeReaderConcealsProviderError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rk_test_synthetic", http.StatusForbidden)
	}))
	defer server.Close()
	reader := &stripeHTTPReader{client: server.Client(), base: server.URL}
	_, err := reader.Account(context.Background(), "rk_test_synthetic")
	if err == nil || strings.Contains(err.Error(), "rk_test_synthetic") {
		t.Fatalf("provider error = %v", err)
	}
}
