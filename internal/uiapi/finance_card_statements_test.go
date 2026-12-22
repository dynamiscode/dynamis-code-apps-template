package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestCardPaymentStatementAPIAuthorizationAndValidation(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-statement-api@example.com", Password: "long-enough-password", WorkspaceName: "Cards"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := finance.NewService(db, auth)
	handler := New(auth, "service-secret", "https://app.example", WithFinanceAccounts(service))
	base := fmt.Sprintf("%s/workspaces/%d/finance/cards/1", prefix, owner.WorkspaceID)
	send := func(path, body, secret, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		req.Header.Set("Origin", "https://app.example")
		req.Header.Set("X-CSRF-Token", csrf)
		if secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	for _, suffix := range []string{"/payments", "/payments/preview", "/statements", "/statements/preview"} {
		t.Run(suffix, func(t *testing.T) {
			path := base + suffix
			if rec := send(path, `{}`, "", ""); rec.Code != http.StatusUnauthorized {
				t.Fatalf("signed out: %d %s", rec.Code, rec.Body.String())
			}
			if rec := send(path, `{}`, session.Secret, ""); rec.Code != http.StatusForbidden {
				t.Fatalf("missing csrf: %d %s", rec.Code, rec.Body.String())
			}
			if rec := send(path, `{`, session.Secret, session.CSRFSecret); rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("malformed body: %d %s", rec.Code, rec.Body.String())
			}
			foreign := fmt.Sprintf("%s/workspaces/999999/finance/cards/1%s", prefix, suffix)
			if rec := send(foreign, `{}`, session.Secret, session.CSRFSecret); rec.Code != http.StatusForbidden {
				t.Fatalf("foreign workspace: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	for _, suffix := range []string{"/payments", "/payments/preview"} {
		if rec := send(base+suffix, `{"accountId":"not-an-account"}`, session.Secret, session.CSRFSecret); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid account: %d %s", rec.Code, rec.Body.String())
		}
	}
	for _, suffix := range []string{"/statements", "/statements/preview"} {
		if rec := send(base+suffix, `{"categoryId":"not-a-category"}`, session.Secret, session.CSRFSecret); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid category: %d %s", rec.Code, rec.Body.String())
		}
	}
}
