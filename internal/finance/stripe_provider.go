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
	Event(context.Context, string, string) (StripeSnapshot, error)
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

func (s *stripeHTTPReader) Event(ctx context.Context, key, eventID string) (StripeSnapshot, error) {
	if !strings.HasPrefix(eventID, "evt_") || len(eventID) == len("evt_") {
		return StripeSnapshot{}, errStripeUnavailable
	}
	for _, c := range eventID[len("evt_"):] {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return StripeSnapshot{}, errStripeUnavailable
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/v1/events/"+url.PathEscape(eventID), nil)
	if err != nil {
		return StripeSnapshot{}, errStripeUnavailable
	}
	request.SetBasicAuth(key, "")
	request.Header.Set("Stripe-Version", stripeAPIVersion)
	response, err := s.client.Do(request)
	if err != nil {
		return StripeSnapshot{}, errStripeUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return StripeSnapshot{}, errStripeUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil || len(body) > 1<<20 {
		return StripeSnapshot{}, errStripeUnavailable
	}
	var envelope struct {
		Object string `json:"object"`
	}
	if json.Unmarshal(body, &envelope) != nil || envelope.Object != "event" {
		return StripeSnapshot{}, errStripeUnavailable
	}
	snapshot, err := decodeStripeSnapshot(body)
	if err != nil || snapshot.EventID != eventID {
		return StripeSnapshot{}, errStripeUnavailable
	}
	return snapshot, nil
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
