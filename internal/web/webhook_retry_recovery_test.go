package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

func TestWebhookHistoryShowsDeliveryRecovery(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	ctx := context.Background()
	var attempts atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			http.Error(w, "private receiver detail", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()
	queue := jobs.NewQueue(db, config.SQLite, nil)
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	service := webhooks.NewService(db, config.SQLite, auth, keys, queue)
	if err := queue.Register(webhooks.JobKind, service.HandleJob); err != nil {
		t.Fatal(err)
	}
	handler.webhooks = service
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WebhooksRead)
	token, err := auth.CreateAPIToken(ctx, principal, "recovery authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.Create(ctx, principal, workspace, webhooks.CreateInput{Name: "recovery", URL: receiver.URL, Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var clientID int64
	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?) RETURNING id`, workspace, owner.UserID, "private recovery client", stamp, stamp).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]string{"id": id.EncodeKey(id.TypeClient, clientID), "displayName": "private recovery client"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := service.PublishInTx(ctx, tx, workspace, "client.created", payload, now, 0); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	cookies, _ := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/webhooks/" + created.ID.String() + "/deliveries"
	if count, err := service.DeliverPending(ctx, 1); err != nil || count != 1 {
		t.Fatalf("first delivery: processed %d, error %v", count, err)
	}
	failed := request(handler.Routes(), http.MethodGet, path, nil, cookies, nil)
	if failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), "Pending") || !strings.Contains(failed.Body.String(), "502") || !strings.Contains(failed.Body.String(), "The endpoint rejected delivery.") {
		t.Fatalf("failed delivery history status %d, body %s", failed.Code, failed.Body.String())
	}
	for _, secret := range []string{created.Secret, token.Secret, "private receiver detail", "private recovery client"} {
		if strings.Contains(failed.Body.String(), secret) {
			t.Fatal("failed delivery history exposed private data")
		}
	}
	if _, err := db.Exec(`UPDATE background_jobs SET available_at = ? WHERE kind = ?`, now.Add(-time.Second).Format(time.RFC3339Nano), webhooks.JobKind); err != nil {
		t.Fatal(err)
	}
	if count, err := service.DeliverPending(ctx, 1); err != nil || count != 1 {
		t.Fatalf("retry delivery: processed %d, error %v", count, err)
	}
	recovered := request(handler.Routes(), http.MethodGet, path, nil, cookies, nil)
	if recovered.Code != http.StatusOK || !strings.Contains(recovered.Body.String(), "Delivered") || !strings.Contains(recovered.Body.String(), ">204<") || strings.Contains(recovered.Body.String(), "The endpoint rejected delivery.") || attempts.Load() != 2 {
		t.Fatalf("recovered delivery history status %d, attempts %d, body %s", recovered.Code, attempts.Load(), recovered.Body.String())
	}
	deliveries, err := service.ListDeliveries(ctx, principal, workspace, created.ID)
	if err != nil || len(deliveries) != 1 || deliveries[0].Status != webhooks.DeliveryDelivered || deliveries[0].AttemptCount != 2 {
		t.Fatalf("recovered deliveries = %+v, error %v", deliveries, err)
	}
}
