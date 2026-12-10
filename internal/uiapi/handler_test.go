package uiapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"fmt"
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

func signInRequest(t *testing.T, handler http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/sign-in", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// Sign-in is the browser's first private call: valid credentials must yield
// live session+CSRF secrets (BFF sets the __Host cookies), bad credentials a
// single generic error, and every unsafe returnTo must collapse to "/".
func TestSignInEstablishesSessionAndRejectsOpenRedirects(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")

	response := signInRequest(t, handler, `{"email":"owner@example.com","password":"owner-long-password","returnTo":"/workspaces/1"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("valid sign-in status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", got)
	}
	var signedIn struct {
		Outcome       string    `json:"outcome"`
		SessionSecret string    `json:"sessionSecret"`
		CSRFSecret    string    `json:"csrfSecret"`
		ExpiresAt     time.Time `json:"expiresAt"`
		ReturnTo      string    `json:"returnTo"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &signedIn); err != nil {
		t.Fatal(err)
	}
	if signedIn.Outcome != "signed_in" || signedIn.ReturnTo != "/workspaces/1" || signedIn.SessionSecret == "" || signedIn.CSRFSecret == "" || !signedIn.ExpiresAt.After(time.Now()) {
		t.Fatalf("signed-in result = %+v", signedIn)
	}
	session, err := service.AuthenticateSession(ctx, signedIn.SessionSecret)
	if err != nil || session.UserID != owner.UserID {
		t.Fatalf("issued secret authenticates as %v, %v; want owner", session.UserID, err)
	}
	if !service.VerifyCSRF(ctx, session.ID, signedIn.CSRFSecret) {
		t.Fatal("issued CSRF secret does not verify against issued session")
	}

	for _, target := range []string{"https://evil.example/phish", "//evil.example/phish", `/\\evil.example`, `\\evil.example`, "/login", "javascript:alert(1)", ""} {
		body, _ := json.Marshal(map[string]any{"email": "owner@example.com", "password": "owner-long-password", "returnTo": target})
		response := signInRequest(t, handler, string(body))
		var result struct {
			ReturnTo string `json:"returnTo"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.ReturnTo != "/" {
			t.Fatalf("returnTo %q: status=%d result=%+v body=%s, want safe \"/\"", target, response.Code, result, response.Body.String())
		}
	}
}

func TestSignInErrorsAreGenericAndOriginChecked(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
	if _, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")

	assertGeneric := func(label, body string) {
		response := signInRequest(t, handler, body)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status = %d, want 401: %s", label, response.Code, response.Body.String())
		}
		for _, want := range []string{`"code":"invalid-credentials"`, `The email or password is invalid.`} {
			if !strings.Contains(response.Body.String(), want) {
				t.Fatalf("%s: body missing %s: %s", label, want, response.Body.String())
			}
		}
		if strings.Contains(response.Body.String(), "sessionSecret") {
			t.Fatalf("%s: rejected sign-in leaked a session secret: %s", label, response.Body.String())
		}
	}
	assertGeneric("wrong password", `{"email":"owner@example.com","password":"wrong-password"}`)
	assertGeneric("unknown email", `{"email":"nobody@example.com","password":"owner-long-password"}`)

	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/sign-in", strings.NewReader(`{"email":"owner@example.com","password":"owner-long-password"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example.attacker.test")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin sign-in status = %d, want 403", response.Code)
	}
}

func TestSignInContextReportsSetupProvidersAndSafeReturn(t *testing.T) {
	service, _ := testIdentity(t)
	handler := New(service, "service-secret", "https://app.example")
	get := func(target string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, prefix+"/auth/sign-in-context"+target, nil)
		request.Header.Set("Authorization", "Bearer service-secret")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	response := get("?returnTo=%2Fworkspaces%2F1")
	if response.Code != http.StatusOK {
		t.Fatalf("fresh-instance context status = %d: %s", response.Code, response.Body.String())
	}
	var fresh struct {
		OIDCProviders  []any  `json:"oidcProviders"`
		SetupAvailable bool   `json:"setupAvailable"`
		ReturnTo       string `json:"returnTo"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &fresh); err != nil {
		t.Fatal(err)
	}
	if !fresh.SetupAvailable || fresh.OIDCProviders == nil || len(fresh.OIDCProviders) != 0 || fresh.ReturnTo != "/workspaces/1" {
		t.Fatalf("fresh context = %+v, want setup available, no providers, safe return", fresh)
	}
	response = get("?returnTo=https%3A%2F%2Fevil.example%2Fphish")
	var unsafe struct {
		ReturnTo string `json:"returnTo"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &unsafe); err != nil || unsafe.ReturnTo != "/" {
		t.Fatalf("unsafe returnTo context = %+v, %v; want \"/\"", unsafe, err)
	}
	if _, err := service.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	response = get("")
	var booted struct {
		SetupAvailable bool `json:"setupAvailable"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &booted); err != nil || booted.SetupAvailable {
		t.Fatalf("bootstrapped context = %+v, %v; want setup unavailable", booted, err)
	}
}

// An MFA-enrolled user must not receive a session from password sign-in:
// the result is a short-lived challenge handoff for the MFA page instead.
func TestSignInHandsMFAEnrolledUserToChallenge(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "uiapi-mfa.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewServiceWithMFA(db, config.SQLite, identity.MFAConfig{
		Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"),
		RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"}, DisplayName: "Dynamis Code",
	})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := service.BeginTOTPEnrollment(ctx, owner.UserID, session.ID, "owner-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, totpCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	handler := New(service, "service-secret", "https://app.example")
	response := signInRequest(t, handler, `{"email":"owner@example.com","password":"owner-long-password","returnTo":"/account"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("MFA sign-in status = %d: %s", response.Code, response.Body.String())
	}
	var result struct {
		Outcome            string    `json:"outcome"`
		SessionSecret      string    `json:"sessionSecret"`
		ChallengeToken     string    `json:"challengeToken"`
		ChallengeExpiresAt time.Time `json:"challengeExpiresAt"`
		ReturnTo           string    `json:"returnTo"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Outcome != "mfa_required" || result.SessionSecret != "" || result.ChallengeToken == "" || !result.ChallengeExpiresAt.After(time.Now()) || result.ReturnTo != "/account" {
		t.Fatalf("MFA handoff = %+v", result)
	}
	if _, err := service.MFALoginOptions(ctx, result.ChallengeToken); err != nil {
		t.Fatalf("handed-off challenge is not live: %v", err)
	}
}

func totpCode(secret string, now time.Time) string {
	key, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	counter := uint64(now.Unix() / 30)
	var input [8]byte
	for i := 7; i >= 0; i-- {
		input[i] = byte(counter)
		counter >>= 8
	}
	digest := hmac.New(sha1.New, key)
	_, _ = digest.Write(input[:])
	sum := digest.Sum(nil)
	offset := sum[len(sum)-1] & 15
	value := (uint32(sum[offset])&127)<<24 | uint32(sum[offset+1])<<16 | uint32(sum[offset+2])<<8 | uint32(sum[offset+3])
	return fmt.Sprintf("%06d", value%1000000)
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
