package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestReceivableRESTMoneyAndCSRF(t *testing.T) {
	ctx := context.Background()
	auth, db := testIdentity(t)
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receivable@example.com", Password: "long-enough-password", WorkspaceName: "Receivables"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var client int64
	if err := db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Client', 1, ?, ?) RETURNING id`, owner.WorkspaceID, now, now).Scan(&client); err != nil {
		t.Fatal(err)
	}
	handler := New(auth, "service-secret", "https://app.example", WithReceivables(finance.NewService(db, auth)))
	path := fmt.Sprintf("%s/workspaces/%d/finance/receivables", prefix, owner.WorkspaceID)
	body := fmt.Sprintf(`{"clientId":%d,"amount":"12.34","currency":"USD","issueOn":"2026-01-01","dueOn":"2026-01-02","reason":"Historical agreement","operationKey":"rest-create"}`, client)
	send := func(method, path, body, csrf string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer service-secret")
		request.Header.Set("Origin", "https://app.example")
		request.Header.Set("X-CSRF-Token", csrf)
		request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := send("POST", path, body, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d", response.Code)
	}
	if response := send("POST", path, body, session.CSRFSecret); response.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", response.Code, response.Body.String())
	}
	if response := send("GET", path+"?asOf=2026-01-03", "", ""); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "12.34") || !strings.Contains(response.Body.String(), "overdue") {
		t.Fatalf("list: %d %s", response.Code, response.Body.String())
	}
	invalid := strings.Replace(strings.Replace(body, "12.34", "12.345", 1), "rest-create", "invalid-create", 1)
	if response := send("POST", path, invalid, session.CSRFSecret); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("precision: %d %s", response.Code, response.Body.String())
	}
}
