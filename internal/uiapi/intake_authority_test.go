package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func intakeAuthorityRequest(handler http.Handler, method, path, secret, csrf, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestIntakeEmailAuthoritySaveClearAndDenied(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	token, err := service.CreateAPIToken(ctx, principal, "delivery token", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := service.CreateAPIToken(ctx, principal, "limited token", []identity.Permission{"bookings:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var otherID int64
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "outsider@example.com", "unused-hash", now).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	otherSession, err := service.CreateSession(ctx, identity.UserID(otherID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example", WithIntake(intake.NewService(db, config.SQLite, service)))
	base := fmt.Sprintf("/workspaces/%d/settings/authorities/intake-email", owner.WorkspaceID)

	read := intakeAuthorityRequest(handler, http.MethodGet, base, session.Secret, "", "")
	if read.Code != http.StatusOK {
		t.Fatalf("read = %d %s", read.Code, read.Body.String())
	}
	if !strings.Contains(read.Body.String(), token.ID.String()) || strings.Contains(read.Body.String(), token.Secret) {
		t.Fatalf("read body missing token or leaked secret: %s", read.Body.String())
	}
	if denied := intakeAuthorityRequest(handler, http.MethodGet, base, otherSession.Secret, "", ""); denied.Code != http.StatusForbidden {
		t.Fatalf("outsider read = %d %s", denied.Code, denied.Body.String())
	}
	if anon := intakeAuthorityRequest(handler, http.MethodGet, base, "", "", ""); anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon read = %d", anon.Code)
	}
	// No CSRF blocks the mutation.
	body, _ := json.Marshal(map[string]string{"tokenId": token.ID.String()})
	if blocked := intakeAuthorityRequest(handler, http.MethodPost, base+"/save", session.Secret, "", string(body)); blocked.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF = %d %s", blocked.Code, blocked.Body.String())
	}
	// Limited token (no clients:read) rejected and nothing persisted.
	body, _ = json.Marshal(map[string]string{"tokenId": limited.ID.String()})
	if rejected := intakeAuthorityRequest(handler, http.MethodPost, base+"/save", session.Secret, session.CSRFSecret, string(body)); rejected.Code != http.StatusUnprocessableEntity {
		t.Fatalf("limited token = %d %s", rejected.Code, rejected.Body.String())
	}
	// Valid token persists and read-back reports it current.
	body, _ = json.Marshal(map[string]string{"tokenId": token.ID.String()})
	saved := intakeAuthorityRequest(handler, http.MethodPost, base+"/save", session.Secret, session.CSRFSecret, string(body))
	if saved.Code != http.StatusOK || !strings.Contains(saved.Body.String(), fmt.Sprintf(`"currentTokenId":"%s"`, token.ID.String())) {
		t.Fatalf("save = %d %s", saved.Code, saved.Body.String())
	}
	var stored identity.APITokenID
	if err := db.QueryRow(`SELECT token_id FROM workspace_intake_email_authority WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&stored); err != nil || stored != token.ID {
		t.Fatalf("stored token = %v %v", stored, err)
	}
	// Clear removes it.
	cleared := intakeAuthorityRequest(handler, http.MethodPost, base+"/clear", session.Secret, session.CSRFSecret, `{}`)
	if cleared.Code != http.StatusOK || !strings.Contains(cleared.Body.String(), `"currentTokenId":""`) {
		t.Fatalf("clear = %d %s", cleared.Code, cleared.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM workspace_intake_email_authority WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("after clear count = %d %v", count, err)
	}
	// Without the intake service the operation is unavailable (404), like legacy.
	noIntake := New(service, "service-secret", "https://app.example")
	if missing := intakeAuthorityRequest(noIntake, http.MethodGet, base, session.Secret, "", ""); missing.Code != http.StatusNotFound {
		t.Fatalf("unavailable = %d %s", missing.Code, missing.Body.String())
	}
}
