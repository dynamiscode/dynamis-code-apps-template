package workspaceemail

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const (
	ResendWebhookOutcomeAccepted  = "accepted"
	ResendWebhookOutcomeDelivered = "delivered"
	ResendWebhookOutcomeFailed    = "failed"
	ResendWebhookOutcomeUnknown   = "unknown"

	resendWebhookMaxBodyBytes  = 1 << 20
	resendWebhookTolerance     = 5 * time.Minute
	resendWebhookSecretPrefix  = "whsec_"
	resendWebhookTokenLength   = 43
	resendWebhookMaxEventType  = 100
	resendWebhookMaxMessageID  = 256
	resendWebhookMaxEventID    = 256
	resendWebhookMaxSignature  = 4096
	resendWebhookMaxSecretSize = 512
)

var ErrResendWebhookInvalid = errors.New("invalid Resend webhook request")

// ResendWebhookEvent is a verified provider event reduced to routing and
// outcome fields. It never carries message content, addresses, or credentials.
type ResendWebhookEvent struct {
	WorkspaceID       identity.WorkspaceID
	ProviderEventID   string
	EventType         string
	ProviderMessageID string
	Outcome           string
	OccurredAt        time.Time
}

// ResendWebhookSink applies a verified event to feature-owned records inside
// the same transaction as the deduplication receipt.
type ResendWebhookSink func(ctx context.Context, tx *sql.Tx, event ResendWebhookEvent) error

// SetResendWebhookSink registers the feature hook that maps verified events to
// dispatch evidence. Without a sink, verified events are still deduplicated.
func (s *Service) SetResendWebhookSink(sink ResendWebhookSink) { s.resendWebhookSink = sink }

// SetPublicURL sets the origin used to build the workspace webhook URL.
func (s *Service) SetPublicURL(publicURL string) { s.publicURL = publicURL }

func (s *Service) resendWebhookURL(token string) string {
	if token == "" {
		return ""
	}
	path := "/webhooks/resend/" + token
	if s.publicURL == "" {
		return path
	}
	return strings.TrimRight(s.publicURL, "/") + path
}

// ValidResendWebhookSecret reports whether value is a Svix-style Resend
// webhook signing secret.
func ValidResendWebhookSecret(value string) bool {
	_, err := resendWebhookKey(value)
	return err == nil
}

func resendWebhookKey(secret string) ([]byte, error) {
	if len(secret) > resendWebhookMaxSecretSize || strings.ContainsAny(secret, " \t\r\n") || !strings.HasPrefix(secret, resendWebhookSecretPrefix) {
		return nil, ErrResendWebhookInvalid
	}
	raw := strings.TrimPrefix(secret, resendWebhookSecretPrefix)
	if raw == "" {
		return nil, ErrResendWebhookInvalid
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		key, err = base64.RawStdEncoding.DecodeString(raw)
	}
	if err != nil || len(key) < 16 || len(key) > 256 {
		return nil, ErrResendWebhookInvalid
	}
	return key, nil
}

func generateResendWebhookToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func validResendWebhookToken(token string) bool {
	if len(token) != resendWebhookTokenLength {
		return false
	}
	for index := range len(token) {
		value := token[index]
		if !((value >= 'A' && value <= 'Z') || (value >= 'a' && value <= 'z') || (value >= '0' && value <= '9') || value == '-' || value == '_') {
			return false
		}
	}
	return true
}

func (s *Service) resolveResendWebhook(input SaveInput, existing stored, found bool) (string, string, int, error) {
	if input.Provider != ProviderResend {
		return "", "", 0, nil
	}
	token := ""
	if found && existing.Provider == ProviderResend && existing.webhookEndpointToken != "" {
		token = existing.webhookEndpointToken
	} else {
		generated, err := generateResendWebhookToken()
		if err != nil {
			return "", "", 0, err
		}
		token = generated
	}
	if input.ResendWebhookSecret != "" {
		if !s.secrets.Configured() {
			return "", "", 0, ErrSecretKey
		}
		ciphertext, version, err := s.secrets.Seal(input.ResendWebhookSecret)
		if err != nil {
			return "", "", 0, ErrSecretKey
		}
		return token, ciphertext, version, nil
	}
	if found && existing.Provider == ProviderResend {
		return token, existing.webhookCiphertext, existing.webhookKeyVersion, nil
	}
	return token, "", 0, nil
}

type resendWebhookPayload struct {
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`
	Data      struct {
		EmailID string `json:"email_id"`
	} `json:"data"`
}

func verifyResendWebhook(body []byte, svixID, svixTimestamp, svixSignature, secret string, now time.Time) (resendWebhookPayload, error) {
	invalid := ErrResendWebhookInvalid
	if len(body) == 0 || len(body) > resendWebhookMaxBodyBytes || svixID == "" || len(svixID) > resendWebhookMaxEventID ||
		svixTimestamp == "" || len(svixTimestamp) > 20 || svixSignature == "" || len(svixSignature) > resendWebhookMaxSignature {
		return resendWebhookPayload{}, invalid
	}
	key, err := resendWebhookKey(secret)
	if err != nil {
		return resendWebhookPayload{}, invalid
	}
	seconds, err := strconv.ParseInt(svixTimestamp, 10, 64)
	if err != nil || seconds < 0 {
		return resendWebhookPayload{}, invalid
	}
	signedAt := time.Unix(seconds, 0)
	if signedAt.Before(now.Add(-resendWebhookTolerance)) || signedAt.After(now.Add(resendWebhookTolerance)) {
		return resendWebhookPayload{}, invalid
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(svixID))
	mac.Write([]byte("."))
	mac.Write([]byte(svixTimestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := mac.Sum(nil)
	matched := false
	for _, part := range strings.Fields(svixSignature) {
		version, encoded, ok := strings.Cut(part, ",")
		if !ok || version != "v1" {
			continue
		}
		candidate, decodeErr := base64.StdEncoding.DecodeString(encoded)
		if decodeErr == nil && hmac.Equal(candidate, expected) {
			matched = true
		}
	}
	if !matched {
		return resendWebhookPayload{}, invalid
	}
	var payload resendWebhookPayload
	if json.Unmarshal(body, &payload) != nil {
		return resendWebhookPayload{}, invalid
	}
	if !validResendEventType(payload.Type) || payload.Data.EmailID == "" || len(payload.Data.EmailID) > resendWebhookMaxMessageID {
		return resendWebhookPayload{}, invalid
	}
	return payload, nil
}

func validResendEventType(value string) bool {
	if value == "" || len(value) > resendWebhookMaxEventType {
		return false
	}
	for index := range len(value) {
		character := value[index]
		if !((character >= 'a' && character <= 'z') || (character >= '0' && character <= '9') || character == '.' || character == '_' || character == '-') {
			return false
		}
	}
	return true
}

func mapResendWebhookOutcome(eventType string) string {
	switch eventType {
	case "email.sent":
		return ResendWebhookOutcomeAccepted
	case "email.delivered":
		return ResendWebhookOutcomeDelivered
	case "email.bounced", "email.failed":
		return ResendWebhookOutcomeFailed
	default:
		return ResendWebhookOutcomeUnknown
	}
}

// IngestResendWebhook verifies the Svix signature over the exact raw body,
// deduplicates the provider event per workspace, and invokes the configured
// dispatch sink in the same transaction. Payload content is never stored or logged.
func (s *Service) IngestResendWebhook(ctx context.Context, endpointToken, svixID, svixTimestamp, svixSignature string, body []byte) error {
	if !validResendWebhookToken(endpointToken) || len(body) == 0 || len(body) > resendWebhookMaxBodyBytes {
		return ErrResendWebhookInvalid
	}
	var workspaceID identity.WorkspaceID
	var provider, ciphertext string
	var keyVersion int
	err := s.queryRow(ctx, s.db, `
		SELECT workspace_id, provider, encrypted_resend_webhook_secret, resend_webhook_secret_key_version
		FROM workspace_email_settings WHERE resend_webhook_endpoint_token = ?
	`, endpointToken).Scan(&workspaceID, &provider, &ciphertext, &keyVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrResendWebhookInvalid
	}
	if err != nil {
		return err
	}
	if provider != ProviderResend || ciphertext == "" {
		return ErrResendWebhookInvalid
	}
	secret, err := s.secrets.Open(keyVersion, ciphertext)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	payload, err := verifyResendWebhook(body, svixID, svixTimestamp, svixSignature, secret, now)
	if err != nil {
		return err
	}
	event := ResendWebhookEvent{
		WorkspaceID: workspaceID, ProviderEventID: svixID, EventType: payload.Type,
		ProviderMessageID: payload.Data.EmailID, Outcome: mapResendWebhookOutcome(payload.Type), OccurredAt: now,
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := s.exec(ctx, tx, `
		INSERT INTO workspace_email_webhook_events (
			workspace_id, provider, provider_event_id, event_type, provider_message_id, outcome, received_at
		) VALUES (?, 'resend', ?, ?, ?, ?, ?)
		ON CONFLICT (workspace_id, provider_event_id) DO NOTHING
	`, event.WorkspaceID, event.ProviderEventID, event.EventType, event.ProviderMessageID, event.Outcome, stamp(event.OccurredAt))
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err != nil {
		return err
	} else if rows == 0 {
		return tx.Commit()
	}
	if s.resendWebhookSink != nil {
		if err := s.resendWebhookSink(ctx, tx, event); err != nil {
			return err
		}
	}
	return tx.Commit()
}
