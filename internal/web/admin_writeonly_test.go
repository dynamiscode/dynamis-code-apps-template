package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

func writeOnlySession(t *testing.T, auth *identity.Service, owner identity.BootstrapResult, permissions ...identity.Permission) identity.NewSession {
	t.Helper()
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	role := fixtureWorkspaceRole(t, auth, principal, permissions...)
	invitation, err := auth.CreateInvitation(ctx, principal, "writer@example.com", identity.Member, time.Hour, identity.AuditContext{}, role)
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := auth.CreateInvitedLocalUser(ctx, fixtureInvitationProof(t, auth, invitation.Secret), "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestWriteOnlyWebhookPageAndConcealedTargets(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, service, workspace, owner, _ := webhookWebTest(t)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WebhooksRead)
	token, err := auth.CreateAPIToken(ctx, principal, "owner webhook", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.Create(ctx, principal, workspace, webhooks.CreateInput{Name: "private hook", URL: "https://private.example/hook", Events: []string{"client.created"}, TokenID: token.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateWorkspace(ctx, principal, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherPrincipal := mustPrincipal(t, auth, owner.UserID, other, identity.WebhooksRead)
	otherToken, err := auth.CreateAPIToken(ctx, otherPrincipal, "other webhook", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := service.Create(ctx, otherPrincipal, other, webhooks.CreateInput{Name: "foreign", URL: "https://other.example/hook", Events: []string{"client.created"}, TokenID: otherToken.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := db.QueryRow("SELECT secret_ciphertext FROM webhooks WHERE id = ?", created.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	session := writeOnlySession(t, auth, owner, "webhooks:create", "webhooks:delete", "webhooks:rotate", "clients:read")
	writerPrincipal := mustPrincipal(t, auth, session.UserID, workspace, "webhooks:create")
	writerToken, err := auth.CreateAPIToken(ctx, writerPrincipal, "writer webhook", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/webhooks"
	page := request(handler, http.MethodGet, base, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="webhook_id"`) || !strings.Contains(page.Body.String(), "replacement secret will not be shown") || strings.Contains(page.Body.String(), "private.example") || strings.Contains(page.Body.String(), created.ID.String()) {
		t.Fatalf("write-only webhook page = %d, %s", page.Code, page.Body.String())
	}
	if !strings.Contains(page.Body.String(), writerToken.ID.String()) || strings.Contains(page.Body.String(), token.ID.String()) || strings.Contains(page.Body.String(), writerToken.Secret) {
		t.Fatalf("write-only token selection exposed another token or a secret: %s", page.Body.String())
	}
	for _, action := range []string{"rotate", "delete"} {
		for _, target := range []string{created.ID.String(), "invalid-id", foreign.ID.String()} {
			nonce := ""
			if action == "rotate" {
				rotateStart := strings.Index(page.Body.String(), `id="rotate-webhook-id"`)
				rotateForm := page.Body.String()[:rotateStart]
				rotateForm = rotateForm[strings.LastIndex(rotateForm, "<form "):]
				nonce = webhookFormNonce(t, rotateForm, base)
			}
			response := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {action}, "webhook_id": {target}, "confirm_delete": {"yes"}, "confirm_rotate": {"yes"}, "form_nonce": {nonce}}, cookies, nil)
			if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
				t.Fatalf("%s target response = %d, %s", action, response.Code, response.Body.String())
			}
			if action == "rotate" {
				for _, replayTarget := range []string{target, "other-invalid-id"} {
					replay := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"rotate"}, "webhook_id": {replayTarget}, "confirm_rotate": {"yes"}, "form_nonce": {nonce}}, cookies, nil)
					if replay.Code != http.StatusConflict || strings.Contains(replay.Body.String(), "private.example") || strings.Contains(replay.Body.String(), created.ID.String()) {
						t.Fatalf("write-only rotate replay = %d", replay.Code)
					}
				}
			}
			page = request(handler, http.MethodGet, base, nil, cookies, nil)
		}
		if action == "rotate" {
			var after string
			if err := db.QueryRow("SELECT secret_ciphertext FROM webhooks WHERE id = ?", created.ID).Scan(&after); err != nil || after == before {
				t.Fatalf("rotation did not replace secret: %v", err)
			}
		}
	}
}

func TestWriteOnlyEmailPageConcealsConfiguration(t *testing.T) {
	handler, db, auth, _, workspace, owner := emailWebTest(t)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := db.Exec(`INSERT INTO workspace_email_settings (workspace_id, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, workspace, "private@example.com", "Private sender", "private.example", 587, "private-user", "sealed", 1, now, now)
	if err != nil {
		t.Fatal(err)
	}
	session := writeOnlySession(t, auth, owner, "workspace_email:update")
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/email"
	page := request(handler, http.MethodGet, base, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="email-password"`) || strings.Contains(page.Body.String(), "private.example") || strings.Contains(page.Body.String(), "private@example.com") {
		t.Fatalf("write-only email page = %d, %s", page.Code, page.Body.String())
	}
	response := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "sender_address": {"new@example.com"}, "host": {"smtp.example.com"}, "port": {"587"}, "username": {"new"}}, cookies, nil)
	if response.Code != http.StatusUnprocessableEntity || strings.Contains(response.Body.String(), "private.example") || strings.Contains(response.Body.String(), "private@example.com") {
		t.Fatalf("write-only email rejection = %d, %s", response.Code, response.Body.String())
	}
}
