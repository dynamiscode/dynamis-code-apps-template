package uiapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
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

type securityFixture struct {
	handler http.Handler
	service *identity.Service
	owner   identity.BootstrapResult
	session identity.NewSession
}

func newSecurityFixture(t *testing.T) securityFixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "security.db"), MaxOpenConns: 1, MaxIdleConns: 1})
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
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return securityFixture{handler: New(service, "service-secret", "https://app.example"), service: service, owner: owner, session: session}
}

func (f securityFixture) request(method, path, body string, csrf bool, signedIn bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
		if csrf {
			request.Header.Set("X-CSRF-Token", f.session.CSRFSecret)
		}
	}
	if signedIn {
		request.AddCookie(&http.Cookie{Name: "session", Value: f.session.Secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func securityTOTPCode(secret string, at time.Time) string {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		panic(err)
	}
	counter := uint64(at.Unix() / 30)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset])&0x7f)<<24 | (uint32(sum[offset+1])&0xff)<<16 | (uint32(sum[offset+2])&0xff)<<8 | uint32(sum[offset+3])&0xff
	return fmt.Sprintf("%06d", code%1000000)
}

func TestSecurityContextRequiresSessionAndReflectsState(t *testing.T) {
	f := newSecurityFixture(t)
	if response := f.request(http.MethodGet, "/account/security", "", false, false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	response := f.request(http.MethodGet, "/account/security", "", false, true)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	status, _ := body["status"].(map[string]any)
	if status["enabled"] != true || status["totpEnabled"] != false {
		t.Fatalf("status = %v, want enabled without TOTP", status)
	}
	if passkeys, ok := body["passkeys"].([]any); !ok || len(passkeys) != 0 {
		t.Fatalf("passkeys = %v, want empty list", body["passkeys"])
	}
}

func TestSecurityTOTPEnrollCompleteAndLastFactorGuard(t *testing.T) {
	f := newSecurityFixture(t)

	// CSRF is required on mutations.
	if response := f.request(http.MethodPost, "/account/security/totp/start", `{"password":"owner-long-password"}`, false, true); response.Code != http.StatusForbidden {
		t.Fatalf("no-CSRF status = %d, want 403", response.Code)
	}
	// Wrong password is a reauthentication failure, not a session loss.
	response := f.request(http.MethodPost, "/account/security/totp/start", `{"password":"wrong-password"}`, true, true)
	if response.Code != http.StatusUnauthorized || decodeJSON(t, response)["code"] != "reauthentication-failed" {
		t.Fatalf("wrong-password = %d (%s), want 401 reauthentication-failed", response.Code, response.Body.String())
	}
	// Start enrollment.
	response = f.request(http.MethodPost, "/account/security/totp/start", `{"password":"owner-long-password"}`, true, true)
	if response.Code != http.StatusOK {
		t.Fatalf("start status = %d (%s)", response.Code, response.Body.String())
	}
	enrollment := decodeJSON(t, response)
	challenge, _ := enrollment["challenge"].(string)
	secret, _ := enrollment["secret"].(string)
	if challenge == "" || secret == "" || enrollment["otpauthUrl"] == nil {
		t.Fatalf("enrollment = %v, want challenge, secret, otpauthUrl", enrollment)
	}
	// Wrong code.
	wrong := securityTOTPCode(secret, time.Now().Add(-10*30*time.Second))
	body, _ := json.Marshal(map[string]string{"challenge": challenge, "code": wrong})
	response = f.request(http.MethodPost, "/account/security/totp/complete", string(body), true, true)
	if response.Code != http.StatusUnauthorized || decodeJSON(t, response)["code"] != "mfa-code-invalid" {
		t.Fatalf("wrong code = %d (%s), want 401 mfa-code-invalid", response.Code, response.Body.String())
	}
	// Right code completes and returns recovery codes once.
	body, _ = json.Marshal(map[string]string{"challenge": challenge, "code": securityTOTPCode(secret, time.Now())})
	response = f.request(http.MethodPost, "/account/security/totp/complete", string(body), true, true)
	if response.Code != http.StatusOK {
		t.Fatalf("complete status = %d (%s)", response.Code, response.Body.String())
	}
	codes, _ := decodeJSON(t, response)["recoveryCodes"].([]any)
	if len(codes) != 10 {
		t.Fatalf("recovery codes = %d, want 10", len(codes))
	}
	// State now reflects enrollment.
	response = f.request(http.MethodGet, "/account/security", "", false, true)
	status, _ := decodeJSON(t, response)["status"].(map[string]any)
	if status["totpEnabled"] != true || status["recoveryCodesRemaining"] != float64(10) {
		t.Fatalf("status after enroll = %v", status)
	}
	// Removal needs explicit confirmation...
	response = f.request(http.MethodPost, "/account/security/totp/remove", `{"password":"owner-long-password"}`, true, true)
	if response.Code != http.StatusUnprocessableEntity || decodeJSON(t, response)["code"] != "confirmation-required" {
		t.Fatalf("unconfirmed remove = %d (%s), want 422 confirmation-required", response.Code, response.Body.String())
	}
	// ...and cannot remove the last factor.
	response = f.request(http.MethodPost, "/account/security/totp/remove", `{"password":"owner-long-password","confirm":true}`, true, true)
	if response.Code != http.StatusConflict || decodeJSON(t, response)["code"] != "mfa-last-factor" {
		t.Fatalf("last-factor remove = %d (%s), want 409 mfa-last-factor", response.Code, response.Body.String())
	}
}

func TestSecurityPasskeyStartRequiresFreshAuth(t *testing.T) {
	f := newSecurityFixture(t)
	response := f.request(http.MethodPost, "/account/security/passkey/start", `{"password":"wrong-password"}`, true, true)
	if response.Code != http.StatusUnauthorized || decodeJSON(t, response)["code"] != "reauthentication-failed" {
		t.Fatalf("wrong-password passkey start = %d (%s)", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, "/account/security/passkey/start", `{"password":"owner-long-password"}`, true, true)
	if response.Code != http.StatusOK {
		t.Fatalf("passkey start = %d (%s)", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["challenge"] == nil || body["options"] == nil {
		t.Fatalf("passkey enrollment = %v, want challenge and options", body)
	}
	// Removing an unknown passkey without confirmation is refused before the service.
	response = f.request(http.MethodPost, "/account/security/passkey/remove", `{"passkeyId":"missing","password":"owner-long-password"}`, true, true)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed passkey remove = %d (%s), want 422", response.Code, response.Body.String())
	}
}
