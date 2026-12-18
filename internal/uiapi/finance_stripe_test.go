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
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func TestStripeSettingsRESTAuthorizationAndValidation(t *testing.T) {
	auth, db := testIdentity(t)
	ctx := context.Background()
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-rest@example.com", Password: "long-enough-password", WorkspaceName: "Stripe"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1)
	handler := New(auth, "service-secret", "https://app.example", WithStripe(finance.NewStripeService(db, auth, &keys)))
	request := func(method, path, body, cookie, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer service-secret")
		if method != http.MethodGet {
			req.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	path := fmt.Sprintf("/workspaces/%d/stripe", owner.WorkspaceID)
	if got := request(http.MethodGet, path, "", "", ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", got.Code)
	}
	got := request(http.MethodGet, path, "", session.Secret, "")
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"reviews":[]`) || strings.Contains(got.Body.String(), "endpointToken") {
		t.Fatalf("settings status=%d body=%s", got.Code, got.Body.String())
	}
	if got = request(http.MethodGet, path+"?page=0", "", session.Secret, ""); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("page status=%d", got.Code)
	}
	body := `{"environment":"test","apiKey":"invalid-synthetic-secret","webhookSecret":"whsec_synthetic"}`
	if got = request(http.MethodPost, path, body, session.Secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status=%d", got.Code)
	}
	got = request(http.MethodPost, path, body, session.Secret, session.CSRFSecret)
	if got.Code != http.StatusUnprocessableEntity || strings.Contains(got.Body.String(), "invalid-synthetic-secret") {
		t.Fatalf("invalid key status=%d body=%s", got.Code, got.Body.String())
	}
}
