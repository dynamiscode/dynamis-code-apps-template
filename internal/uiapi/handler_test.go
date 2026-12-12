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
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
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
func TestLocaleAutomaticClearsExplicitAndInvalidRejected(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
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
	handler := New(service, "service-secret", "https://app.example")
	patch := func(body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPatch, prefix+"/account/locale", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer service-secret")
		request.Header.Set("Origin", "https://app.example")
		request.Header.Set("X-CSRF-Token", session.CSRFSecret)
		request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := patch(`{"locale":"es"}`); response.Code != http.StatusNoContent {
		t.Fatalf("set es status = %d, want 204", response.Code)
	}
	response := patch(`{"locale":"fr"}`)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "invalid-locale") {
		t.Fatalf("invalid locale status = %d body = %s, want 400 invalid-locale", response.Code, response.Body.String())
	}
	if locale, _ := service.GetUserLocale(ctx, owner.UserID); locale != "es" {
		t.Fatalf("locale after rejected value = %q, want unchanged es", locale)
	}
	if response := patch(`{"locale":""}`); response.Code != http.StatusNoContent {
		t.Fatalf("automatic status = %d, want 204", response.Code)
	}
	if locale, _ := service.GetUserLocale(ctx, owner.UserID); locale != "" {
		t.Fatalf("locale after automatic = %q, want cleared", locale)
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
	var decoded struct {
		CurrentWorkspace struct {
			Features []string `json:"features"`
		} `json:"currentWorkspace"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	installed, err := service.InstalledManagedFeatures(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, feature := range installed {
		if !slices.Contains(decoded.CurrentWorkspace.Features, feature) {
			t.Fatalf("installed feature %q missing from shell: %v", feature, decoded.CurrentWorkspace.Features)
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
	handler := New(service, "service-secret", "https://app.example")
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
	handler := New(service, "service-secret", "https://app.example")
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
	handler := New(service, "service-secret", "https://app.example", WithSetupToken("required-token"))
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

type recordingMailer struct {
	sends []struct{ to, subject, body string }
}

func (m *recordingMailer) Send(_ context.Context, to, subject, body string) error {
	m.sends = append(m.sends, struct{ to, subject, body string }{to, subject, body})
	return nil
}

func passwordResetRequest(t *testing.T, handler http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/password-reset", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// Password-reset requests must not enumerate accounts: known and unknown
// emails get the identical accepted response, only a known email triggers
// the reset email, and a malformed address is a field-level 422.
func TestPasswordResetRequestIsGenericAndDeliversOnlyToKnownAccounts(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
	if _, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	mailer := &recordingMailer{}
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example",
		WithPasswordResetDelivery(mailer, catalog, "https://app.example"))

	known := passwordResetRequest(t, handler, `{"email":"Owner@Example.com"}`)
	if known.Code != http.StatusAccepted {
		t.Fatalf("known email status = %d, want 202: %s", known.Code, known.Body.String())
	}
	if len(mailer.sends) != 1 {
		t.Fatalf("known email sends = %d, want 1", len(mailer.sends))
	}
	if mailer.sends[0].to != "owner@example.com" {
		t.Fatalf("reset email recipient = %q, want normalized owner@example.com", mailer.sends[0].to)
	}
	link := "https://app.example/password-reset/"
	idx := strings.Index(mailer.sends[0].body, link)
	if idx < 0 {
		t.Fatalf("reset email body %q missing %s link", mailer.sends[0].body, link)
	}
	secret := strings.FieldsFunc(mailer.sends[0].body[idx+len(link):], func(r rune) bool {
		return r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})[0]
	if err := service.CompletePasswordReset(ctx, secret, "replacement-password", identity.AuditContext{}); err != nil {
		t.Fatalf("emailed secret does not complete a reset: %v", err)
	}

	unknown := passwordResetRequest(t, handler, `{"email":"nobody@example.com"}`)
	if unknown.Code != http.StatusAccepted || unknown.Body.String() != known.Body.String() {
		t.Fatalf("unknown email = %d %s, want identical 202 %s", unknown.Code, unknown.Body.String(), known.Body.String())
	}
	if len(mailer.sends) != 1 {
		t.Fatalf("unknown email sends = %d total, want still 1", len(mailer.sends))
	}

	for _, email := range []string{"not-an-email", "", "a@@example.com", "missing-at.example.com"} {
		body, _ := json.Marshal(map[string]string{"email": email})
		response := passwordResetRequest(t, handler, string(body))
		if response.Code != http.StatusUnprocessableEntity || decodeJSON(t, response)["code"] != "invalid-email" {
			t.Fatalf("email %q = %d %s, want 422 invalid-email", email, response.Code, response.Body.String())
		}
	}
	if len(mailer.sends) != 1 {
		t.Fatalf("invalid emails sends = %d total, want still 1", len(mailer.sends))
	}

	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/password-reset", strings.NewReader(`{"email":"owner@example.com"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example.attacker.test")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin request status = %d, want 403", response.Code)
	}

	// Without delivery configured the generic acceptance still holds.
	bare := New(service, "service-secret", "https://app.example")
	if response := passwordResetRequest(t, bare, `{"email":"owner@example.com"}`); response.Code != http.StatusAccepted {
		t.Fatalf("no-mailer status = %d, want 202: %s", response.Code, response.Body.String())
	}
}
