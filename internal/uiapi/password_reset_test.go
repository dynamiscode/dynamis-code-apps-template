package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func passwordResetTokenRequest(t *testing.T, handler http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestPasswordResetTokenCheckAndComplete(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	_ = owner
	reset, err := service.BeginPasswordReset(ctx, "owner@example.com", identity.AuditContext{})
	if err != nil || reset.Secret == "" {
		t.Fatalf("BeginPasswordReset() = %+v, %v", reset, err)
	}
	handler := New(service, "service-secret", "https://app.example")

	// Unknown token: reported invalid, not an error.
	response := passwordResetTokenRequest(t, handler, "/auth/password-reset-token/check", `{"token":"nope"}`)
	var status struct {
		Valid bool `json:"valid"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("invalid check = %d %s", response.Code, response.Body.String())
	}

	// Valid token: peeking must not consume it.
	body, _ := json.Marshal(map[string]string{"token": reset.Secret})
	response = passwordResetTokenRequest(t, handler, "/auth/password-reset-token/check", string(body))
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || !status.Valid {
		t.Fatalf("valid check = %d %s", response.Code, response.Body.String())
	}

	// Weak password: per-field error, token still usable.
	weak, _ := json.Marshal(map[string]string{"token": reset.Secret, "password": "short", "passwordConfirmation": "short"})
	response = passwordResetTokenRequest(t, handler, "/auth/password-reset-token/complete", string(weak))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"password-invalid"`) {
		t.Fatalf("weak complete = %d %s", response.Code, response.Body.String())
	}
	response = passwordResetTokenRequest(t, handler, "/auth/password-reset-token/check", string(body))
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || !status.Valid {
		t.Fatalf("check after weak = %d %s, token must remain valid", response.Code, response.Body.String())
	}

	// Mismatch.
	mismatch, _ := json.Marshal(map[string]string{"token": reset.Secret, "password": "new-long-password", "passwordConfirmation": "other-long-password"})
	response = passwordResetTokenRequest(t, handler, "/auth/password-reset-token/complete", string(mismatch))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"password-mismatch"`) {
		t.Fatalf("mismatch complete = %d %s", response.Code, response.Body.String())
	}

	// Complete, then old password rejected and new accepted.
	good, _ := json.Marshal(map[string]string{"token": reset.Secret, "password": "new-long-password", "passwordConfirmation": "new-long-password"})
	response = passwordResetTokenRequest(t, handler, "/auth/password-reset-token/complete", string(good))
	if response.Code != http.StatusOK {
		t.Fatalf("complete = %d %s", response.Code, response.Body.String())
	}
	if _, err := service.AuthenticateLocal(ctx, "owner@example.com", "owner-long-password"); err == nil {
		t.Fatal("old password still accepted after reset")
	}
	if _, err := service.AuthenticateLocal(ctx, "owner@example.com", "new-long-password"); err != nil {
		t.Fatalf("new password rejected: %v", err)
	}

	// Reuse: check says invalid and complete refuses without a submit path.
	response = passwordResetTokenRequest(t, handler, "/auth/password-reset-token/check", string(body))
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
		t.Fatalf("check after use = %d %s", response.Code, response.Body.String())
	}
	response = passwordResetTokenRequest(t, handler, "/auth/password-reset-token/complete", string(good))
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"password-reset-token-invalid"`) {
		t.Fatalf("reuse complete = %d %s", response.Code, response.Body.String())
	}
}

func TestPasswordResetRequiresServiceCredentialAndExactOrigin(t *testing.T) {
	service, _ := testIdentity(t)
	ctx := context.Background()
	if _, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")

	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/password-reset-token/check", strings.NewReader(`{"token":"x"}`))
	request.Header.Set("Origin", "https://app.example")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("no credential status = %d, want 401", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, prefix+"/auth/password-reset-token/complete", strings.NewReader(`{"token":"x"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://evil.example")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("bad origin status = %d, want 403", response.Code)
	}
}
