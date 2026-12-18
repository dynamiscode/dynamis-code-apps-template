package finance

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"
)

const stripeTestSecret = "whsec_synthetic"
const stripeTestBody = `{"id":"evt_1","type":"refund.updated","account":"acct_1","livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"re_1","object":"refund","status":"succeeded","amount":1250,"currency":"usd","payment_intent":{"id":"pi_1"},"charge":"ch_1"}}}`

func stripeTestSignature(body string, timestamp int64) string {
	mac := hmac.New(sha256.New, []byte(stripeTestSecret))
	fmt.Fprintf(mac, "%d.%s", timestamp, body)
	return fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))
}

func TestVerifyStripeSnapshot(t *testing.T) {
	now := time.Unix(1700000100, 0)
	signature := stripeTestSignature(stripeTestBody, now.Unix())
	snapshot, err := VerifyStripeSnapshot([]byte(stripeTestBody), signature, stripeTestSecret, now)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.EventID != "evt_1" || snapshot.EventType != "refund.updated" || snapshot.Account != "acct_1" ||
		snapshot.Livemode || snapshot.Created != 1700000000 || snapshot.APIVersion != StripeSnapshotAPIVersion ||
		snapshot.ObjectID != "re_1" || snapshot.ObjectType != "refund" || snapshot.Status != "succeeded" ||
		snapshot.Amount == nil || *snapshot.Amount != 1250 || snapshot.Currency != "usd" ||
		snapshot.PaymentIntent != "pi_1" || snapshot.Charge != "ch_1" || snapshot.RequiresReview {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}

func TestVerifyStripeSnapshotSignatures(t *testing.T) {
	now := time.Unix(1700000100, 0)
	valid := stripeTestSignature(stripeTestBody, now.Unix())
	tests := []struct {
		name, body, signature, secret string
		ok                            bool
	}{
		{"valid", stripeTestBody, valid, stripeTestSecret, true},
		{"multiple signatures", stripeTestBody, valid + ",v1=00", stripeTestSecret, true},
		{"valid signature last", stripeTestBody, fmt.Sprintf("t=%d,v1=00,%s", now.Unix(), strings.Split(valid, ",")[1]), stripeTestSecret, true},
		{"tampered body", stripeTestBody + " ", valid, stripeTestSecret, false},
		{"wrong secret", stripeTestBody, valid, "wrong", false},
		{"empty secret", stripeTestBody, valid, "", false},
		{"stale", stripeTestBody, stripeTestSignature(stripeTestBody, now.Unix()-301), stripeTestSecret, false},
		{"future", stripeTestBody, stripeTestSignature(stripeTestBody, now.Unix()+301), stripeTestSecret, false},
		{"boundary", stripeTestBody, stripeTestSignature(stripeTestBody, now.Unix()-300), stripeTestSecret, true},
		{"duplicate timestamp", stripeTestBody, valid + ",t=1700000100", stripeTestSecret, false},
		{"missing signature", stripeTestBody, "t=1700000100,v0=00", stripeTestSecret, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := VerifyStripeSnapshot([]byte(tt.body), tt.signature, tt.secret, now)
			if (err == nil) != tt.ok {
				t.Fatalf("accepted = %v, want %v", err == nil, tt.ok)
			}
		})
	}
}

func TestVerifyStripeSnapshotReviewAndVersion(t *testing.T) {
	now := time.Unix(1700000100, 0)
	tests := []struct {
		name, body     string
		review, reject bool
	}{
		{"unknown event", strings.Replace(stripeTestBody, "refund.updated", "refund.future", 1), true, false},
		{"unknown object", strings.Replace(stripeTestBody, `"object":"refund"`, `"object":"future"`, 1), true, false},
		{"unknown status", strings.Replace(stripeTestBody, `"status":"succeeded"`, `"status":"future"`, 1), true, false},
		{"missing amount", strings.Replace(stripeTestBody, `"amount":1250,`, "", 1), true, false},
		{"missing event ID", strings.Replace(stripeTestBody, `"id":"evt_1",`, "", 1), false, true},
		{"empty event ID", strings.Replace(stripeTestBody, `"id":"evt_1"`, `"id":""`, 1), false, true},
		{"missing livemode", strings.Replace(stripeTestBody, `"livemode":false,`, "", 1), false, true},
		{"missing created", strings.Replace(stripeTestBody, `"created":1700000000,`, "", 1), false, true},
		{"null livemode", strings.Replace(stripeTestBody, `"livemode":false`, `"livemode":null`, 1), false, true},
		{"invalid livemode", strings.Replace(stripeTestBody, `"livemode":false`, `"livemode":"false"`, 1), false, true},
		{"null created", strings.Replace(stripeTestBody, `"created":1700000000`, `"created":null`, 1), false, true},
		{"negative created", strings.Replace(stripeTestBody, `"created":1700000000`, `"created":-1`, 1), false, true},
		{"fractional created", strings.Replace(stripeTestBody, `"created":1700000000`, `"created":1.5`, 1), false, true},
		{"nullable account", strings.Replace(stripeTestBody, `"account":"acct_1"`, `"account":null`, 1), false, false},
		{"unsupported version", strings.Replace(stripeTestBody, StripeSnapshotAPIVersion, "2020-01-01", 1), false, true},
		{"missing version", strings.Replace(stripeTestBody, `"api_version":"2026-10-28.endive",`, "", 1), false, true},
		{"malformed JSON", stripeTestBody + "{", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snapshot, err := VerifyStripeSnapshot([]byte(tt.body), stripeTestSignature(tt.body, now.Unix()), stripeTestSecret, now)
			if (err != nil) != tt.reject {
				t.Fatalf("rejected = %v, want %v", err != nil, tt.reject)
			}
			if err == nil && snapshot.RequiresReview != tt.review {
				t.Fatalf("review = %v, want %v", snapshot.RequiresReview, tt.review)
			}
		})
	}
}

func TestVerifyStripeSnapshotApprovedEvents(t *testing.T) {
	now := time.Unix(1700000100, 0)
	for _, tt := range []struct {
		event, object string
		review        bool
	}{
		{"payment_intent.succeeded", "payment_intent", false},
		{"refund.created", "refund", false},
		{"refund.updated", "refund", false},
		{"refund.failed", "refund", false},
		{"charge.dispute.created", "dispute", true},
		{"charge.dispute.closed", "dispute", true},
	} {
		t.Run(tt.event, func(t *testing.T) {
			body := strings.Replace(stripeTestBody, "refund.updated", tt.event, 1)
			body = strings.Replace(body, `"object":"refund"`, `"object":"`+tt.object+`"`, 1)
			snapshot, err := VerifyStripeSnapshot([]byte(body), stripeTestSignature(body, now.Unix()), stripeTestSecret, now)
			if err != nil || snapshot.EventType != tt.event || snapshot.ObjectType != tt.object || snapshot.RequiresReview != tt.review {
				t.Fatalf("snapshot = %+v, error = %v", snapshot, err)
			}
		})
	}
}
