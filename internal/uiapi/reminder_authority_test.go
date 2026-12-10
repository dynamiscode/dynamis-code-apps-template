package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type fakeReminderAuthority struct {
	status catalogclients.ReminderStatus
	saved  []identity.APITokenID
	err    error
}

func (f *fakeReminderAuthority) SetReminderAuthority(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ identity.UserID, token identity.APITokenID) error {
	if f.err != nil {
		return f.err
	}
	f.saved = append(f.saved, token)
	if token == 0 {
		f.status = catalogclients.ReminderStatus{}
	} else {
		f.status = catalogclients.ReminderStatus{Configured: true, Enabled: true}
	}
	return nil
}

func (f *fakeReminderAuthority) ReminderStatus(context.Context, identity.Principal, identity.WorkspaceID) (catalogclients.ReminderStatus, error) {
	return f.status, nil
}

type reminderAuthorityTestTokenJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type reminderAuthorityTestContextJSON struct {
	WorkspaceID      int64                            `json:"workspaceId"`
	Status           string                           `json:"status"`
	FailedDeliveries bool                             `json:"failedDeliveries"`
	Tokens           []reminderAuthorityTestTokenJSON `json:"tokens"`
}

func TestReminderAuthorityEditorLifecycle(t *testing.T) {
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
	good, err := service.CreateAPIToken(ctx, principal, "reminder token", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := service.CreateAPIToken(ctx, principal, "revoked token", []identity.Permission{"bookings:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RevokeAPIToken(ctx, principal, revoked.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	expired, err := service.CreateAPIToken(ctx, principal, "expired token", []identity.Permission{"bookings:read"}, &future, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano), expired.ID); err != nil {
		t.Fatal(err)
	}

	fake := &fakeReminderAuthority{}
	handler := New(service, "service-secret", "https://app.example", WithReminderAuthority(fake))
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + strconv.FormatInt(int64(owner.WorkspaceID), 10) + "/settings/reminder-authority"
	do := func(method string, sess identity.NewSession, csrf, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, prefix+path, strings.NewReader(body))
		} else {
			req = httptest.NewRequest(method, prefix+path, nil)
		}
		req.Header.Set("Authorization", "Bearer service-secret")
		if sess.Secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: sess.Secret})
		}
		if method != http.MethodGet {
			req.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}
	getContext := func() reminderAuthorityTestContextJSON {
		t.Helper()
		response := do(http.MethodGet, session, "", "")
		if response.Code != http.StatusOK {
			t.Fatalf("GET status = %d: %s", response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), good.Secret) {
			t.Fatal("token secret leaked in context")
		}
		var out reminderAuthorityTestContextJSON
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// Disabled initially; only the active own token is offered.
	contextNow := getContext()
	if contextNow.Status != "disabled" || contextNow.FailedDeliveries {
		t.Fatalf("initial context: %+v", contextNow)
	}
	if len(contextNow.Tokens) != 1 || contextNow.Tokens[0].ID != good.ID.String() || contextNow.Tokens[0].Name != "reminder token" {
		t.Fatalf("active tokens only: %+v", contextNow.Tokens)
	}

	// Save persists through the service; a fresh read reports enabled.
	response := do(http.MethodPost, session, session.CSRFSecret, `{"action":"save","tokenId":"`+good.ID.String()+`"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("save status = %d: %s", response.Code, response.Body.String())
	}
	if len(fake.saved) != 1 || fake.saved[0] != good.ID {
		t.Fatalf("saved tokens: %v", fake.saved)
	}
	if again := getContext(); again.Status != "enabled" {
		t.Fatalf("after save status = %q", again.Status)
	}

	// Malformed and service-rejected tokens are field-level 422s.
	response = do(http.MethodPost, session, session.CSRFSecret, `{"action":"save","tokenId":"bogus"}`)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "reminder-token-invalid") {
		t.Fatalf("malformed token: %d %s", response.Code, response.Body.String())
	}
	fake.err = identity.ErrForbidden
	response = do(http.MethodPost, session, session.CSRFSecret, `{"action":"save","tokenId":"`+good.ID.String()+`"}`)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "reminder-token-invalid") {
		t.Fatalf("rejected token: %d %s", response.Code, response.Body.String())
	}
	fake.err = nil

	// Clear removes the designation.
	response = do(http.MethodPost, session, session.CSRFSecret, `{"action":"clear"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("clear status = %d: %s", response.Code, response.Body.String())
	}
	if fake.saved[len(fake.saved)-1] != 0 {
		t.Fatalf("clear saved: %v", fake.saved)
	}
	if again := getContext(); again.Status != "disabled" {
		t.Fatalf("after clear status = %q", again.Status)
	}

	// Unknown action is a 400.
	response = do(http.MethodPost, session, session.CSRFSecret, `{"action":"retry"}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("unknown action status = %d: %s", response.Code, response.Body.String())
	}

	// Mutation needs CSRF and a session.
	if response := do(http.MethodPost, session, "", `{"action":"clear"}`); response.Code != http.StatusForbidden {
		t.Fatalf("no CSRF status = %d: %s", response.Code, response.Body.String())
	}
	if response := do(http.MethodGet, identity.NewSession{}, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed out status = %d: %s", response.Code, response.Body.String())
	}

	// Read-only member is denied on both read and mutation.
	readerID := insertGeneralUser(t, db, owner.WorkspaceID, "reader@example.com", "reminder-reader", []identity.Permission{identity.WorkspaceRead})
	readerSession, err := service.CreateSession(ctx, readerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := do(http.MethodGet, readerSession, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("reader GET status = %d: %s", response.Code, response.Body.String())
	}
	if response := do(http.MethodPost, readerSession, readerSession.CSRFSecret, `{"action":"clear"}`); response.Code != http.StatusForbidden {
		t.Fatalf("reader POST status = %d: %s", response.Code, response.Body.String())
	}

	// Without the scheduling service the route stays unavailable (404).
	plain := New(service, "service-secret", "https://app.example")
	req := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	req.Header.Set("Authorization", "Bearer service-secret")
	req.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	recorder := httptest.NewRecorder()
	plain.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("unavailable status = %d: %s", recorder.Code, recorder.Body.String())
	}
}
