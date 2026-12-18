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
