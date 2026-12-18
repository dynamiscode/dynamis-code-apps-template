package finance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const stripeAPIVersion = "2026-10-28.endive"

var errStripeUnavailable = errors.New("stripe state unavailable")

type stripeResource struct {
	ID            string `json:"id"`
	Object        string `json:"object"`
	Status        string `json:"status"`
	Amount        int64  `json:"amount"`
	Currency      string `json:"currency"`
	PaymentIntent string `json:"payment_intent"`
	Charge        string `json:"charge"`
}

type stripeReader interface {
	Account(context.Context, string) (stripeResource, error)
	Refund(context.Context, string, string) (stripeResource, error)
}

type stripeHTTPReader struct {
	client *http.Client
	base   string
}

func newStripeHTTPReader() *stripeHTTPReader {
	return &stripeHTTPReader{client: &http.Client{Timeout: 10 * time.Second}, base: "https://api.stripe.com"}
}

func (s *stripeHTTPReader) Account(ctx context.Context, key string) (stripeResource, error) {
	return s.get(ctx, key, "/v1/account")
}

func (s *stripeHTTPReader) Refund(ctx context.Context, key, refundID string) (stripeResource, error) {
	if !strings.HasPrefix(refundID, "re_") || strings.ContainsAny(refundID, "/?#") {
		return stripeResource{}, errStripeUnavailable
	}
	return s.get(ctx, key, "/v1/refunds/"+url.PathEscape(refundID))
}

func (s *stripeHTTPReader) get(ctx context.Context, key, path string) (stripeResource, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+path, nil)
	if err != nil {
		return stripeResource{}, errStripeUnavailable
	}
	request.SetBasicAuth(key, "")
	request.Header.Set("Stripe-Version", stripeAPIVersion)
	response, err := s.client.Do(request)
	if err != nil {
		return stripeResource{}, errStripeUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return stripeResource{}, errStripeUnavailable
	}
	var result stripeResource
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil || result.ID == "" {
		return stripeResource{}, errStripeUnavailable
	}
	return result, nil
}
