package finance

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

const StripeSnapshotAPIVersion = "2026-10-28.endive"

// StripeSnapshot contains only the provider fields needed for review and matching.
type StripeSnapshot struct {
	EventID        string
	EventType      string
	Account        string
	Livemode       bool
	Created        int64
	APIVersion     string
	ObjectID       string
	ObjectType     string
	Status         string
	Amount         *int64
	AmountReceived *int64
	Currency       string
	PaymentIntent  string
	Charge         string
	RequiresReview bool
}

// stripeReference accepts either an unexpanded ID or an expanded Stripe object.
type stripeReference string

func (r *stripeReference) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	var id string
	if err := json.Unmarshal(data, &id); err == nil {
		*r = stripeReference(id)
		return nil
	}
	var object struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	*r = stripeReference(object.ID)
	return nil
}

// VerifyStripeSnapshot verifies the exact signed body before parsing a snapshot event.
func VerifyStripeSnapshot(body []byte, signature, secret string, now time.Time) (StripeSnapshot, error) {
	invalidSignature := errors.New("invalid Stripe signature")
	if secret == "" {
		return StripeSnapshot{}, invalidSignature
	}
	var timestamp string
	var signatures []string
	for _, part := range strings.Split(signature, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			if timestamp != "" || value == "" {
				return StripeSnapshot{}, invalidSignature
			}
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || seconds < 0 || len(signatures) == 0 {
		return StripeSnapshot{}, invalidSignature
	}
	signedAt := time.Unix(seconds, 0)
	if signedAt.Before(now.Add(-5*time.Minute)) || signedAt.After(now.Add(5*time.Minute)) {
		return StripeSnapshot{}, invalidSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := mac.Sum(nil)
	matched := false
	for _, value := range signatures {
		candidate, err := hex.DecodeString(value)
		if err == nil && hmac.Equal(candidate, expected) {
			matched = true
		}
	}
	if !matched {
		return StripeSnapshot{}, invalidSignature
	}
	return decodeStripeSnapshot(body)
}

func decodeStripeSnapshot(body []byte) (StripeSnapshot, error) {
	var event struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Account    string `json:"account"`
		Livemode   *bool  `json:"livemode"`
		Created    *int64 `json:"created"`
		APIVersion string `json:"api_version"`
		Data       struct {
			Object struct {
				ID             string          `json:"id"`
				Object         string          `json:"object"`
				Status         string          `json:"status"`
				Amount         *int64          `json:"amount"`
				AmountReceived json.RawMessage `json:"amount_received"`
				Currency       string          `json:"currency"`
				PaymentIntent  stripeReference `json:"payment_intent"`
				Charge         stripeReference `json:"charge"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return StripeSnapshot{}, errors.New("invalid Stripe snapshot JSON")
	}
	if event.APIVersion != StripeSnapshotAPIVersion {
		return StripeSnapshot{}, errors.New("unsupported Stripe API version")
	}
	if event.ID == "" || event.Livemode == nil || event.Created == nil || *event.Created < 0 {
		return StripeSnapshot{}, errors.New("incomplete Stripe snapshot event")
	}
	o := event.Data.Object
	var amountReceived *int64
	if (o.Object == "payment_intent" || event.Type == "payment_intent.succeeded") && len(o.AmountReceived) > 0 {
		if err := json.Unmarshal(o.AmountReceived, &amountReceived); err != nil {
			return StripeSnapshot{}, errors.New("invalid Stripe snapshot JSON")
		}
	}
	result := StripeSnapshot{
		EventID: event.ID, EventType: event.Type, Account: event.Account,
		APIVersion: event.APIVersion,
		ObjectID:   o.ID, ObjectType: o.Object, Status: o.Status, Amount: o.Amount,
		AmountReceived: amountReceived,
		Currency:       o.Currency, PaymentIntent: string(o.PaymentIntent), Charge: string(o.Charge),
	}
	result.Livemode = *event.Livemode
	result.Created = *event.Created
	var expectedObject string
	switch event.Type {
	case "payment_intent.succeeded":
		expectedObject = "payment_intent"
	case "refund.created", "refund.updated", "refund.failed":
		expectedObject = "refund"
	case "charge.dispute.created", "charge.dispute.closed":
		expectedObject = "dispute"
	}
	result.RequiresReview = expectedObject == "" || o.Object != expectedObject || o.ID == "" ||
		o.Status == "" || o.Amount == nil || o.Currency == "" || expectedObject == "dispute"
	if expectedObject == "payment_intent" && (o.Status != "succeeded" ||
		o.Amount == nil || *o.Amount <= 0 || amountReceived == nil || *amountReceived <= 0 || *amountReceived > *o.Amount) {
		result.RequiresReview = true
	}
	if expectedObject == "refund" {
		switch o.Status {
		case "pending", "requires_action", "succeeded", "failed", "canceled":
		default:
			result.RequiresReview = true
		}
	}
	return result, nil
}
