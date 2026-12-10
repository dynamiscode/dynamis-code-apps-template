package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

type fakeWebhookDeliveries struct {
	webhook    webhooks.Webhook
	deliveries []webhooks.Delivery
}

func (f fakeWebhookDeliveries) List(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) ([]webhooks.Webhook, error) {
	return []webhooks.Webhook{f.webhook}, nil
}

func (f fakeWebhookDeliveries) SecretKeyConfigured() bool { return true }
func (f fakeWebhookDeliveries) Create(context.Context, identity.Principal, identity.WorkspaceID, webhooks.CreateInput, identity.AuditContext) (webhooks.NewWebhook, error) {
	return webhooks.NewWebhook{}, nil
}
func (f fakeWebhookDeliveries) Delete(context.Context, identity.Principal, identity.WorkspaceID, webhooks.WebhookID, identity.AuditContext) error {
	return nil
}
func (f fakeWebhookDeliveries) RotateSecret(context.Context, identity.Principal, identity.WorkspaceID, webhooks.WebhookID, identity.AuditContext) (string, error) {
	return "", nil
}
func (f fakeWebhookDeliveries) ListDeliveries(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, id webhooks.WebhookID) ([]webhooks.Delivery, error) {
	if id != f.webhook.ID {
		return nil, webhooks.ErrNotFound
	}
	return f.deliveries, nil
}

type webhookDeliveriesFixture struct {
	handler http.Handler
	owner   identity.BootstrapResult
	secret  string
	denied  string
	webhook webhooks.Webhook
}

func newWebhookDeliveriesFixture(t *testing.T, deliveries []webhooks.Delivery) webhookDeliveriesFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	// A second account with no membership in the workspace.
	var otherID int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "outsider@example.com", "unused-hash", now).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	other := identity.UserID(otherID)
	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherSession, err := service.CreateSession(ctx, other, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	webhook := webhooks.Webhook{ID: 7, WorkspaceID: owner.WorkspaceID, Name: "Items hook"}
	return webhookDeliveriesFixture{
		handler: New(service, "service-secret", "https://app.example", WithWebhooks(fakeWebhookDeliveries{webhook: webhook, deliveries: deliveries})),
		owner:   owner, secret: ownerSession.Secret, denied: otherSession.Secret, webhook: webhook,
	}
}

func (f webhookDeliveriesFixture) request(path, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f webhookDeliveriesFixture) path(webhookID string) string {
	return fmt.Sprintf("/workspaces/%d/settings/webhooks/%s/deliveries", f.owner.WorkspaceID, webhookID)
}

func TestWebhookDeliveriesRedactsErrorsAndHidesPayload(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	delivered := created.Add(time.Minute)
	fixture := newWebhookDeliveriesFixture(t, []webhooks.Delivery{
		{ID: 11, WebhookID: 7, EventID: 3, EventType: "client.created", AttemptCount: 3, Status: webhooks.DeliveryFailed, LastStatusCode: 500, LastError: "network-error", CreatedAt: created},
		{ID: 12, WebhookID: 7, EventID: 3, EventType: "client.updated", AttemptCount: 5, Status: webhooks.DeliveryFailed, LastStatusCode: 502, LastError: strings.Repeat("hidden-internal-detail", 20), CreatedAt: created},
		{ID: 13, WebhookID: 7, EventID: 3, EventType: "client.deleted", AttemptCount: 2, Status: webhooks.DeliveryDelivered, CreatedAt: created, DeliveredAt: &delivered},
	})
	response := fixture.request(fixture.path(fixture.webhook.ID.String()), fixture.secret)
	if response.Code != http.StatusOK {
		t.Fatalf("deliveries = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, leaked := range []string{"hidden-internal-detail", "payload"} {
		if strings.Contains(body, leaked) {
			t.Fatalf("deliveries leaked %q: %s", leaked, body)
		}
	}
	for _, want := range []string{`"webhookName":"Items hook"`, `"eventType":"client.created"`, `"status":"failed"`, `"lastStatusCode":500`, `"lastErrorKey":"network-error"`, `"lastErrorKey":"unknown"`, `"attemptCount":2`, `"deliveredAt":"2026-12-01T10:01:00Z"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("deliveries missing %s: %s", want, body)
		}
	}
}

func TestWebhookDeliveriesDeniedMissingAndEmpty(t *testing.T) {
	fixture := newWebhookDeliveriesFixture(t, nil)
	if response := fixture.request(fixture.path(fixture.webhook.ID.String()), fixture.denied); response.Code != http.StatusForbidden {
		t.Fatalf("outsider deliveries = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path(fixture.webhook.ID.String()), ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out deliveries = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path("missing"), fixture.secret); response.Code != http.StatusNotFound {
		t.Fatalf("missing webhook deliveries = %d, body=%s", response.Code, response.Body.String())
	}
	response := fixture.request(fixture.path(fixture.webhook.ID.String()), fixture.secret)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"deliveries":[]`) {
		t.Fatalf("empty deliveries = %d, body=%s", response.Code, response.Body.String())
	}
	invalidWorkspace := "/workspaces/nope/settings/webhooks/" + fixture.webhook.ID.String() + "/deliveries"
	if response := fixture.request(invalidWorkspace, fixture.secret); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace deliveries = %d, body=%s", response.Code, response.Body.String())
	}
}
