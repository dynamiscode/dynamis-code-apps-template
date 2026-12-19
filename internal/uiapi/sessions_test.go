package uiapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (f accountFixture) secondSession(t *testing.T) identity.NewSession {
	t.Helper()
	other, err := f.service.CreateSession(context.Background(), f.session.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return other
}

func listSessions(t *testing.T, f accountFixture) []any {
	t.Helper()
	response := f.request(http.MethodGet, "/account/sessions", "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["currentSessionId"] != f.session.ID {
		t.Fatalf("currentSessionId = %v, want current session %q", body["currentSessionId"], f.session.ID)
	}
	sessions, _ := body["sessions"].([]any)
	return sessions
}

func sessionIDs(sessions []any) []string {
	ids := make([]string, 0, len(sessions))
	for _, raw := range sessions {
		if session, ok := raw.(map[string]any); ok {
			if id, ok := session["id"].(string); ok {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestAccountSessionsListOwnedSessionsWithoutSecrets(t *testing.T) {
	f := newAccountFixture(t)
	other := f.secondSession(t)

	if response := f.request(http.MethodGet, "/account/sessions", "", "", false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}

	sessions := listSessions(t, f)
	ids := sessionIDs(sessions)
	if len(ids) != 2 || !containsID(ids, f.session.ID) || !containsID(ids, other.ID) {
		t.Fatalf("session ids = %v, want current and second session", ids)
	}
	for _, raw := range sessions {
		session, _ := raw.(map[string]any)
		if session["authMethod"] != "local" || session["oidcProviderId"] != nil {
			t.Fatalf("session = %v, want local auth without provider", session)
		}
		for _, key := range []string{"secret", "csrfSecret", "secretHash", "csrfHash"} {
			if _, leaked := session[key]; leaked {
				t.Fatalf("session leaks %q: %v", key, session)
			}
		}
	}
}

func TestAccountSessionsRevokeOtherRemovesRowAndKillsSession(t *testing.T) {
	f := newAccountFixture(t)
	other := f.secondSession(t)

	if response := f.request(http.MethodPost, "/account/sessions/"+other.ID+"/revoke", "", "", true); response.Code != http.StatusForbidden {
		t.Fatalf("no-CSRF revoke status = %d, want 403", response.Code)
	}

	response := f.request(http.MethodPost, "/account/sessions/"+other.ID+"/revoke", "", other.CSRFSecret, true)
	// CSRF must belong to the current session, not the target.
	if response.Code != http.StatusForbidden {
		t.Fatalf("foreign-CSRF revoke status = %d, want 403", response.Code)
	}

	response = f.request(http.MethodPost, "/account/sessions/"+other.ID+"/revoke", "", f.session.CSRFSecret, true)
	if response.Code != http.StatusOK {
		t.Fatalf("revoke status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["revokedSessionId"] != other.ID || body["currentSessionRevoked"] != false {
		t.Fatalf("revoke body = %v, want other session revoked, not current", body)
	}
	if _, err := f.service.AuthenticateSession(context.Background(), other.Secret); err == nil {
		t.Fatal("revoked session still authenticates")
	}
	if ids := sessionIDs(listSessions(t, f)); containsID(ids, other.ID) {
		t.Fatalf("revoked session still listed: %v", ids)
	}

	// Revoking again (or a session that never existed) is one generic 409.
	response = f.request(http.MethodPost, "/account/sessions/"+other.ID+"/revoke", "", f.session.CSRFSecret, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("re-revoke status = %d, want 409: %s", response.Code, response.Body.String())
	}
	if problem := decodeJSON(t, response); problem["code"] != "session-unavailable" {
		t.Fatalf("re-revoke problem = %v, want session-unavailable", problem)
	}
}

func TestAccountSessionsRevokeCurrentReportsCurrent(t *testing.T) {
	f := newAccountFixture(t)
	other := f.secondSession(t)

	response := f.request(http.MethodPost, "/account/sessions/"+f.session.ID+"/revoke", "", f.session.CSRFSecret, true)
	if response.Code != http.StatusOK {
		t.Fatalf("revoke-current status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["revokedSessionId"] != f.session.ID || body["currentSessionRevoked"] != true {
		t.Fatalf("revoke body = %v, want current session revoked", body)
	}
	if _, err := f.service.AuthenticateSession(context.Background(), f.session.Secret); err == nil {
		t.Fatal("revoked current session still authenticates")
	}
	if _, err := f.service.AuthenticateSession(context.Background(), other.Secret); err != nil {
		t.Fatalf("other session must survive current revoke: %v", err)
	}
}

func TestAccountSessionsRevokeUnknownSessionIsUnavailable(t *testing.T) {
	f := newAccountFixture(t)
	f.secondSession(t)

	// RevokeSession matches on id AND owner, so a foreign or nonexistent id is
	// the same concealed 409 the legacy page returned.
	response := f.request(http.MethodPost, "/account/sessions/no-such-session/revoke", "", f.session.CSRFSecret, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("unknown-session revoke status = %d, want 409: %s", response.Code, response.Body.String())
	}
	if problem := decodeJSON(t, response); problem["code"] != "session-unavailable" {
		t.Fatalf("unknown-session problem = %v, want session-unavailable", problem)
	}
	if ids := sessionIDs(listSessions(t, f)); len(ids) != 2 {
		t.Fatalf("sessions after failed revoke = %v, want both intact", ids)
	}
}
