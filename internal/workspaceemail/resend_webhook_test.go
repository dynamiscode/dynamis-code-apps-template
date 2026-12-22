package workspaceemail

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func testResendWebhookSecret() string {
	return "whsec_" + base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
}

func testResendWebhookSignature(secret, eventID, timestamp string, body []byte) string {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		panic(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(eventID + "." + timestamp + "."))
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func testResendWebhookBody(eventType, emailID string) []byte {
	return []byte(fmt.Sprintf(`{"type":%q,"created_at":"2026-12-21T00:00:00Z","data":{"email_id":%q}}`, eventType, emailID))
}

func saveResendWebhookSettings(t *testing.T, service *Service, owner identity.Principal, secret string) (string, string) {
	t.Helper()
	fake := &fakeResend{}
	server := httptest.NewServer(fake.handler("re_good"))
	t.Cleanup(server.Close)
	service.resendBase = server.URL
	service.SetPublicURL("https://app.example")
	input := resendInput("re_good")
	input.ResendWebhookSecret = secret
	if err := service.Save(context.Background(), owner, owner.WorkspaceID, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	settings, err := service.Get(context.Background(), owner, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.ResendWebhookSecretSet || !strings.HasPrefix(settings.ResendWebhookURL, "https://app.example/webhooks/resend/") {
		t.Fatalf("webhook settings = %+v", settings)
	}
	return strings.TrimPrefix(settings.ResendWebhookURL, "https://app.example/webhooks/resend/"), settings.ResendWebhookURL
}

func TestResendWebhookConfigurationIsEncryptedAndScoped(t *testing.T) {
	ctx := context.Background()
	service, db, owner, _ := testService(t, nil)
	secret := testResendWebhookSecret()
	token, _ := saveResendWebhookSettings(t, service, owner, secret)
	if !validResendWebhookToken(token) {
		t.Fatalf("webhook token = %q", token)
	}
	var ciphertext, storedToken string
	var version int
	if err := db.QueryRow(`SELECT encrypted_resend_webhook_secret, resend_webhook_secret_key_version, resend_webhook_endpoint_token FROM workspace_email_settings WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&ciphertext, &version, &storedToken); err != nil {
		t.Fatal(err)
	}
	if ciphertext == "" || strings.Contains(ciphertext, "whsec_") || strings.Contains(ciphertext, secret) || version != config.GeneralKeyVersion || storedToken != token {
		t.Fatalf("stored webhook config ciphertext leaked=%v version=%d tokenMatch=%v", strings.Contains(ciphertext, "whsec_"), version, storedToken == token)
	}
	settings, err := service.Get(ctx, owner, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(settings)
	if strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), "whsec_") {
		t.Fatalf("settings leaked webhook secret: %s", encoded)
	}
	var auditMetadata string
	if err := db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'workspace_email.updated' ORDER BY id DESC LIMIT 1`, owner.WorkspaceID).Scan(&auditMetadata); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(auditMetadata, "whsec_") || strings.Contains(auditMetadata, secret) {
		t.Fatalf("audit metadata leaked webhook secret: %s", auditMetadata)
	}

	blank := resendInput("")
	blank.ResendWebhookSecret = ""
	if err := service.Save(ctx, owner, owner.WorkspaceID, blank, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var afterBlank, afterToken string
	if err := db.QueryRow(`SELECT encrypted_resend_webhook_secret, resend_webhook_endpoint_token FROM workspace_email_settings WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&afterBlank, &afterToken); err != nil {
		t.Fatal(err)
	}
	if afterBlank != ciphertext || afterToken != token {
		t.Fatal("blank webhook secret did not preserve the stored secret and endpoint token")
	}

	replacement := resendInput("")
	replacement.ResendWebhookSecret = "whsec_" + base64.StdEncoding.EncodeToString([]byte("abcdefghijklmnopqrstuvwxyz123456"))
	if err := service.Save(ctx, owner, owner.WorkspaceID, replacement, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var rotated, rotatedToken string
	if err := db.QueryRow(`SELECT encrypted_resend_webhook_secret, resend_webhook_endpoint_token FROM workspace_email_settings WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&rotated, &rotatedToken); err != nil {
		t.Fatal(err)
	}
	if rotated == afterBlank || rotatedToken != token {
		t.Fatal("replacement webhook secret did not rotate the secret while keeping the endpoint token")
	}

	bad := resendInput("re_good")
	bad.ResendWebhookSecret = "not-a-signing-secret"
	if err := service.Save(ctx, owner, owner.WorkspaceID, bad, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid webhook secret save = %v, want ErrInvalidInput", err)
	}

	smtp := validInput("")
	smtp.Username = ""
	if err := service.Save(ctx, owner, owner.WorkspaceID, smtp, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	settings, err = service.Get(ctx, owner, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if settings.ResendWebhookSecretSet || settings.ResendWebhookURL != "" {
		t.Fatalf("provider change retained webhook config: %+v", settings)
	}
	var clearedToken, clearedSecret string
	if err := db.QueryRow(`SELECT resend_webhook_endpoint_token, encrypted_resend_webhook_secret FROM workspace_email_settings WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&clearedToken, &clearedSecret); err != nil {
		t.Fatal(err)
	}
	if clearedToken != "" || clearedSecret != "" {
		t.Fatal("provider change did not clear stored webhook configuration")
	}
}

func TestResendWebhookVerificationReplayAndUnknownOutcome(t *testing.T) {
	ctx := context.Background()
	service, db, owner, _ := testService(t, nil)
	secret := testResendWebhookSecret()
	token, _ := saveResendWebhookSettings(t, service, owner, secret)
	var events []ResendWebhookEvent
	service.SetResendWebhookSink(func(_ context.Context, _ *sql.Tx, event ResendWebhookEvent) error {
		events = append(events, event)
		return nil
	})
	now := time.Now().UTC()
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := testResendWebhookBody("email.delivered", "email_1")
	signature := testResendWebhookSignature(secret, "evt_1", timestamp, body)
	if err := service.IngestResendWebhook(ctx, token, "evt_1", timestamp, signature, body); err != nil {
		t.Fatalf("valid webhook error = %v", err)
	}
	if len(events) != 1 || events[0].Outcome != ResendWebhookOutcomeDelivered || events[0].ProviderMessageID != "email_1" || events[0].WorkspaceID != owner.WorkspaceID {
		t.Fatalf("events = %+v", events)
	}
	if err := service.IngestResendWebhook(ctx, token, "evt_1", timestamp, signature, body); err != nil {
		t.Fatalf("replay error = %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("replay invoked sink again: %+v", events)
	}
	var receipts int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_email_webhook_events WHERE workspace_id = ? AND provider_event_id = 'evt_1'`, owner.WorkspaceID).Scan(&receipts); err != nil || receipts != 1 {
		t.Fatalf("receipts = %d, err = %v", receipts, err)
	}

	unknownBody := testResendWebhookBody("email.delivery_delayed", "email_2")
	unknownSig := testResendWebhookSignature(secret, "evt_unknown", timestamp, unknownBody)
	if err := service.IngestResendWebhook(ctx, token, "evt_unknown", timestamp, unknownSig, unknownBody); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[1].Outcome != ResendWebhookOutcomeUnknown || events[1].ProviderMessageID != "email_2" {
		t.Fatalf("unknown outcome event = %+v", events)
	}
	for eventType, want := range map[string]string{
		"email.sent": ResendWebhookOutcomeAccepted, "email.delivered": ResendWebhookOutcomeDelivered,
		"email.bounced": ResendWebhookOutcomeFailed, "email.failed": ResendWebhookOutcomeFailed,
		"email.delivery_delayed": ResendWebhookOutcomeUnknown, "email.opened": ResendWebhookOutcomeUnknown,
		"email.unknown_event": ResendWebhookOutcomeUnknown,
	} {
		if got := mapResendWebhookOutcome(eventType); got != want {
			t.Fatalf("mapResendWebhookOutcome(%q) = %q, want %q", eventType, got, want)
		}
	}

	tampered := testResendWebhookBody("email.delivered", "email_tampered")
	oldTimestamp := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	futureTimestamp := strconv.FormatInt(now.Add(10*time.Minute).Unix(), 10)
	oldBody := testResendWebhookBody("email.delivered", "email_old")
	oldSignature := testResendWebhookSignature(secret, "evt_old", oldTimestamp, oldBody)
	futureBody := testResendWebhookBody("email.delivered", "email_future")
	futureSignature := testResendWebhookSignature(secret, "evt_future", futureTimestamp, futureBody)
	malformedBody := []byte(`{`)
	malformedSig := testResendWebhookSignature(secret, "evt_malformed", timestamp, malformedBody)
	missingEmailBody := []byte(`{"type":"email.delivered","data":{}}`)
	missingEmailSig := testResendWebhookSignature(secret, "evt_missing", timestamp, missingEmailBody)
	badTypeBody := []byte(`{"type":"Email Delivered","data":{"email_id":"email_bad"}}`)
	badTypeSig := testResendWebhookSignature(secret, "evt_bad_type", timestamp, badTypeBody)
	oversizedBody := bytes.Repeat([]byte("x"), resendWebhookMaxBodyBytes+1)
	cases := []struct {
		name, token, id, ts, signature string
		body                           []byte
	}{
		{"tampered body", token, "evt_1", timestamp, signature, tampered},
		{"wrong signature", token, "evt_2", timestamp, "v1,AAAA", body},
		{"wrong secret", token, "evt_3", timestamp, testResendWebhookSignature("whsec_"+base64.StdEncoding.EncodeToString([]byte("zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz")), "evt_3", timestamp, body), body},
		{"stale timestamp", token, "evt_old", oldTimestamp, oldSignature, oldBody},
		{"future timestamp", token, "evt_future", futureTimestamp, futureSignature, futureBody},
		{"missing event id", token, "", timestamp, signature, body},
		{"missing timestamp", token, "evt_4", "", signature, body},
		{"missing signature", token, "evt_5", timestamp, "", body},
		{"unknown endpoint", strings.Repeat("z", 43), "evt_6", timestamp, signature, body},
		{"malformed token", "short", "evt_7", timestamp, signature, body},
		{"malformed json", token, "evt_malformed", timestamp, malformedSig, malformedBody},
		{"missing email id", token, "evt_missing", timestamp, missingEmailSig, missingEmailBody},
		{"invalid event type", token, "evt_bad_type", timestamp, badTypeSig, badTypeBody},
		{"oversized body", token, "evt_large", timestamp, signature, oversizedBody},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := service.IngestResendWebhook(ctx, tc.token, tc.id, tc.ts, tc.signature, tc.body)
			if !errors.Is(err, ErrResendWebhookInvalid) {
				t.Fatalf("IngestResendWebhook() = %v, want ErrResendWebhookInvalid", err)
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "email_tampered") {
				t.Fatalf("error leaked webhook secret or payload: %v", err)
			}
		})
	}
	if len(events) != 2 {
		t.Fatalf("rejected requests invoked sink: %+v", events)
	}
}

func TestResendWebhookIngestPostgres(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "webhook-owner@example.com", Password: "long-enough-password", WorkspaceName: "Webhook"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	service := NewService(db, config.Postgres, auth, keys, nil, slog.Default())
	secret := testResendWebhookSecret()
	token, _ := saveResendWebhookSettings(t, service, actor, secret)
	var events int
	service.SetResendWebhookSink(func(context.Context, *sql.Tx, ResendWebhookEvent) error {
		events++
		return nil
	})
	now := time.Now().UTC()
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := testResendWebhookBody("email.delivered", "email_pg")
	signature := testResendWebhookSignature(secret, "evt_pg", timestamp, body)
	if err := service.IngestResendWebhook(ctx, token, "evt_pg", timestamp, signature, body); err != nil {
		t.Fatalf("valid webhook error = %v", err)
	}
	if err := service.IngestResendWebhook(ctx, token, "evt_pg", timestamp, signature, body); err != nil {
		t.Fatalf("replay error = %v", err)
	}
	if events != 1 {
		t.Fatalf("sink calls = %d, want 1", events)
	}
	var receipts int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM workspace_email_webhook_events WHERE workspace_id = $1 AND provider_event_id = 'evt_pg'`, actor.WorkspaceID).Scan(&receipts); err != nil || receipts != 1 {
		t.Fatalf("receipts = %d, err = %v", receipts, err)
	}
}
