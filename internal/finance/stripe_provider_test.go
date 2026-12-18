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
