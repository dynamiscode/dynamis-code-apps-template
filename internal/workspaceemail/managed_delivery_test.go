package workspaceemail

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedConnectionDeliveryKeepsSnapshotUntilReapplied(t *testing.T) {
	ctx := context.Background()
	var delivered []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/domains":
			_, _ = io.WriteString(w, `{"object":"list","data":[{"name":"example.com","status":"verified"}]}`)
		case "/emails":
			delivered = append(delivered, r.Header.Get("Authorization"))
			if r.Header.Get("Authorization") == "Bearer old-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"id":"email_1"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	fallback := &recordingSender{}
	service, db, manager, _ := testService(t, fallback)
	service.resendBase = server.URL
	var target identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, manager.WorkspaceID, now, `{"connections":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, resendInput("old-key"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err := service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	oldSender, err := service.SenderFor(ctx, target.String())
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Save(ctx, manager, manager.WorkspaceID, resendInput("new-key"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.SendFor(ctx, target.String(), "recipient@example.com", "subject", "body"); err == nil {
		t.Fatal("revoked snapshot should fail delivery")
	}
	if len(fallback.sent) != 0 || len(delivered) != 1 || delivered[0] != "Bearer old-key" {
		t.Fatal("failed snapshot silently fell back or changed credentials")
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.DeliveryFailed {
		t.Fatal("manager did not see the sanitized delivery failure")
	}
	if err := service.ApplyManaged(ctx, manager, target, preview.ReviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if preview.DeliveryFailed {
		t.Fatal("replacement snapshot inherited the old delivery failure")
	}
	if err := service.SendFor(ctx, target.String(), "recipient@example.com", "subject", "body"); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 2 || delivered[1] != "Bearer new-key" || len(fallback.sent) != 0 {
		t.Fatal("reapplication did not update the active snapshot")
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if preview.DeliveryFailed {
		t.Fatal("successful delivery did not clear the failure")
	}
	if err := oldSender.Send(ctx, "recipient@example.com", "subject", "body"); err == nil {
		t.Fatal("old sender unexpectedly succeeded")
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if preview.DeliveryFailed {
		t.Fatal("old snapshot changed the new snapshot's delivery status")
	}
	if _, err := db.Exec(`UPDATE managed_email_connections SET secret_key_version = 999 WHERE workspace_id = ?`, target); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SenderFor(ctx, target.String()); err == nil {
		t.Fatal("unreadable snapshot unexpectedly resolved")
	}
	preview, err = service.Managed(ctx, manager, target)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.DeliveryFailed {
		t.Fatal("unreadable snapshot did not report a delivery failure")
	}
}
