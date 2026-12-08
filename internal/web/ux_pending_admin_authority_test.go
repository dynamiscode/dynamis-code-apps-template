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
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestAdminAuthorityRejectsRevokedSelection(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	handler.EnableScheduling(scheduling.NewService(db, auth))
	handler.EnableIntake(intake.NewService(db, config.SQLite, auth))
	routes := handler.Routes()
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceUpdate)
	token, err := auth.CreateAPIToken(ctx, principal, "revoked selection", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	expired, err := auth.CreateAPIToken(ctx, principal, "expired selection", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE api_tokens SET expires_at = ? WHERE id = ?", "2000-01-01T00:00:00Z", expired.ID); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	if err := auth.RevokeAPIToken(ctx, principal, token.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, table string }{
		{"reminder-authority", "workspace_reminder_authority"},
		{"intake-email-authority", "workspace_intake_email_authority"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			path := "/workspaces/" + workspace.String() + "/settings/" + tc.path
			response := request(routes, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "token_id": {token.ID.String()}}, cookies, nil)
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("revoked selection status = %d", response.Code)
			}
			if strings.Contains(response.Body.String(), token.Secret) {
				t.Fatal("response exposed token secret")
			}
			body := response.Body.String()
			if !strings.Contains(body, `value="" selected disabled`) || !strings.Contains(body, "revoked selection ("+token.ID.String()+")") {
				t.Fatalf("revoked selection was not retained as unavailable: %s", body)
			}
			expiredResponse := request(routes, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "token_id": {expired.ID.String()}}, cookies, nil)
			expiredBody := expiredResponse.Body.String()
			if expiredResponse.Code != http.StatusUnprocessableEntity || !strings.Contains(expiredBody, `value="" selected disabled`) || !strings.Contains(expiredBody, "expired selection ("+expired.ID.String()+")") || strings.Contains(expiredBody, expired.Secret) {
				t.Fatalf("expired selection: %d %s", expiredResponse.Code, expiredBody)
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM "+tc.table+" WHERE workspace_id = ?", workspace).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatal("revoked token became delivery authority")
			}
		})
	}
}

func TestAdminAuthorityPermissionsAndNativeForms(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	handler.EnableScheduling(scheduling.NewService(db, auth))
	handler.EnableIntake(intake.NewService(db, config.SQLite, auth))
	routes := handler.Routes()
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	unprivileged := writeOnlySession(t, auth, owner, "clients:read")
	deniedCookies := []*http.Cookie{{Name: "session", Value: unprivileged.Secret}, {Name: "csrf", Value: unprivileged.CSRFSecret}}
	for _, path := range []string{"reminder-authority", "intake-email-authority"} {
		t.Run(path, func(t *testing.T) {
			base := "/workspaces/" + workspace.String() + "/settings/" + path
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				response := request(routes, method, base, url.Values{"csrf": {unprivileged.CSRFSecret}, "action": {"clear"}}, deniedCookies, nil)
				if response.Code != http.StatusForbidden {
					t.Fatalf("%s without permission: %d", method, response.Code)
				}
			}
			page := request(routes, http.MethodGet, base, nil, cookies, nil)
			body := page.Body.String()
			if page.Code != http.StatusOK || !strings.Contains(body, `<form method="post" action="`+base+`"`) || !strings.Contains(body, `name="token_id" required`) || !strings.Contains(body, `value="clear"`) || strings.Contains(body, `value="save_other"`) {
				t.Fatalf("native authority forms: %d %s", page.Code, body)
			}
			forged := request(routes, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"save_other"}, "user_id": {owner.UserID.String()}, "token_id": {"1"}}, cookies, nil)
			if forged.Code != http.StatusBadRequest {
				t.Fatalf("forged save_other: %d", forged.Code)
			}
		})
	}
}

func TestAdminAuthoritySaveFailureRetainsSelection(t *testing.T) {
	_, db, auth, _, workspace, owner, handler := webhookWebTest(t)
	handler.EnableScheduling(scheduling.NewService(db, auth))
	handler.EnableIntake(intake.NewService(db, config.SQLite, auth))
	routes := handler.Routes()
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceUpdate)
	scopes := []identity.Permission{"bookings:read", "engagements:read", "clients:read"}
	first, err := auth.CreateAPIToken(ctx, principal, "original", scopes, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.CreateAPIToken(ctx, principal, "replacement", scopes, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	for _, tc := range []struct{ path, table string }{
		{"reminder-authority", "workspace_reminder_authority"},
		{"intake-email-authority", "workspace_intake_email_authority"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			base := "/workspaces/" + workspace.String() + "/settings/" + tc.path
			initial := request(routes, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "token_id": {first.ID.String()}}, cookies, nil)
			if initial.Code != http.StatusSeeOther {
				t.Fatalf("initial save: %d %s", initial.Code, initial.Body.String())
			}
			if _, err := db.Exec("CREATE TRIGGER reject_authority_update BEFORE UPDATE ON " + tc.table + " BEGIN SELECT RAISE(FAIL, 'save failed'); END"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _, _ = db.Exec("DROP TRIGGER reject_authority_update") })
			failed := request(routes, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "token_id": {second.ID.String()}}, cookies, nil)
			body := failed.Body.String()
			option := strings.SplitN(body, `value="`+second.ID.String()+`"`, 2)
			if failed.Code != http.StatusInternalServerError || !strings.Contains(body, "The request could not be completed.") || len(option) != 2 || !strings.Contains(strings.SplitN(option[1], ">", 2)[0], "selected") || strings.Contains(body, second.Secret) {
				t.Fatalf("failed save lost selection or exposed secret: %d %s", failed.Code, body)
			}
			var got identity.APITokenID
			if err := db.QueryRow("SELECT token_id FROM "+tc.table+" WHERE workspace_id = ?", workspace).Scan(&got); err != nil || got != first.ID {
				t.Fatalf("failed save changed authority: %v %v", got, err)
			}
		})
	}
}
