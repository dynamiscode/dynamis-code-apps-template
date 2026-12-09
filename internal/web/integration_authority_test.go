package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestIntegrationAuthoritySettings(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	handler.EnableScheduling(scheduling.NewService(db, auth))
	handler.EnableIntake(intake.NewService(db, config.SQLite, auth))
	routes := handler.Routes()
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceUpdate)
	token, err := auth.CreateAPIToken(ctx, principal, "delivery token", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.CreateAPIToken(ctx, principal, "limited token", []identity.Permission{"bookings:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	for _, test := range []struct{ path, table string }{{"reminder-authority", "workspace_reminder_authority"}, {"intake-email-authority", "workspace_intake_email_authority"}} {
		t.Run(test.path, func(t *testing.T) {
			base := "/workspaces/" + workspace.String() + "/settings/" + test.path
			page := request(routes, http.MethodGet, base, nil, cookies, nil)
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), token.ID.String()) || strings.Contains(page.Body.String(), token.Secret) {
				t.Fatalf("settings page: %d %s", page.Code, page.Body.String())
			}
			blocked := request(routes, http.MethodPost, base, url.Values{"action": {"save"}, "token_id": {token.ID.String()}}, cookies, nil)
			if blocked.Code != http.StatusForbidden {
				t.Fatalf("missing CSRF: %d", blocked.Code)
			}
			saved := request(routes, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "token_id": {token.ID.String()}}, cookies, nil)
			if saved.Code != http.StatusSeeOther {
				t.Fatalf("save: %d %s", saved.Code, saved.Body.String())
			}
			var got identity.APITokenID
			if err := db.QueryRow("SELECT token_id FROM "+test.table+" WHERE workspace_id = ?", workspace).Scan(&got); err != nil || got != token.ID {
				t.Fatalf("saved token: %v %v", got, err)
			}
			rejected := request(routes, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "token_id": {limited.ID.String()}}, cookies, nil)
			if rejected.Code != http.StatusUnprocessableEntity {
				t.Fatalf("limited token: %d %s", rejected.Code, rejected.Body.String())
			}
			option := strings.SplitN(rejected.Body.String(), `value="`+limited.ID.String()+`"`, 2)
			if len(option) != 2 || !strings.Contains(strings.SplitN(option[1], ">", 2)[0], "selected") {
				t.Fatalf("rejected selection was lost: %s", rejected.Body.String())
			}
			if err := db.QueryRow("SELECT token_id FROM "+test.table+" WHERE workspace_id = ?", workspace).Scan(&got); err != nil || got != token.ID {
				t.Fatalf("rejected token changed authority: %v %v", got, err)
			}
			cleared := request(routes, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"clear"}}, cookies, nil)
			if cleared.Code != http.StatusSeeOther {
				t.Fatalf("clear: %d %s", cleared.Code, cleared.Body.String())
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM "+test.table+" WHERE workspace_id = ?", workspace).Scan(&count); err != nil || count != 0 {
				t.Fatalf("clear: %d %v", count, err)
			}
		})
	}
}

func TestWriteOnlyIntegrationAuthorityConcealsOtherTokens(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	handler.EnableScheduling(scheduling.NewService(db, auth))
	handler.EnableIntake(intake.NewService(db, config.SQLite, auth))
	routes := handler.Routes()
	ctx := context.Background()
	ownerPrincipal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceUpdate)
	ownerToken, err := auth.CreateAPIToken(ctx, ownerPrincipal, "private token", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session := writeOnlySession(t, auth, owner, identity.WorkspaceUpdate, "workspace_email:update", "bookings:read", "engagements:read", "clients:read")
	principal := mustPrincipal(t, auth, session.UserID, workspace, identity.WorkspaceUpdate)
	token, err := auth.CreateAPIToken(ctx, principal, "writer token", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}, {Name: "locale", Value: "es"}}
	for _, path := range []string{"reminder-authority", "intake-email-authority"} {
		base := "/workspaces/" + workspace.String() + "/settings/" + path
		page := request(routes, http.MethodGet, base, nil, cookies, nil)
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), token.ID.String()) || strings.Contains(page.Body.String(), ownerToken.ID.String()) || strings.Contains(page.Body.String(), ownerToken.Secret) || strings.Contains(page.Body.String(), "owner@example.com") || page.Header().Get("Content-Language") != "es" {
			t.Fatalf("%s write-only page: %d %s", path, page.Code, page.Body.String())
		}
		foreign := request(routes, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "token_id": {ownerToken.ID.String()}}, cookies, nil)
		if foreign.Code != http.StatusUnprocessableEntity || strings.Contains(foreign.Body.String(), ownerToken.ID.String()) {
			t.Fatalf("%s foreign token: %d %s", path, foreign.Code, foreign.Body.String())
		}
	}
}

func TestIntakeEmailRetrySettings(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	ctx := context.Background()
	queue := jobs.NewQueue(db, config.SQLite, nil)
	service := intake.NewService(db, config.SQLite, auth)
	service.ConfigureNotifications(queue, "http://localhost")
	handler.EnableIntake(service)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, "workspace_email:update")
	token, err := auth.CreateAPIToken(ctx, principal, "delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetIntakeEmailAuthority(ctx, principal, workspace, token.ID); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("ab", 32)
	if _, err := db.Exec(`INSERT INTO public_intake_links (workspace_id, token_hash, consent_text) VALUES (?, ?, 'consent')`, workspace, hash); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var client int64
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Private client', 1, ?, ?) RETURNING id`, workspace, now, now).Scan(&client); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := jobs.EnqueueIntakeEmailTx(ctx, queue, tx, workspace, client, hash, jobs.Email{Recipient: "owner@example.com", Subject: "private", Body: "private"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE background_jobs SET status = 'failed', last_error = 'email-authorization'`); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	routes := handler.Routes()
	base := "/workspaces/" + workspace.String() + "/settings/intake-email-authority"
	page := request(routes, http.MethodGet, base, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Some intake email deliveries failed.") || !strings.Contains(page.Body.String(), `value="retry"`) || strings.Contains(page.Body.String(), "Private client") || strings.Contains(page.Body.String(), hash) {
		t.Fatalf("failed delivery page: %d %s", page.Code, page.Body.String())
	}
	blocked := request(routes, http.MethodPost, base, url.Values{"action": {"retry"}}, cookies, nil)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("retry without CSRF: %d", blocked.Code)
	}
	unprivileged := writeOnlySession(t, auth, owner, "clients:read")
	unprivilegedCookies := []*http.Cookie{{Name: "session", Value: unprivileged.Secret}, {Name: "csrf", Value: unprivileged.CSRFSecret}}
	unauthorized := request(routes, http.MethodPost, base, url.Values{"action": {"retry"}, "csrf": {unprivileged.CSRFSecret}}, unprivilegedCookies, nil)
	if unauthorized.Code != http.StatusForbidden {
		t.Fatalf("retry without permission: %d", unauthorized.Code)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET scopes = 'bookings:read' WHERE id = ?`, token.ID); err != nil {
		t.Fatal(err)
	}
	denied := request(routes, http.MethodPost, base, url.Values{"action": {"retry"}, "csrf": {session.CSRFSecret}}, cookies, nil)
	if denied.Code != http.StatusUnprocessableEntity || !strings.Contains(denied.Body.String(), "Some deliveries could not be retried.") {
		t.Fatalf("retry without access: %d %s", denied.Code, denied.Body.String())
	}
	var failedStatus string
	if err := db.QueryRow(`SELECT status FROM background_jobs`).Scan(&failedStatus); err != nil || failedStatus != "failed" {
		t.Fatalf("denied retry changed job: %q %v", failedStatus, err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET scopes = 'clients:read' WHERE id = ?`, token.ID); err != nil {
		t.Fatal(err)
	}
	retried := request(routes, http.MethodPost, base, url.Values{"action": {"retry"}, "csrf": {session.CSRFSecret}}, cookies, nil)
	if retried.Code != http.StatusSeeOther {
		t.Fatalf("retry: %d %s", retried.Code, retried.Body.String())
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM background_jobs`).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("retried job: %q %v", status, err)
	}
	page = request(routes, http.MethodGet, base, nil, cookies, nil)
	if strings.Contains(page.Body.String(), `value="retry"`) {
		t.Fatalf("retry remained visible: %s", page.Body.String())
	}
}
