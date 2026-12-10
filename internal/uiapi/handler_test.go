package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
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
	handler := New(nil, "service-secret", "https://app.example", "")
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
	handler := New(nil, "service-secret", "https://app.example", "")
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
	handler := New(service, "service-secret", "https://app.example", "")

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
	handler := New(service, "service-secret", "https://app.example", "")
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

func setupRequest(t *testing.T, handler http.Handler, method, csrfHeader, csrfCookie, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+"/setup", reader)
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrfHeader != "" {
		request.Header.Set("X-CSRF-Token", csrfHeader)
	}
	if csrfCookie != "" {
		request.AddCookie(&http.Cookie{Name: "setup_csrf", Value: csrfCookie})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeJSON(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", response.Body.String(), err)
	}
	return body
}

const validSetupBody = `{"email":"owner@example.com","password":"owner-long-password","passwordConfirmation":"owner-long-password","workspaceName":"Alpha","workspaceLocale":"en"}`

func TestSetupStatusAvailableWithCSRFToken(t *testing.T) {
	service, _ := testIdentity(t)
	handler := New(service, "service-secret", "https://app.example", "")
	response := setupRequest(t, handler, http.MethodGet, "", "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["available"] != true || body["setupTokenRequired"] != false {
		t.Fatalf("status body = %v, want available without token requirement", body)
	}
	if token, _ := body["csrfToken"].(string); token == "" {
		t.Fatalf("csrfToken empty in %v", body)
	}
}

func TestCreateFirstOwnerCompletesSetupAndSignsIn(t *testing.T) {
	service, _ := testIdentity(t)
	handler := New(service, "service-secret", "https://app.example", "")
	status := decodeJSON(t, setupRequest(t, handler, http.MethodGet, "", "", ""))
	csrf, _ := status["csrfToken"].(string)
	response := setupRequest(t, handler, http.MethodPost, csrf, csrf, validSetupBody)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	secret, _ := body["sessionSecret"].(string)
	csrfSecret, _ := body["csrfSecret"].(string)
	if secret == "" || csrfSecret == "" {
		t.Fatalf("session secrets missing in %v", body)
	}
	if _, err := service.AuthenticateSession(context.Background(), secret); err != nil {
		t.Fatalf("created session does not authenticate: %v", err)
	}
	// Second owner through the private API is blocked.
	response = setupRequest(t, handler, http.MethodPost, csrf, csrf, validSetupBody)
	if response.Code != http.StatusConflict {
		t.Fatalf("second create status = %d, want 409: %s", response.Code, response.Body.String())
	}
	if got := decodeJSON(t, response)["code"]; got != "setup-unavailable" {
		t.Fatalf("second create code = %v, want setup-unavailable", got)
	}
	status = decodeJSON(t, setupRequest(t, handler, http.MethodGet, "", "", ""))
	if status["available"] != false || status["csrfToken"] != "" {
		t.Fatalf("status after setup = %v, want unavailable without CSRF token", status)
	}
}

func TestCreateFirstOwnerRejectsInvalidInputAndBadGuards(t *testing.T) {
	service, _ := testIdentity(t)
	handler := New(service, "service-secret", "https://app.example", "required-token")
	status := decodeJSON(t, setupRequest(t, handler, http.MethodGet, "", "", ""))
	if status["setupTokenRequired"] != true {
		t.Fatalf("setupTokenRequired = %v, want true", status["setupTokenRequired"])
	}
	csrf, _ := status["csrfToken"].(string)

	// Missing CSRF header.
	if response := setupRequest(t, handler, http.MethodPost, "", csrf, validSetupBody); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403: %s", response.Code, response.Body.String())
	}
	// Mismatched CSRF cookie.
	if response := setupRequest(t, handler, http.MethodPost, csrf, "other-token", validSetupBody); response.Code != http.StatusForbidden {
		t.Fatalf("mismatched CSRF status = %d, want 403: %s", response.Code, response.Body.String())
	}
	// Wrong setup token (valid CSRF).
	wrongToken := `{"email":"owner@example.com","password":"owner-long-password","passwordConfirmation":"owner-long-password","workspaceName":"Alpha","setupToken":"nope"}`
	response := setupRequest(t, handler, http.MethodPost, csrf, csrf, wrongToken)
	if response.Code != http.StatusForbidden || decodeJSON(t, response)["code"] != "setup-token-invalid" {
		t.Fatalf("wrong setup token = %d %s, want 403 setup-token-invalid", response.Code, response.Body.String())
	}
	// Password mismatch (correct setup token).
	mismatch := `{"email":"owner@example.com","password":"owner-long-password","passwordConfirmation":"different-password","workspaceName":"Alpha","setupToken":"required-token"}`
	response = setupRequest(t, handler, http.MethodPost, csrf, csrf, mismatch)
	if response.Code != http.StatusUnprocessableEntity || decodeJSON(t, response)["code"] != "password-mismatch" {
		t.Fatalf("password mismatch = %d %s, want 422 password-mismatch", response.Code, response.Body.String())
	}
	// Invalid bootstrap input.
	invalid := `{"email":"not-an-email","password":"short","passwordConfirmation":"short","workspaceName":"Alpha","setupToken":"required-token"}`
	response = setupRequest(t, handler, http.MethodPost, csrf, csrf, invalid)
	if response.Code != http.StatusUnprocessableEntity || decodeJSON(t, response)["code"] != "invalid-bootstrap" {
		t.Fatalf("invalid bootstrap = %d %s, want 422 invalid-bootstrap", response.Code, response.Body.String())
	}
	// Valid request with the required token still succeeds.
	withToken := strings.Replace(validSetupBody, `"workspaceLocale":"en"`, `"workspaceLocale":"en","setupToken":"required-token"`, 1)
	if response := setupRequest(t, handler, http.MethodPost, csrf, csrf, withToken); response.Code != http.StatusCreated {
		t.Fatalf("valid create status = %d, want 201: %s", response.Code, response.Body.String())
	}
}
