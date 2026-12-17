package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestWorkspaceLifecycleBearerScope(t *testing.T) {
	handler, db, workspace, _ := testHandler(t)
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var workspaceID identity.WorkspaceID
	if err := db.QueryRow(`SELECT user_id, workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&user, &workspaceID); err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(context.Background(), user, workspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	readOnly, err := service.CreateAPIToken(context.Background(), actor, "read only", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	deleteToken, err := service.CreateAPIToken(context.Background(), actor, "delete", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, string(identity.WorkspaceDelete), deleteToken.ID); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + workspace + "/deletion"
	if r := serveAuthorized(handler, http.MethodGet, path, "", "", nil); r.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous preview: %d", r.Code)
	}
	if r := serveAuthorized(handler, http.MethodPut, path, `{"at":"2030-01-02T03:04:05Z","consequenceToken":"token"}`, readOnly.Secret, nil); r.Code != http.StatusForbidden {
		t.Fatalf("read-only scheduling: %d %s", r.Code, r.Body.String())
	}
	if r := serveAuthorized(handler, http.MethodPost, "/api/v1/recoverable-workspaces/"+workspace+"/restore", "", readOnly.Secret, nil); r.Code != http.StatusForbidden {
		t.Fatalf("read-only restore: %d %s", r.Code, r.Body.String())
	}
	if r := serveAuthorized(handler, http.MethodPost, path, `{"consequenceToken":"token","userId":"other"}`, deleteToken.Secret, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("untrusted identity accepted: %d %s", r.Code, r.Body.String())
	}
}
