package uiapi

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestServiceCredentialRequiredAndResponsesArePrivate(t *testing.T) {
	handler := New(nil, "service-secret", "https://app.example")
	request := httptest.NewRequest(http.MethodGet, prefix+"/session", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if response.Header().Get("X-Request-ID") == "" {
		t.Fatal("response has no request ID")
	}
}

func TestMutationRequiresExactOrigin(t *testing.T) {
	handler := New(nil, "service-secret", "https://app.example")
	request := httptest.NewRequest(http.MethodPatch, prefix+"/account/locale", nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example.attacker.test")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestLocaleMutationRequiresLiveSessionAndCSRF(t *testing.T) {
	service, db := testIdentity(t)
	owner, err := service.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")

	request := httptest.NewRequest(http.MethodPatch, prefix+"/account/locale", strings.NewReader(`{"locale":"es"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("X-CSRF-Token", session.CSRFSecret)
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("valid mutation status = %d, want 204", response.Code)
	}
	if locale, err := service.GetUserLocale(context.Background(), owner.UserID); err != nil || locale != "es" {
		t.Fatalf("stored locale = %q, %v; want es", locale, err)
	}

	request = httptest.NewRequest(http.MethodPatch, prefix+"/account/locale", strings.NewReader(`{"locale":"en"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", response.Code)
	}

	request = httptest.NewRequest(http.MethodPatch, prefix+"/account/locale", strings.NewReader(`{"locale":"en"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("X-CSRF-Token", "invalid")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF status = %d, want 403", response.Code)
	}
	if locale, _ := service.GetUserLocale(context.Background(), owner.UserID); locale != "es" {
		t.Fatalf("locale after rejected CSRF = %q, want unchanged es", locale)
	}
	if _, err := db.ExecContext(context.Background(), "UPDATE sessions SET expires_at = ? WHERE id = ?", time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339Nano), session.ID); err != nil {
		t.Fatal(err)
	}
	request = httptest.NewRequest(http.MethodGet, prefix+"/session", nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expired session status = %d, want 401", response.Code)
	}

	revoked, err := service.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.RevokeSession(context.Background(), owner.UserID, revoked.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	request = httptest.NewRequest(http.MethodGet, prefix+"/session", nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: revoked.Secret})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session status = %d, want 401", response.Code)
	}
}

func TestShellContextReturnsProfileWorkspacesPermissionsAndCurrent(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")
	get := func(target string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, prefix+target, nil)
		request.Header.Set("Authorization", "Bearer service-secret")
		request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	response := get("/shell-context")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{`"email":"owner@example.com"`, `"name":"Alpha"`, `"role":"owner"`, `"workspace:read"`, `"workspace:delete"`, `"currentWorkspaceId":`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %s: %s", want, body)
		}
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if response := get("/shell-context?workspaceId=999999"); response.Code != http.StatusForbidden {
		t.Fatalf("non-member workspace status = %d, want 403: %s", response.Code, response.Body.String())
	}
	request := httptest.NewRequest(http.MethodGet, prefix+"/shell-context", nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
}

func testIdentity(t *testing.T) (*identity.Service, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "uiapi.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	return service, db
}
