package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func intakeRequest(t *testing.T, handler http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestPublicIntakeCheckSubmitAndValidation(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	boot, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	intakeService := intake.NewService(db, config.SQLite, service)
	intakeService.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'First', 'open', 1)`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	const consentText = "We use your details to reply to your enquiry."
	token, err := intakeService.Create(ctx, owner, boot.WorkspaceID, consentText, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example", WithIntake(intakeService))

	clientCount := func() int {
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM clients`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	// Unknown token: unavailable, not an error; checking never consumes.
	unknown, _ := json.Marshal(map[string]string{"token": "nope"})
	response := intakeRequest(t, handler, "/intake/check", string(unknown))
	var status struct {
		Available      bool   `json:"available"`
		ConsentText    string `json:"consentText"`
		ConsentVersion string `json:"consentVersion"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Available {
		t.Fatalf("unknown check = %d %s", response.Code, response.Body.String())
	}

	known, _ := json.Marshal(map[string]string{"token": token})
	for range 2 {
		response = intakeRequest(t, handler, "/intake/check", string(known))
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || !status.Available || status.ConsentText != consentText || status.ConsentVersion != intake.ConsentVersion(consentText) {
			t.Fatalf("known check = %d %s", response.Code, response.Body.String())
		}
	}

	// Invalid submission: per-field 422, and no client is created.
	invalid, _ := json.Marshal(map[string]any{"token": token, "name": "", "phone": "", "email": "not-an-email", "notes": "", "consent": false})
	response = intakeRequest(t, handler, "/intake/submit", string(invalid))
	var problem struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	}
	if response.Code != http.StatusUnprocessableEntity || json.Unmarshal(response.Body.Bytes(), &problem) != nil {
		t.Fatalf("invalid submit = %d %s", response.Code, response.Body.String())
	}
	for _, field := range []string{"name", "consent"} {
		if problem.Fields[field] == "" {
			t.Fatalf("invalid submit fields = %v, want %q error", problem.Fields, field)
		}
	}
	if clientCount() != 0 {
		t.Fatalf("clients after invalid submit = %d, want 0", clientCount())
	}

	// Honeypot: looks submitted to the bot, creates nothing.
	honeypot, _ := json.Marshal(map[string]any{"token": token, "name": "Bot", "email": "bot@example.com", "consent": true, "website": "https://spam.example"})
	response = intakeRequest(t, handler, "/intake/submit", string(honeypot))
	if response.Code != http.StatusOK {
		t.Fatalf("honeypot submit = %d %s", response.Code, response.Body.String())
	}
	if clientCount() != 0 {
		t.Fatalf("clients after honeypot = %d, want 0", clientCount())
	}

	// Valid submission creates the lead.
	valid, _ := json.Marshal(map[string]any{"token": token, "name": "Visitor", "email": "visitor@example.com", "phone": "", "notes": "Hello", "consent": true})
	response = intakeRequest(t, handler, "/intake/submit", string(valid))
	var submitted struct {
		Submitted bool `json:"submitted"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &submitted) != nil || !submitted.Submitted {
		t.Fatalf("valid submit = %d %s", response.Code, response.Body.String())
	}
	if clientCount() != 1 {
		t.Fatalf("clients after valid submit = %d, want 1", clientCount())
	}
	var email string
	if err := db.QueryRow(`SELECT email FROM clients`).Scan(&email); err != nil || email != "visitor@example.com" {
		t.Fatalf("created client email = %q, %v", email, err)
	}

	// A stale consent version returns a conflict and preserves no new client.
	staleConsent, _ := json.Marshal(map[string]any{"token": token, "name": "Stale Visitor", "email": "stale@example.com", "notes": "", "consent": true, "consentVersion": "stale"})
	response = intakeRequest(t, handler, "/intake/submit", string(staleConsent))
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"intake-consent-changed"`) {
		t.Fatalf("stale consent submit = %d %s", response.Code, response.Body.String())
	}
	if clientCount() != 1 {
		t.Fatalf("clients after stale consent = %d, want 1", clientCount())
	}

	// Dead token on submit: unavailable, never a validation answer.
	dead, _ := json.Marshal(map[string]any{"token": "nope", "name": "Visitor", "email": "visitor@example.com", "consent": true})
	response = intakeRequest(t, handler, "/intake/submit", string(dead))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"intake-unavailable"`) {
		t.Fatalf("dead-token submit = %d %s", response.Code, response.Body.String())
	}
}

func TestPublicIntakeRequiresServiceCredentialAndExactOrigin(t *testing.T) {
	service, _ := testIdentity(t)
	handler := New(service, "service-secret", "https://app.example")

	request := httptest.NewRequest(http.MethodPost, prefix+"/intake/check", strings.NewReader(`{"token":"x"}`))
	request.Header.Set("Origin", "https://app.example")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("no credential status = %d, want 401", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, prefix+"/intake/submit", strings.NewReader(`{"token":"x"}`))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://evil.example")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("bad origin status = %d, want 403", response.Code)
	}
}
