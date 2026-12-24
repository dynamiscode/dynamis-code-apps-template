package uiapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestSignInLogsPhaseDurationsWithoutSecrets(t *testing.T) {
	service, _ := testIdentity(t)
	if _, err := service.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	handler := New(service, "service-secret", "https://app.example", WithLogger(slog.New(slog.NewTextHandler(&logs, nil))))

	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/sign-in",
		strings.NewReader(`{"email":"owner@example.com","password":"owner-long-password"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", "sign-in-phase-test")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("sign-in status = %d: %s", response.Code, response.Body.String())
	}
	var result struct {
		SessionSecret string `json:"sessionSecret"`
		CSRFSecret    string `json:"csrfSecret"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	output := logs.String()
	for _, want := range []string{
		"sign-in phases", "request_id=sign-in-phase-test", "outcome=signed_in",
		"credential_ms=", "mfa_ms=", "session_ms=", "total_ms=",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("sign-in logs missing %q: %s", want, output)
		}
	}
	for _, forbidden := range []string{"owner@example.com", "owner-long-password", result.SessionSecret, result.CSRFSecret} {
		if strings.Contains(output, forbidden) {
			t.Fatalf("sign-in logs leaked %q: %s", forbidden, output)
		}
	}
}

func TestSignInTimeoutReturnsSignInFailedAndLeavesNoSession(t *testing.T) {
	service, db := testIdentity(t)
	owner, err := service.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	held, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	handler := New(service, "service-secret", "https://app.example", WithLogger(slog.New(slog.NewTextHandler(&logs, nil))))

	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	request := httptest.NewRequest(http.MethodPost, prefix+"/auth/sign-in",
		strings.NewReader(`{"email":"owner@example.com","password":"owner-long-password"}`)).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", "sign-in-timeout-test")
	response := httptest.NewRecorder()
	started := time.Now()
	handler.ServeHTTP(response, request)
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("sign-in timeout took %s, want bounded", elapsed)
	}
	if response.Code != http.StatusInternalServerError ||
		!strings.Contains(response.Body.String(), `"code":"sign-in-failed"`) {
		t.Fatalf("timed-out sign-in status = %d body = %s, want 500 sign-in-failed", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "sessionSecret") {
		t.Fatalf("timed-out sign-in leaked a session secret: %s", response.Body.String())
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	var sessions int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, owner.UserID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 {
		t.Fatalf("sessions after sign-in timeout = %d, want 0", sessions)
	}
	output := logs.String()
	for _, want := range []string{"sign-in phases", "slow sign-in phase", "request_id=sign-in-timeout-test", "outcome=sign_in_failed"} {
		if !strings.Contains(output, want) {
			t.Fatalf("timeout logs missing %q: %s", want, output)
		}
	}
	if strings.Contains(output, "owner-long-password") {
		t.Fatalf("timeout logs leaked password: %s", output)
	}
}
