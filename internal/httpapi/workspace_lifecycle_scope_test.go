package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, root, now); err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(context.Background(), user, child, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	issue := func(name string, scopes []identity.Permission) string {
		t.Helper()
		token, err := service.CreateAPIToken(context.Background(), actor, name, scopes, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return token.Secret
	}
	old := issue("existing update credential", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate})
	allowed := issue("deletion credential", []identity.Permission{identity.WorkspaceDelete})
	path := "/api/v1/workspaces/" + child.String() + "/deletion"
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPost} {
		if r := serveAuthorized(handler, method, path, `{"at":"2030-01-02T03:04:05Z","consequenceToken":"x"}`, old, nil); r.Code != http.StatusForbidden {
			t.Fatalf("existing update token %s: %d %s", method, r.Code, r.Body.String())
		}
	}
	preview := serveAuthorized(handler, http.MethodGet, path, "", allowed, nil)
	var response struct {
		ConsequenceToken string `json:"consequenceToken"`
	}
	if preview.Code != http.StatusOK || json.Unmarshal(preview.Body.Bytes(), &response) != nil || response.ConsequenceToken == "" {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	at := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if r := serveAuthorized(handler, http.MethodPut, path, fmt.Sprintf(`{"at":%q,"consequenceToken":%q}`, at, response.ConsequenceToken), allowed, nil); r.Code != http.StatusNoContent {
		t.Fatalf("schedule: %d %s", r.Code, r.Body.String())
	}
	if r := serveAuthorized(handler, http.MethodDelete, path, "", allowed, nil); r.Code != http.StatusNoContent {
		t.Fatalf("cancel: %d %s", r.Code, r.Body.String())
	}
	if r := serveAuthorized(handler, http.MethodPost, path, fmt.Sprintf(`{"consequenceToken":%q}`, response.ConsequenceToken), allowed, nil); r.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.Code, r.Body.String())
	}
}
