package root

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/finance"
)

type stripeIntakeStub struct {
	body, token, signature string
	err                    error
}

func (s *stripeIntakeStub) Ingest(_ context.Context, token, signature string, body []byte) error {
	s.body, s.token, s.signature = string(body), token, signature
	return s.err
}

func TestStripeWebhookPreservesBodyAndRetriesStorageFailures(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		status int
	}{
		{"accepted", nil, http.StatusNoContent},
		{"bad signature", finance.ErrStripeInvalid, http.StatusBadRequest},
		{"storage unavailable", errors.New("unavailable"), http.StatusServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &stripeIntakeStub{err: test.err}
			body := "{ \"event\": true }\n"
			request := httptest.NewRequest(http.MethodPost, "/webhooks/stripe/synthetic", strings.NewReader(body))
			request.SetPathValue("endpointToken", "synthetic")
			request.Header.Set("Stripe-Signature", "synthetic-signature")
			response := httptest.NewRecorder()
			stripeWebhook(service).ServeHTTP(response, request)
			if response.Code != test.status || service.body != body || service.token != "synthetic" || service.signature != "synthetic-signature" {
				t.Fatalf("status=%d body=%q token=%q signature=%q", response.Code, service.body, service.token, service.signature)
			}
		})
	}
}
