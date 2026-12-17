package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestWorkspaceDeletionRESTRequiresDeleteScope(t *testing.T) {
	handler, db, _, _ := testHandler(t)
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var root, child identity.WorkspaceID
	if err := db.QueryRow(`SELECT user_id, workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&user, &root); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Managed", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, child, user, now); err != nil {
		t.Fatal(err)
	}
	grants := `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":true,"delegate":true},"connections":{"exercise":true,"delegate":true}}`
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, root, now, grants); err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(context.Background(), user, child, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	issue := func(name string, scopes []identity.Permission) string {
		t.Helper()
		// workspace:delete is non-grantable and cannot be minted; seed it directly.
		token, err := service.CreateAPIToken(context.Background(), actor, name, []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		scopeValues := make([]string, len(scopes))
		for i, p := range scopes {
			scopeValues[i] = string(p)
		}
		if _, err := db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, strings.Join(scopeValues, " "), token.ID); err != nil {
			t.Fatal(err)
		}
		return token.Secret
	}
	old := issue("existing update credential", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate})
	allowed := issue("deletion credential", []identity.Permission{identity.WorkspaceDelete})
	authorized := issue("deletion and management credential", []identity.Permission{identity.WorkspaceDelete, identity.WorkspaceUpdate})
	path := "/api/v1/workspaces/" + child.String() + "/deletion"
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPost} {
		if r := serveAuthorized(handler, method, path, `{"at":"2030-01-02T03:04:05Z","consequenceToken":"x"}`, old, nil); r.Code != http.StatusForbidden {
			t.Fatalf("existing update token %s: %d %s", method, r.Code, r.Body.String())
		}
	}
	preview := serveAuthorized(handler, http.MethodGet, path, "", allowed, nil)
	var response struct {
		ConsequenceToken string `json:"consequenceToken"`
		DirectChildren   []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"directChildren"`
		ControlDetails []struct {
			WorkspaceName string `json:"workspaceName"`
			Kind          string `json:"kind"`
			Resource      string `json:"resource"`
			Value         string `json:"value"`
			Source        string `json:"source"`
			Effect        string `json:"effect"`
		} `json:"controlDetails"`
	}
	if preview.Code != http.StatusOK || json.Unmarshal(preview.Body.Bytes(), &response) != nil || response.ConsequenceToken == "" {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	if len(response.DirectChildren) != 0 || response.ControlDetails == nil {
		t.Fatalf("empty child preview: %s", preview.Body.String())
	}
	foundAuthority := false
	for _, detail := range response.ControlDetails {
		if detail.WorkspaceName == "Managed" && detail.Kind == "authority" && detail.Resource == "limits" && detail.Source != "" && detail.Effect == "unavailable" {
			foundAuthority = true
		}
	}
	if !foundAuthority {
		t.Fatalf("missing authority consequence: %s", preview.Body.String())
	}
	var grandchild identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Promoted", now).Scan(&grandchild); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, grandchild, user, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, grandchild, child, now, grants); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'sender@example.com', '', 'localhost', 25, '', 'secret-ciphertext', 1, '', 0, '', ?, ?)`, grandchild, child, now, now); err != nil {
		t.Fatal(err)
	}
	stale := serveAuthorized(handler, http.MethodPost, path, fmt.Sprintf(`{"consequenceToken":%q}`, response.ConsequenceToken), allowed, nil)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale preview: %d %s", stale.Code, stale.Body.String())
	}
	restricted := serveAuthorized(handler, http.MethodGet, path, "", allowed, nil)
	if restricted.Code != http.StatusOK || strings.Contains(restricted.Body.String(), "sender@example.com") {
		t.Fatalf("delete-only preview disclosed child connection: %d %s", restricted.Code, restricted.Body.String())
	}
	preview = serveAuthorized(handler, http.MethodGet, path, "", authorized, nil)
	if preview.Code != http.StatusOK || json.Unmarshal(preview.Body.Bytes(), &response) != nil || len(response.DirectChildren) != 1 || response.DirectChildren[0].Name != "Promoted" {
		t.Fatalf("updated preview: %d %s", preview.Code, preview.Body.String())
	}
	foundFallback, foundRemoved := false, false
	for _, detail := range response.ControlDetails {
		if detail.WorkspaceName == "Promoted" && detail.Kind == "connections" && detail.Resource == "instance_default" && detail.Effect == "fallback" && detail.Value == "" {
			foundFallback = true
		}
		if detail.WorkspaceName == "Promoted" && detail.Kind == "connections" && detail.Resource == "smtp" && detail.Effect == "removed" && detail.Value == "sender@example.com" {
			foundRemoved = true
		}
	}
	if !foundFallback || !foundRemoved || strings.Contains(preview.Body.String(), "secret-ciphertext") {
		t.Fatalf("connection fallback disclosure: %s", preview.Body.String())
	}
	checkSender := func(want string) {
		t.Helper()
		preview = serveAuthorized(handler, http.MethodGet, path, "", authorized, nil)
		if preview.Code != http.StatusOK || json.Unmarshal(preview.Body.Bytes(), &response) != nil {
			t.Fatalf("sender preview: %d %s", preview.Code, preview.Body.String())
		}
		for _, detail := range response.ControlDetails {
			if detail.WorkspaceName == "Promoted" && detail.Kind == "connections" && detail.Resource == "smtp" && detail.Value == want && detail.Effect == "retained" {
				return
			}
		}
		t.Fatalf("missing surviving sender %s: %s", want, preview.Body.String())
	}
	if _, err := db.Exec(`INSERT INTO workspace_email_settings (workspace_id, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, created_at, updated_at) VALUES (?, 'local@example.com', '', 'localhost', 25, '', '', 0, ?, ?)`, grandchild, now, now); err != nil {
		t.Fatal(err)
	}
	checkSender("local@example.com")
	if _, err := db.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'inherited@example.com', '', 'localhost', 25, '', '', 0, '', 0, '', ?, ?)`, grandchild, root, now, now); err != nil {
		t.Fatal(err)
	}
	checkSender("inherited@example.com")
	at := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if r := serveAuthorized(handler, http.MethodPut, path, fmt.Sprintf(`{"at":%q,"consequenceToken":%q}`, at, response.ConsequenceToken), authorized, nil); r.Code != http.StatusNoContent {
		t.Fatalf("schedule: %d %s", r.Code, r.Body.String())
	}
	if r := serveAuthorized(handler, http.MethodDelete, path, "", authorized, nil); r.Code != http.StatusNoContent {
		t.Fatalf("cancel: %d %s", r.Code, r.Body.String())
	}
	preview = serveAuthorized(handler, http.MethodGet, path, "", authorized, nil)
	if preview.Code != http.StatusOK || json.Unmarshal(preview.Body.Bytes(), &response) != nil || response.ConsequenceToken == "" {
		t.Fatalf("preview after cancel: %d %s", preview.Code, preview.Body.String())
	}
	if r := serveAuthorized(handler, http.MethodPost, path, fmt.Sprintf(`{"consequenceToken":%q}`, response.ConsequenceToken), authorized, nil); r.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.Code, r.Body.String())
	}
}
