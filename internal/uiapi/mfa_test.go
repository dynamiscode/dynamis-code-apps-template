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

type mfaFixture struct {
	service       *identity.Service
	db            *sql.DB
	handler       http.Handler
	userID        identity.UserID
	totpSecret    string
	recoveryCodes []string
}

func testMFAIdentity(t *testing.T) *mfaFixture {
	t.Helper()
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
	codes, err := service.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, totpCode(enrollment.Secret, time.Now()), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return &mfaFixture{
		service: service, db: db, handler: New(service, "service-secret", "https://app.example"),
		userID: owner.UserID, totpSecret: enrollment.Secret, recoveryCodes: codes,
	}
}

func (f *mfaFixture) beginChallenge(t *testing.T) identity.MFALoginChallenge {
	t.Helper()
	challenge, err := f.service.BeginMFALogin(context.Background(), f.userID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return challenge
}

func mfaRequest(handler http.Handler, method, path, challengeCookie, csrfCookie, csrfHeader, body string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+path, reader)
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrfHeader != "" {
		request.Header.Set("X-CSRF-Token", csrfHeader)
	}
	if challengeCookie != "" {
		request.AddCookie(&http.Cookie{Name: "mfa_challenge", Value: challengeCookie})
	}
	if csrfCookie != "" {
		request.AddCookie(&http.Cookie{Name: "mfa_csrf", Value: csrfCookie})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func problemCode(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem %q: %v", response.Body.String(), err)
	}
	return problem.Code
}

func TestMFAContextReportsMethodsAndRequiresLiveChallenge(t *testing.T) {
	fixture := testMFAIdentity(t)
	challenge := fixture.beginChallenge(t)

	response := mfaRequest(fixture.handler, http.MethodGet, "/auth/mfa-context", challenge.Token, "", "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("context status = %d: %s", response.Code, response.Body.String())
	}
	var context struct {
		Methods   []string  `json:"methods"`
		ExpiresAt time.Time `json:"expiresAt"`
		CSRFToken string    `json:"csrfToken"`
		Passkey   any       `json:"passkeyOptions"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &context); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(context.Methods, ","), "totp") || !strings.Contains(strings.Join(context.Methods, ","), "recovery") {
		t.Fatalf("methods = %v, want totp and recovery", context.Methods)
	}
	if context.CSRFToken == "" || !context.ExpiresAt.After(time.Now()) {
		t.Fatalf("context = %+v", context)
	}

	for name, token := range map[string]string{"missing": "", "bogus": "not-a-challenge"} {
		response = mfaRequest(fixture.handler, http.MethodGet, "/auth/mfa-context", token, "", "", "")
		if response.Code != http.StatusUnauthorized || problemCode(t, response) != "mfa-challenge-invalid" {
			t.Fatalf("%s challenge: status = %d code = %q, want 401 mfa-challenge-invalid", name, response.Code, problemCode(t, response))
		}
	}
}

func TestMFAVerifyTOTPCompletesSignInAndRejectsBadCSRFAndCode(t *testing.T) {
	fixture := testMFAIdentity(t)
	challenge := fixture.beginChallenge(t)
	ctx := context.Background()

	// Bad CSRF cookie/header pair: refused before the code is checked, so the
	// attempt budget and the challenge survive.
	response := mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-totp", challenge.Token, "cookie-csrf", "header-csrf", `{"code":"000000"}`)
	if response.Code != http.StatusForbidden || problemCode(t, response) != "csrf-invalid" {
		t.Fatalf("bad CSRF: status = %d code = %q, want 403 csrf-invalid", response.Code, problemCode(t, response))
	}

	// Wrong code: generic code error, no session material.
	response = mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-totp", challenge.Token, "csrf-token", "csrf-token", `{"code":"000000","returnTo":"/account"}`)
	if response.Code != http.StatusUnauthorized || problemCode(t, response) != "invalid-mfa-code" {
		t.Fatalf("wrong code: status = %d code = %q, want 401 invalid-mfa-code", response.Code, problemCode(t, response))
	}
	if strings.Contains(response.Body.String(), "sessionSecret") {
		t.Fatalf("wrong code leaked session material: %s", response.Body.String())
	}

	// Correct code completes sign-in; an off-site return target collapses.
	code := totpCode(fixture.totpSecret, time.Now())
	response = mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-totp", challenge.Token, "csrf-token", "csrf-token", `{"code":"`+code+`","returnTo":"https://evil.example/phish"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("verify status = %d: %s", response.Code, response.Body.String())
	}
	var result struct {
		SessionSecret string    `json:"sessionSecret"`
		CSRFSecret    string    `json:"csrfSecret"`
		ExpiresAt     time.Time `json:"expiresAt"`
		ReturnTo      string    `json:"returnTo"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SessionSecret == "" || result.CSRFSecret == "" || result.ReturnTo != "/" {
		t.Fatalf("complete result = %+v", result)
	}
	if _, err := fixture.service.AuthenticateSession(ctx, result.SessionSecret); err != nil {
		t.Fatalf("returned session does not authenticate: %v", err)
	}
	response = mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-totp", challenge.Token, "csrf-token", "csrf-token", `{"code":"`+code+`"}`)
	if response.Code != http.StatusUnauthorized || strings.Contains(response.Body.String(), "sessionSecret") {
		t.Fatalf("replayed challenge: %d %s", response.Code, response.Body.String())
	}
}

func TestMFAVerifyRecoveryCompletesSignIn(t *testing.T) {
	fixture := testMFAIdentity(t)
	challenge := fixture.beginChallenge(t)
	if len(fixture.recoveryCodes) == 0 {
		t.Fatal("enrollment returned no recovery codes")
	}

	response := mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-recovery", challenge.Token, "csrf-token", "csrf-token", `{"code":"not-a-recovery-code"}`)
	if response.Code != http.StatusUnauthorized || problemCode(t, response) != "invalid-mfa-code" {
		t.Fatalf("wrong recovery code: status = %d code = %q, want 401 invalid-mfa-code", response.Code, problemCode(t, response))
	}

	response = mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-recovery", challenge.Token, "csrf-token", "csrf-token", `{"code":"`+fixture.recoveryCodes[0]+`"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("recovery verify status = %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"sessionSecret"`) {
		t.Fatalf("recovery verify returned no session: %s", response.Body.String())
	}
}

func TestMFAExpiredChallengeAndCancelEndTheChallenge(t *testing.T) {
	fixture := testMFAIdentity(t)
	ctx := context.Background()

	expired := fixture.beginChallenge(t)
	if _, err := fixture.db.ExecContext(ctx, "UPDATE mfa_challenges SET expires_at = ? WHERE purpose = 'login'", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	response := mfaRequest(fixture.handler, http.MethodGet, "/auth/mfa-context", expired.Token, "", "", "")
	if response.Code != http.StatusUnauthorized || problemCode(t, response) != "mfa-challenge-invalid" {
		t.Fatalf("expired context: status = %d code = %q, want 401 mfa-challenge-invalid", response.Code, problemCode(t, response))
	}
	code := totpCode(fixture.totpSecret, time.Now())
	response = mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-totp", expired.Token, "csrf-token", "csrf-token", `{"code":"`+code+`"}`)
	if response.Code != http.StatusUnauthorized || problemCode(t, response) != "mfa-challenge-invalid" {
		t.Fatalf("expired verify: status = %d code = %q, want 401 mfa-challenge-invalid", response.Code, problemCode(t, response))
	}

	// Cancel consumes the challenge; the cancelled token can no longer verify.
	if _, err := fixture.db.ExecContext(ctx, "UPDATE mfa_challenges SET consumed_at = NULL, expires_at = ?", time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	// The expiry update above touched every login challenge; only the first
	// is reused here, and no other challenge exists in this fixture.
	response = mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/cancel", expired.Token, "csrf-token", "csrf-token", `{}`)
	if response.Code != http.StatusOK {
		t.Fatalf("cancel status = %d: %s", response.Code, response.Body.String())
	}
	response = mfaRequest(fixture.handler, http.MethodGet, "/auth/mfa-context", expired.Token, "", "", "")
	if response.Code != http.StatusUnauthorized || problemCode(t, response) != "mfa-challenge-invalid" {
		t.Fatalf("cancelled context: status = %d code = %q, want 401 mfa-challenge-invalid", response.Code, problemCode(t, response))
	}
}

func TestMFAPasskeyVerifyRejectsGarbageWithoutSession(t *testing.T) {
	fixture := testMFAIdentity(t)
	challenge := fixture.beginChallenge(t)

	response := mfaRequest(fixture.handler, http.MethodPost, "/auth/mfa/verify-passkey", challenge.Token, "csrf-token", "csrf-token", `{"id":"bogus"}`)
	if response.Code == http.StatusOK || strings.Contains(response.Body.String(), "sessionSecret") {
		t.Fatalf("garbage passkey assertion was accepted: %d %s", response.Code, response.Body.String())
	}
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("garbage passkey status = %d, want 401: %s", response.Code, response.Body.String())
	}
	// The challenge itself is still live for a TOTP retry.
	response = mfaRequest(fixture.handler, http.MethodGet, "/auth/mfa-context", challenge.Token, "", "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("context after failed passkey status = %d: %s", response.Code, response.Body.String())
	}
}
