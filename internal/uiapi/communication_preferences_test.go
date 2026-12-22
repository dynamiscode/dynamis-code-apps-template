package uiapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestCommunicationPreferencesUIAuthorizationAndConflict(t *testing.T) {
	f := newClientDetailFixture(t)
	path := fmt.Sprintf("/workspaces/%d/clients/%s/communication-preferences", f.owner.WorkspaceID, f.client.ID.String())
	body := `{"purpose":"promotional","decision":"granted","source":"Staff conversation","policyVersion":"v1","wording":"May we email you?","expectedVersion":0}`
	if response := f.request(http.MethodGet, path, "", f.reader, ""); response.Code != http.StatusForbidden {
		t.Fatalf("reader without preference grant: %d %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, path, "", f.stranger, ""); response.Code != http.StatusNotFound {
		t.Fatalf("non-member: %d %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPost, path, body, f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf: %d %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPost, path, body, f.secret, f.csrf); response.Code != http.StatusOK {
		t.Fatalf("record: %d %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPost, path, body, f.secret, f.csrf); response.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale draft: %d %s", response.Code, response.Body.String())
	}
	response := f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"decision":"granted"`) || !strings.Contains(response.Body.String(), `"source":"Staff conversation"`) {
		t.Fatalf("saved preference: %d %s", response.Code, response.Body.String())
	}
}
func TestCommunicationDispatchesUIAuthorizationAndHistory(t *testing.T) {
	f := newClientDetailFixture(t)
	stamp := "2026-01-01T00:00:00.000000000Z"
	if _, err := f.db.Exec(`INSERT INTO client_email_dispatches (workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version, request_key, recipient_address, grant_version, status, attempt_count, idempotency_key, request_hash, token_key_version, provider_message_id, last_error, created_at, updated_at) VALUES (?, ?, 'operational', 'email', 'client-message', 'test', 1, 'v1', 'ui-dispatch-1', 'ada@example.com', 1, 'accepted', 1, 'client-email/secret-key', 'hash-secret', 0, 'msg-1', '', ?, ?)`, f.owner.WorkspaceID, f.client.ID, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/workspaces/%d/clients/%s/communication-dispatches", f.owner.WorkspaceID, f.client.ID.String())
	if response := f.request(http.MethodGet, path, "", f.reader, ""); response.Code != http.StatusForbidden {
		t.Fatalf("reader without preference read: %d %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, path, "", f.stranger, ""); response.Code != http.StatusNotFound {
		t.Fatalf("non-member dispatch history: %d %s", response.Code, response.Body.String())
	}
	response := f.request(http.MethodGet, path+"?page=1", "", f.secret, "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"accepted"`) || !strings.Contains(response.Body.String(), `"providerMessageId":"msg-1"`) {
		t.Fatalf("owner dispatch history: %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "client-email/secret-key") || strings.Contains(response.Body.String(), "hash-secret") {
		t.Fatalf("dispatch history leaked internal keys: %s", response.Body.String())
	}
	if response := f.request(http.MethodGet, path+"?page=bad", "", f.secret, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid dispatch page: %d %s", response.Code, response.Body.String())
	}
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, `[{"Permission":"clients:read"},{"Permission":"communication_preferences:read"}]`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if response := f.request(http.MethodGet, path, "", f.reader, ""); response.Code != http.StatusOK {
		t.Fatalf("authorized preference reader: %d %s", response.Code, response.Body.String())
	}
}
