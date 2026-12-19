package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func TestWebhookListReportsCurrentAuthorityWithoutCredentialDetails(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	token, err := auth.CreateAPIToken(ctx, owner, "private credential", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	created, err := service.Create(ctx, owner, owner.WorkspaceID, CreateInput{Name: "delivery", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		items, err := service.List(ctx, owner, owner.WorkspaceID)
		if err != nil || len(items) != 1 {
			t.Fatalf("list = %v, %v", items, err)
		}
		if items[0].AuthorityStatus != want {
			t.Fatalf("authority status = %q, want %q", items[0].AuthorityStatus, want)
		}
		encoded, err := json.Marshal(items)
		if err != nil || strings.Contains(string(encoded), token.Secret) || strings.Contains(string(encoded), "private credential") || strings.Contains(string(encoded), token.ID.String()) {
			t.Fatalf("list disclosed credential: %s, %v", encoded, err)
		}
	}
	check("active")
	if err := auth.UpdateAPITokenScopes(ctx, owner, token.ID, []identity.Permission{"client_fields:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	check("forbidden")
	if _, err := db.Exec(`UPDATE api_tokens SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano), token.ID); err != nil {
		t.Fatal(err)
	}
	check("expired")
	if _, err := db.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339Nano), token.ID); err != nil {
		t.Fatal(err)
	}
	check("revoked")
	if _, err := db.Exec(`DELETE FROM webhook_authority WHERE webhook_id = ?`, created.ID); err != nil {
		t.Fatal(err)
	}
	check("missing")
}

func TestWebhookDeliveryRechecksTokenAndClientVisibility(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	token, err := auth.CreateAPIToken(ctx, owner, "delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, config.SQLite, auth, testKeyring(), jobs.NewQueue(db, config.SQLite, nil))
	webhook, err := s.Create(ctx, owner, owner.WorkspaceID, CreateInput{Name: "delivery", URL: "https://example.com/hook", Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Example', 1, ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, now, now).Scan(&client); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"data": map[string]any{"id": id.EncodeKey(id.TypeClient, client), "customValues": map[string]string{"field": "secret"}}})
	if err := auth.UpdateAPITokenScopes(ctx, owner, token.ID, []identity.Permission{"clients:read", "client_fields:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	filtered, err := s.authorizedPayload(ctx, owner.WorkspaceID, int64(webhook.ID), string(payload))
	if err != nil || strings.Contains(filtered, "secret") {
		t.Fatalf("filtered payload = %q, error = %v", filtered, err)
	}
	deleted, _ := json.Marshal(map[string]any{"type": "client.deleted", "data": map[string]any{"id": id.EncodeKey(id.TypeClient, client+1000)}})
	if _, err := s.authorizedPayload(ctx, owner.WorkspaceID, int64(webhook.ID), string(deleted)); err == nil {
		t.Fatal("unbound legacy deleted event was authorized")
	}
	if err := auth.UpdateAPITokenScopes(ctx, owner, token.ID, []identity.Permission{"client_fields:read"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.authorizedPayload(ctx, owner.WorkspaceID, int64(webhook.ID), string(payload)); err == nil {
		t.Fatal("narrowed token authorized delivery")
	}
	if err := auth.RevokeAPIToken(ctx, owner, token.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.authorizedPayload(ctx, owner.WorkspaceID, int64(webhook.ID), string(payload)); err == nil {
		t.Fatal("revoked token authorized delivery")
	}
}

func TestWebhookDeliveryAuditsAndStopsAfterRevocation(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	token, err := auth.CreateAPIToken(ctx, owner, "delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	queue := jobs.NewQueue(db, config.SQLite, nil)
	s := NewService(db, config.SQLite, auth, testKeyring(), queue)
	s.client = server.Client()
	webhook, err := s.Create(ctx, owner, owner.WorkspaceID, CreateInput{Name: "delivery", URL: server.URL, Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Example', 1, ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, now, now).Scan(&client); err != nil {
		t.Fatal(err)
	}
	publish := func() int64 {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(map[string]string{"id": id.EncodeKey(id.TypeClient, client)})
		if err := s.PublishInTx(ctx, tx, owner.WorkspaceID, "client.created", data, time.Now(), 0); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var delivery int64
		if err := db.QueryRow(`SELECT MAX(id) FROM webhook_deliveries WHERE webhook_id = ?`, webhook.ID).Scan(&delivery); err != nil {
			t.Fatal(err)
		}
		return delivery
	}
	if err := s.deliverOne(ctx, owner.WorkspaceID, publish(), 1); err != nil {
		t.Fatal(err)
	}
	pending := publish()
	readPayload, err := s.authorizeDeliveryRead(ctx, owner.WorkspaceID, int64(webhook.ID), pending)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.RevokeAPIToken(ctx, owner, token.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.authorizedPayload(ctx, owner.WorkspaceID, int64(webhook.ID), readPayload); err == nil {
		t.Fatal("revocation between read and send was ignored")
	}
	if _, err := db.Exec(`ALTER TABLE webhook_deliveries DROP COLUMN payload`); err != nil {
		t.Fatal(err)
	}
	var failure jobs.Failure
	if err := s.deliverOne(ctx, owner.WorkspaceID, pending, 1); !errors.As(err, &failure) || failure.Category != "authorization-unavailable" {
		t.Fatalf("revoked delivery error = %v, want jobs.Failure authorization-unavailable", err)
	}
	if calls != 1 {
		t.Fatalf("external calls = %d, want 1", calls)
	}
	for _, outcome := range []string{"success", "denied"} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'webhook.delivery' AND actor_user_id = ? AND outcome = ? AND metadata LIKE ?`, owner.UserID, outcome, "%"+token.ID.String()+"%").Scan(&count); err != nil || count != 1 {
			t.Fatalf("audit %s count = %d, error = %v", outcome, count, err)
		}
	}
}
