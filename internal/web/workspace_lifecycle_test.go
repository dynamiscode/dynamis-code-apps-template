package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func lifecycleManagedWorkspace(t *testing.T, env clientsTestEnv) {
	t.Helper()
	var manager identity.WorkspaceID
	if err := env.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Manager', 'now') RETURNING id`).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, 'now')`, env.workspaceID, manager); err != nil {
		t.Fatal(err)
	}
}

func lifecycleReview(t *testing.T, env clientsTestEnv) string {
	t.Helper()
	ctx := context.Background()
	actor, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := env.auth.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	return preview.ConsequenceToken
}

func TestWorkspaceLifecycleConfirmationAndRecovery(t *testing.T) {
	env := newClientsTestEnv(t)
	lifecycleManagedWorkspace(t, env)
	path := "/workspaces/" + env.workspaceID.String() + "/settings/deletion"
	token := lifecycleReview(t, env)
	for _, action := range []string{"delete", "schedule"} {
		form := url.Values{"csrf": {env.csrf}, "action": {action}, "consequence_token": {token}, "date": {"2100-01-01T00:00"}}
		response := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Check the confirmation") {
			t.Fatalf("%s without confirmation = %d: %s", action, response.Code, response.Body.String())
		}
	}
	if _, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.WorkspaceRead); err != nil {
		t.Fatalf("unconfirmed deletion removed access: %v", err)
	}
	badCSRF := request(env.routes, http.MethodPost, path, url.Values{"csrf": {"wrong"}, "action": {"delete"}, "confirm": {"yes"}, "consequence_token": {token}}, env.cookies, nil)
	if badCSRF.Code != http.StatusForbidden {
		t.Fatalf("deletion with invalid CSRF = %d", badCSRF.Code)
	}
	scheduled := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "action": {"schedule"}, "confirm": {"yes"}, "date": {"2100-01-01T00:00"}, "consequence_token": {token}}, env.cookies, nil)
	if scheduled.Code != http.StatusSeeOther || scheduled.Header().Get("Location") != path {
		t.Fatalf("schedule = %d, location %q", scheduled.Code, scheduled.Header().Get("Location"))
	}
	cancelled := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "action": {"cancel"}}, env.cookies, nil)
	if cancelled.Code != http.StatusSeeOther || cancelled.Header().Get("Location") != path {
		t.Fatalf("cancel schedule = %d, location %q", cancelled.Code, cancelled.Header().Get("Location"))
	}
	token = lifecycleReview(t, env)
	form := url.Values{"csrf": {env.csrf}, "action": {"delete"}, "confirm": {"yes"}, "consequence_token": {token}}
	deleted := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if deleted.Code != http.StatusSeeOther || deleted.Header().Get("Location") != "/recoverable-workspaces" {
		t.Fatalf("delete = %d, location %q", deleted.Code, deleted.Header().Get("Location"))
	}
	page := request(env.routes, http.MethodGet, "/recoverable-workspaces", nil, env.cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Clients") || !strings.Contains(page.Body.String(), `href="/?workspaces=1"`) {
		t.Fatalf("recovery page = %d: %s", page.Code, page.Body.String())
	}
	restorePath := "/recoverable-workspaces/" + env.workspaceID.String()
	denied := request(env.routes, http.MethodPost, restorePath, url.Values{"csrf": {env.viewerCSRF}}, env.viewerCookies, nil)
	if denied.Code != http.StatusNotFound {
		t.Fatalf("non-owner restore = %d", denied.Code)
	}
	restored := request(env.routes, http.MethodPost, restorePath, url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if restored.Code != http.StatusSeeOther || restored.Header().Get("Location") != "/?workspaces=1" {
		t.Fatalf("restore = %d, location %q", restored.Code, restored.Header().Get("Location"))
	}
	if _, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.WorkspaceRead); err != nil {
		t.Fatalf("restored workspace access: %v", err)
	}
}

func TestWorkspaceLifecycleRestrictionsAndFailedRestore(t *testing.T) {
	env := newClientsTestEnv(t)
	path := "/workspaces/" + env.workspaceID.String() + "/settings/deletion"
	root := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
	if root.Code != http.StatusOK || !strings.Contains(root.Body.String(), "Unmanaged root workspaces cannot be deleted") || strings.Contains(root.Body.String(), `name="confirm"`) {
		t.Fatalf("root deletion page = %d: %s", root.Code, root.Body.String())
	}
	lifecycleManagedWorkspace(t, env)
	denied := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("non-owner deletion page = %d", denied.Code)
	}
	token := lifecycleReview(t, env)
	if _, err := env.db.Exec(`UPDATE workspaces SET name = 'Changed' WHERE id = ?`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {env.csrf}, "action": {"delete"}, "confirm": {"yes"}, "consequence_token": {token}}
	stale := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), "The consequences changed") {
		t.Fatalf("stale deletion review = %d: %s", stale.Code, stale.Body.String())
	}
	form.Set("consequence_token", lifecycleReview(t, env))
	deleted := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if deleted.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d: %s", deleted.Code, deleted.Body.String())
	}
	if _, err := env.db.Exec(`UPDATE managed_workspace_deletions SET recovery_deadline = ? WHERE workspace_id = ?`, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), env.workspaceID); err != nil {
		t.Fatal(err)
	}
	restorePath := "/recoverable-workspaces/" + env.workspaceID.String()
	failed := request(env.routes, http.MethodPost, restorePath, url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), "The recovery period has ended") || !strings.Contains(failed.Body.String(), `href="/?workspaces=1"`) {
		t.Fatalf("expired restore = %d: %s", failed.Code, failed.Body.String())
	}
	if _, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.WorkspaceRead); err == nil {
		t.Fatal("expired restore granted workspace access")
	}
}
