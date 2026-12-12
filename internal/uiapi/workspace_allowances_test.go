package uiapi

import (
	"context"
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

type allowanceFixture struct {
	handler http.Handler
	service *identity.Service
	owner   identity.BootstrapResult
	secret  string
	csrf    string
	otherID identity.UserID
	other   identity.NewSession
}

func newAllowanceFixture(t *testing.T) allowanceFixture {
	t.Helper()
	service, db := testIdentity(t)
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
	var other identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('other@example.com', '2026-01-01') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	otherSession, err := service.CreateSession(ctx, other, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return allowanceFixture{
		handler: New(service, "service-secret", "https://app.example"),
		service: service, owner: owner, secret: session.Secret, csrf: session.CSRFSecret,
		otherID: other, other: otherSession,
	}
}

func (f allowanceFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func allowanceAccount(t *testing.T, response *httptest.ResponseRecorder, userID identity.UserID) map[string]any {
	t.Helper()
	body := decodeJSON(t, response)
	accounts, _ := body["accounts"].([]any)
	for _, raw := range accounts {
		account, _ := raw.(map[string]any)
		if account["userId"] == float64(userID) {
			return account
		}
	}
	t.Fatalf("account for %d missing in %v", userID, body)
	return nil
}

func TestWorkspaceAllowancesAdminListsAndSets(t *testing.T) {
	f := newAllowanceFixture(t)
	response := f.request(http.MethodGet, "/admin/workspace-allowances", "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200: %s", response.Code, response.Body.String())
	}
	account := allowanceAccount(t, response, f.owner.UserID)
	if account["limit"] != nil || account["count"] != float64(1) || account["email"] != "owner@example.com" {
		t.Fatalf("initial account = %v, want unlimited, count 1", account)
	}
	body := `{"limit":5}`
	response = f.request(http.MethodPut, fmt.Sprintf("/admin/workspace-allowances/%d", f.owner.UserID), body, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("set status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if decodeJSON(t, response)["status"] != "saved" {
		t.Fatalf("set body = %s, want status saved", response.Body.String())
	}
	response = f.request(http.MethodGet, "/admin/workspace-allowances", "", f.secret, "")
	if got := allowanceAccount(t, response, f.owner.UserID)["limit"]; got != float64(5) {
		t.Fatalf("limit after set = %v, want 5", got)
	}
	response = f.request(http.MethodPut, fmt.Sprintf("/admin/workspace-allowances/%d", f.owner.UserID), `{"limit":null}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("clear status = %d, want 200: %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodGet, "/admin/workspace-allowances", "", f.secret, "")
	if got := allowanceAccount(t, response, f.owner.UserID)["limit"]; got != nil {
		t.Fatalf("limit after clear = %v, want nil (unlimited)", got)
	}
}

func TestWorkspaceAllowancesNonAdminDeniedWithoutData(t *testing.T) {
	f := newAllowanceFixture(t)
	response := f.request(http.MethodGet, "/admin/workspace-allowances", "", f.other.Secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-admin list status = %d, want 403: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["code"] != "forbidden" {
		t.Fatalf("non-admin code = %v, want forbidden", body["code"])
	}
	if _, leaked := body["accounts"]; leaked || strings.Contains(response.Body.String(), "owner@example.com") {
		t.Fatalf("non-admin response leaked data: %s", response.Body.String())
	}
	response = f.request(http.MethodPut, fmt.Sprintf("/admin/workspace-allowances/%d", f.owner.UserID), `{"limit":5}`, f.other.Secret, f.other.CSRFSecret)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-admin set status = %d, want 403: %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodGet, "/admin/workspace-allowances", "", "", "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401: %s", response.Code, response.Body.String())
	}
}

func TestWorkspaceAllowancesValidationReviewAndStale(t *testing.T) {
	f := newAllowanceFixture(t)
	path := fmt.Sprintf("/admin/workspace-allowances/%d", f.owner.UserID)
	response := f.request(http.MethodPut, path, `{"limit":-1}`, f.secret, f.csrf)
	if response.Code != http.StatusUnprocessableEntity || decodeJSON(t, response)["code"] != "allowance-invalid" {
		t.Fatalf("negative limit status = %d body = %s, want 422 allowance-invalid", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPut, path, `{"limit":0}`, f.secret, f.csrf)
	if response.Code != http.StatusOK || decodeJSON(t, response)["status"] != "review-required" {
		t.Fatalf("below-count limit status = %d body = %s, want review-required", response.Code, response.Body.String())
	}
	response = f.request(http.MethodGet, "/admin/workspace-allowances", "", f.secret, "")
	if got := allowanceAccount(t, response, f.owner.UserID)["limit"]; got != nil {
		t.Fatalf("unconfirmed limit saved = %v, want nil", got)
	}
	response = f.request(http.MethodPut, path, `{"limit":0,"confirm":true,"reviewCount":99,"reviewIncomplete":false}`, f.secret, f.csrf)
	body := decodeJSON(t, response)
	if response.Code != http.StatusOK || body["status"] != "review-required" {
		t.Fatalf("stale confirm status = %d body = %s, want review-required", response.Code, response.Body.String())
	}
	reviewAccount, _ := body["account"].(map[string]any)
	if reviewAccount["count"] != float64(1) {
		t.Fatalf("stale review account = %v, want current count 1", reviewAccount)
	}
	response = f.request(http.MethodPut, path, `{"limit":0,"confirm":true,"reviewCount":1,"reviewIncomplete":false}`, f.secret, f.csrf)
	if response.Code != http.StatusOK || decodeJSON(t, response)["status"] != "saved" {
		t.Fatalf("confirm status = %d body = %s, want saved", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPut, "/admin/workspace-allowances/9999", `{"limit":1}`, f.secret, f.csrf)
	if response.Code != http.StatusNotFound {
		t.Fatalf("unknown user status = %d, want 404: %s", response.Code, response.Body.String())
	}
}

func TestWorkspaceAllowancesAttestRecordsCreator(t *testing.T) {
	service, db := testIdentity(t)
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
	var other identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('other@example.com', '2026-01-01') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	otherSession, err := service.CreateSession(ctx, other, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var workspaceID int64
	if err := db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES ('Orphan', 'en', '2026-01-01') RETURNING id`).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	f := allowanceFixture{handler: New(service, "service-secret", "https://app.example"), service: service, owner: owner, secret: session.Secret, csrf: session.CSRFSecret, otherID: other, other: otherSession}
	attest := func(secret, csrf, body string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, "/admin/workspace-allowances/attest", body, secret, csrf)
	}
	good := fmt.Sprintf(`{"workspaceId":%d,"userId":%d,"reference":"external record 1","attested":true}`, workspaceID, other)
	response := attest(otherSession.Secret, otherSession.CSRFSecret, good)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-admin attest status = %d, want 403: %s", response.Code, response.Body.String())
	}
	response = attest(session.Secret, session.CSRFSecret, fmt.Sprintf(`{"workspaceId":%d,"userId":%d,"reference":"","attested":true}`, workspaceID, other))
	if response.Code != http.StatusUnprocessableEntity || decodeJSON(t, response)["code"] != "creator-evidence-invalid" {
		t.Fatalf("blank reference status = %d body = %s, want 422 creator-evidence-invalid", response.Code, response.Body.String())
	}
	response = attest(session.Secret, session.CSRFSecret, good)
	if response.Code != http.StatusOK {
		t.Fatalf("attest status = %d, want 200: %s", response.Code, response.Body.String())
	}
	var recorded struct {
		Recorded bool `json:"recorded"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &recorded); err != nil || !recorded.Recorded {
		t.Fatalf("attest body = %s, want recorded true", response.Body.String())
	}
	response = f.request(http.MethodGet, "/admin/workspace-allowances", "", session.Secret, "")
	body := decodeJSON(t, response)
	if body["incomplete"] != false {
		t.Fatalf("incomplete after attest = %v, want false: %s", body["incomplete"], response.Body.String())
	}
	if got := allowanceAccount(t, response, other)["count"]; got != float64(1) {
		t.Fatalf("attested creator count = %v, want 1", got)
	}
}

func TestWorkspaceAllowancesRequireMFAForEnrolledAdmin(t *testing.T) {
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
		RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"},
		DisplayName: "Dynamis Code", RequireForAdmins: true,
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
	passwordSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := service.BeginTOTPEnrollment(ctx, owner.UserID, passwordSession.ID, "owner-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteTOTPEnrollment(ctx, passwordSession.ID, enrollment.Challenge, totpCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	f := allowanceFixture{handler: New(service, "service-secret", "https://app.example")}
	response := f.request(http.MethodGet, "/admin/workspace-allowances", "", passwordSession.Secret, "")
	if response.Code != http.StatusForbidden || decodeJSON(t, response)["code"] != "mfa-required" {
		t.Fatalf("password-only admin status = %d body = %s, want 403 mfa-required", response.Code, response.Body.String())
	}
	mfaSession, err := service.CreateMFASession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = f.request(http.MethodGet, "/admin/workspace-allowances", "", mfaSession.Secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("mfa admin status = %d, want 200: %s", response.Code, response.Body.String())
	}
}
