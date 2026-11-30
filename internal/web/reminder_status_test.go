package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestReminderAuthorityStatus(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	service := scheduling.NewService(db, auth)
	handler.EnableScheduling(service)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceUpdate)
	token, err := auth.CreateAPIToken(ctx, principal, "private credential", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/reminder-authority"
	check := func(want string) {
		t.Helper()
		page := request(handler.Routes(), http.MethodGet, path, nil, cookies, nil)
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), want) || strings.Contains(page.Body.String(), token.Secret) {
			t.Fatalf("status page: %d %s", page.Code, page.Body.String())
		}
	}
	check("Disabled. Choose a token to enable reminders.")
	if err := service.SetReminderAuthority(ctx, principal, workspace, owner.UserID, token.ID); err != nil {
		t.Fatal(err)
	}
	check("Enabled. A token is configured for reminders.")
	if _, err := db.Exec(`INSERT INTO background_jobs (workspace_id, kind, deduplication_key, payload, status, available_at, created_at, last_error) VALUES (?, 'booking-reminder', 1, '{"private":"hidden-recipient@example.com"}', 'failed', ?, ?, 'email-delivery')`, workspace, time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	check("Some reminder deliveries failed.")
	if _, err := db.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339Nano), token.ID); err != nil {
		t.Fatal(err)
	}
	check("The configured token is missing, revoked, expired")
	if _, err := db.Exec(`UPDATE api_tokens SET revoked_at = NULL, expires_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), token.ID); err != nil {
		t.Fatal(err)
	}
	check("The configured token is missing, revoked, expired")
	writer := writeOnlySession(t, auth, owner, identity.WorkspaceUpdate)
	cookies = []*http.Cookie{{Name: "session", Value: writer.Secret}, {Name: "csrf", Value: writer.CSRFSecret}, {Name: "locale", Value: "es"}}
	page := request(handler.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Desactivado.") || strings.Contains(page.Body.String(), "private credential") || strings.Contains(page.Body.String(), token.ID.String()) || strings.Contains(page.Body.String(), token.Secret) || strings.Contains(page.Body.String(), "hidden-recipient@example.com") || strings.Contains(page.Body.String(), "Fallaron algunas entregas") {
		t.Fatalf("write-only page: %d %s", page.Code, page.Body.String())
	}
}
