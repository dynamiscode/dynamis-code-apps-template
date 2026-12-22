package clients

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func webhookTestSecret() string {
	return "whsec_" + base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
}

func webhookTestSignature(secret, eventID, timestamp string, body []byte) string {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		panic(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(eventID + "." + timestamp + "."))
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func webhookTestBody(eventType, emailID string) []byte {
	return []byte(fmt.Sprintf(`{"type":%q,"data":{"email_id":%q}}`, eventType, emailID))
}

func insertResendWebhookSettings(t *testing.T, f fixture, token, secret string, keys interface {
	Seal(string) (string, int, error)
}) {
	t.Helper()
	ciphertext, version, err := keys.Seal(secret)
	if err != nil {
		t.Fatal(err)
	}
	now := formatTime(time.Now().UTC())
	if _, err := f.service.exec(f.ctx, f.db, `INSERT INTO workspace_email_settings (
		workspace_id, provider, sender_address, sender_name, host, port, username,
		encrypted_password, secret_key_version, sender_domain_status,
		resend_webhook_endpoint_token, encrypted_resend_webhook_secret, resend_webhook_secret_key_version,
		created_at, updated_at
	) VALUES (?, 'resend', 'mailer@example.com', '', '', 0, '', '', 0, '', ?, ?, ?, ?, ?)`,
		f.workspaceID, token, ciphertext, version, now, now); err != nil {
		t.Fatal(err)
	}
}

func sendResendWebhook(t *testing.T, service *workspaceemail.Service, token, eventID, eventType, emailID string, now time.Time) {
	t.Helper()
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := webhookTestBody(eventType, emailID)
	signature := webhookTestSignature(webhookTestSecret(), eventID, timestamp, body)
	if err := service.IngestResendWebhook(context.Background(), token, eventID, timestamp, signature, body); err != nil {
		t.Fatalf("IngestResendWebhook(%s) error = %v", eventType, err)
	}
}

func TestResendWebhookDispatchOutcomesSQLite(t *testing.T) {
	exerciseResendWebhookDispatchOutcomes(t, newFixture(t))
}

func TestResendWebhookDispatchOutcomesPostgres(t *testing.T) {
	exerciseResendWebhookDispatchOutcomes(t, newPostgresFixture(t))
}

func exerciseResendWebhookDispatchOutcomes(t *testing.T, f fixture) {
	ctx := context.Background()
	provider := newDispatchProvider()
	configureTestDispatch(f, provider, nil)
	registerTestDispatchTemplates(t, f.service)
	client := verifiedClient(t, f, "webhook-recipient@example.com", "operational")
	deliver := func(requestKey string) EmailDispatch {
		dispatch, err := f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", requestKey, "hello"))
		if err != nil || dispatch.Status != EmailDispatchStatusAccepted || dispatch.ProviderMessageID == "" {
			t.Fatalf("dispatch %s = %+v, %v", requestKey, dispatch, err)
		}
		return dispatch
	}
	deliveredDispatch := deliver("webhook-delivered")
	failedDispatch := deliver("webhook-failed")
	unknownDispatch := deliver("webhook-unknown")
	acceptedDispatch := deliver("webhook-accepted")
	stableDispatch := deliver("webhook-stable")

	keys := testDispatchKeyring()
	token := strings.Repeat("a", 43)
	insertResendWebhookSettings(t, f, token, webhookTestSecret(), keys)
	emailService := workspaceemail.NewService(f.db, f.service.driver, f.auth, keys, nil, slog.Default())
	emailService.SetPublicURL("https://app.example")
	emailService.SetResendWebhookSink(f.service.RecordResendWebhookEvent)
	now := time.Now().UTC()

	// Delivered evidence upgrades accepted to delivered.
	sendResendWebhook(t, emailService, token, "evt-delivered", "email.delivered", deliveredDispatch.ProviderMessageID, now)
	// Failed evidence moves accepted to failed without claiming delivery.
	sendResendWebhook(t, emailService, token, "evt-failed", "email.bounced", failedDispatch.ProviderMessageID, now)
	// Unknown provider signal records evidence without rewriting accepted state.
	sendResendWebhook(t, emailService, token, "evt-unknown", "email.delivery_delayed", unknownDispatch.ProviderMessageID, now)
	// Verified acceptance resolves an unknown attempt to accepted.
	if _, err := f.service.exec(ctx, f.db, `UPDATE client_email_dispatches SET status = 'unknown', last_error = 'provider-outcome-unknown' WHERE workspace_id = ? AND provider_message_id = ?`, f.workspaceID, acceptedDispatch.ProviderMessageID); err != nil {
		t.Fatal(err)
	}
	sendResendWebhook(t, emailService, token, "evt-accepted", "email.sent", acceptedDispatch.ProviderMessageID, now)
	// A late accepted event never downgrades a delivered dispatch.
	sendResendWebhook(t, emailService, token, "evt-delivered-stable", "email.delivered", stableDispatch.ProviderMessageID, now)
	sendResendWebhook(t, emailService, token, "evt-accepted-stable", "email.sent", stableDispatch.ProviderMessageID, now)
	// Replaying the same provider event id is a no-op.
	sendResendWebhook(t, emailService, token, "evt-delivered", "email.delivered", deliveredDispatch.ProviderMessageID, now)

	statusOf := func(fx fixture, dispatch EmailDispatch) (string, string) {
		var status, lastError string
		if err := fx.service.queryRow(ctx, fx.db, `SELECT status, last_error FROM client_email_dispatches WHERE workspace_id = ? AND provider_message_id = ? ORDER BY id DESC LIMIT 1`, fx.workspaceID, dispatch.ProviderMessageID).Scan(&status, &lastError); err != nil {
			t.Fatal(err)
		}
		return status, lastError
	}
	for name, tc := range map[string]struct {
		dispatch EmailDispatch
		want     string
	}{
		"delivered": {deliveredDispatch, EmailDispatchStatusDelivered},
		"failed":    {failedDispatch, EmailDispatchStatusFailed},
		"unknown":   {unknownDispatch, EmailDispatchStatusAccepted},
		"accepted":  {acceptedDispatch, EmailDispatchStatusAccepted},
		"stable":    {stableDispatch, EmailDispatchStatusDelivered},
	} {
		got, lastError := statusOf(f, tc.dispatch)
		if got != tc.want {
			t.Fatalf("%s dispatch status = %q, want %q", name, got, tc.want)
		}
		if tc.dispatch.ProviderMessageID == acceptedDispatch.ProviderMessageID && lastError != "" {
			t.Fatalf("accepted outcome left last_error = %q", lastError)
		}
		if tc.dispatch.ProviderMessageID == failedDispatch.ProviderMessageID && lastError != "provider-failed" {
			t.Fatalf("failed outcome last_error = %q", lastError)
		}
	}
	var deliveredEvents, unknownEvents int
	if err := f.service.queryRow(ctx, f.db, `SELECT COUNT(*) FROM client_email_dispatch_events WHERE workspace_id = ? AND provider_event_id = 'evt-delivered'`, f.workspaceID).Scan(&deliveredEvents); err != nil || deliveredEvents != 1 {
		t.Fatalf("delivered event rows = %d, err = %v", deliveredEvents, err)
	}
	if err := f.service.queryRow(ctx, f.db, `SELECT COUNT(*) FROM client_email_dispatch_events e JOIN client_email_dispatches d ON d.id = e.dispatch_id AND d.workspace_id = e.workspace_id WHERE e.workspace_id = ? AND d.provider_message_id = ? AND e.status = 'unknown'`, f.workspaceID, unknownDispatch.ProviderMessageID).Scan(&unknownEvents); err != nil || unknownEvents != 1 {
		t.Fatalf("unknown outcome rows = %d, err = %v", unknownEvents, err)
	}
	var webhookEvents int
	if err := f.service.queryRow(ctx, f.db, `SELECT COUNT(*) FROM workspace_email_webhook_events WHERE workspace_id = ?`, f.workspaceID).Scan(&webhookEvents); err != nil || webhookEvents != 6 {
		t.Fatalf("webhook receipts = %d, err = %v", webhookEvents, err)
	}

	// Cross-workspace isolation: an event routed to workspace A must not touch workspace B's dispatch.
	other := newPostgresWorkspace(t, f)
	otherProvider := newDispatchProvider()
	configureTestDispatch(other, otherProvider, nil)
	registerTestDispatchTemplates(t, other.service)
	otherClient := verifiedClient(t, other, "other-workspace@example.com", "operational")
	otherDispatch, err := other.service.DeliverClientEmail(ctx, directDispatchRequest(other, otherClient.ID, EmailDispatchPurposeOperational, "client-message", "other-workspace", "hello"))
	if err != nil || otherDispatch.Status != EmailDispatchStatusAccepted {
		t.Fatalf("other workspace dispatch = %+v, %v", otherDispatch, err)
	}
	if _, err := other.service.exec(ctx, other.db, `UPDATE client_email_dispatches SET provider_message_id = 'msg-other-workspace' WHERE workspace_id = ? AND id = ?`, other.workspaceID, otherDispatch.ID); err != nil {
		t.Fatal(err)
	}
	otherDispatch.ProviderMessageID = "msg-other-workspace"
	otherToken := strings.Repeat("b", 43)
	insertResendWebhookSettings(t, other, otherToken, webhookTestSecret(), keys)
	sendResendWebhook(t, emailService, token, "evt-cross", "email.delivered", otherDispatch.ProviderMessageID, now)
	if got, _ := statusOf(other, otherDispatch); got != EmailDispatchStatusAccepted {
		t.Fatalf("cross-workspace event changed other dispatch to %q", got)
	}
	sendResendWebhook(t, emailService, otherToken, "evt-cross", "email.delivered", otherDispatch.ProviderMessageID, now)
	if got, _ := statusOf(other, otherDispatch); got != EmailDispatchStatusDelivered {
		t.Fatalf("workspace-owned endpoint did not deliver other dispatch: %q", got)
	}
}
