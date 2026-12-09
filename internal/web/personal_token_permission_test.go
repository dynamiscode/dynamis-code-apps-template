package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestPersonalTokenCreateRejectsLostScope(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	ownerPrincipal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceRead)
	other, err := auth.CreateAPIToken(ctx, ownerPrincipal, "other user's token", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	member := writeOnlySession(t, auth, owner, identity.WorkspaceRead)
	cookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/tokens"
	page := request(h.Routes(), http.MethodGet, path, nil, cookies, nil)
	_, offered := tokenScopeInputs(t, page.Body.String())["workspace:read"]
	if page.Code != http.StatusOK || !offered {
		t.Fatalf("initial token page = %d, workspace:read unavailable", page.Code)
	}
	if _, err := db.Exec(`DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id IN (SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?)`, workspace, workspace, member.UserID); err != nil {
		t.Fatal(err)
	}
	response := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {member.CSRFSecret}, "action": {"create"}, "name": {"denied token"}, "scope": {"workspace:read"}}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, "The token could not be created.") || strings.Contains(body, "Copy this token now") || strings.Contains(body, other.Secret) || strings.Contains(body, "other user's token") {
		t.Fatalf("create after scope loss = %d, cache %q or unsafe response", response.Code, response.Header().Get("Cache-Control"))
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM api_tokens WHERE user_id = ? AND workspace_id = ?`, member.UserID, workspace).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tokens created after scope loss = %d, error %v", count, err)
	}
}

func TestPersonalTokenSessionRevokedDuringCreateHidesReadback(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	ownerPrincipal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceRead)
	other, err := auth.CreateAPIToken(ctx, ownerPrincipal, "unrelated token", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	member := writeOnlySession(t, auth, owner, identity.WorkspaceRead)
	cookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	if _, err := db.Exec(`CREATE TRIGGER revoke_token_session AFTER INSERT ON api_tokens BEGIN UPDATE sessions SET revoked_at = '2020-01-01T00:00:00Z' WHERE user_id = NEW.user_id; END`); err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspace.String() + "/settings/tokens"
	response := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {member.CSRFSecret}, "action": {"create"}, "name": {"session revoked"}, "scope": {"workspace:read"}}, cookies, nil)
	var count int
	var hash string
	if err := db.QueryRow(`SELECT count(*), COALESCE(max(secret_hash), '') FROM api_tokens WHERE user_id = ? AND workspace_id = ?`, member.UserID, workspace).Scan(&count, &hash); err != nil || count != 1 {
		t.Fatalf("created token count = %d, error %v", count, err)
	}
	body := response.Body.String()
	if response.Code != http.StatusInternalServerError || response.Header().Get("Cache-Control") != "no-store" || strings.Contains(body, "Copy this token now") || strings.Contains(body, other.Secret) || strings.Contains(body, "unrelated token") {
		t.Fatalf("readback after session revocation = %d, cache %q or unsafe response", response.Code, response.Header().Get("Cache-Control"))
	}
	for _, candidate := range regexp.MustCompile(`[A-Za-z0-9_-]{43}`).FindAllString(body, -1) {
		if identity.SecretHash(candidate) == hash {
			t.Fatal("readback exposed the new token after session revocation")
		}
	}
}

func TestPersonalTokenReadbackFailureOnlyShowsNewSecret(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceRead)
	previous, err := auth.CreateAPIToken(ctx, principal, "previous token", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	member := writeOnlySession(t, auth, owner, identity.WorkspaceRead)
	memberPrincipal := mustPrincipal(t, auth, member.UserID, workspace, identity.WorkspaceRead)
	other, err := auth.CreateAPIToken(ctx, memberPrincipal, "other member token", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var createdAt string
	if err := db.QueryRow(`SELECT created_at FROM api_tokens WHERE id = ?`, previous.ID).Scan(&createdAt); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_personal_token_readback AFTER INSERT ON api_tokens BEGIN UPDATE api_tokens SET created_at = 'invalid' WHERE user_id = NEW.user_id AND id <> NEW.id; END`); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/tokens"
	response := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"create"}, "name": {"new token"}, "scope": {"workspace:read"}}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, "details could not be loaded") || strings.Contains(body, previous.Secret) || strings.Contains(body, other.Secret) || strings.Contains(body, "previous token") || strings.Contains(body, "other member token") {
		t.Fatalf("failed readback = %d, cache %q or unsafe response", response.Code, response.Header().Get("Cache-Control"))
	}
	secret := extractAPITokenSecret(t, body)
	if strings.Count(body, secret) != 1 {
		t.Fatal("new token secret was not shown exactly once")
	}
	if _, err := auth.AuthenticateAPIToken(ctx, secret, identity.WorkspaceRead, identity.AuditContext{}); err != nil {
		t.Fatalf("new token does not authenticate: %v", err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET created_at = ? WHERE id = ?`, createdAt, previous.ID); err != nil {
		t.Fatal(err)
	}
	page := request(h.Routes(), http.MethodGet, path, nil, cookies, nil)
	body = page.Body.String()
	if page.Code != http.StatusOK || page.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, "new token") || strings.Contains(body, secret) || strings.Contains(body, previous.Secret) || strings.Contains(body, other.Secret) || strings.Contains(body, "other member token") {
		t.Fatalf("subsequent readback = %d, cache %q or unsafe response", page.Code, page.Header().Get("Cache-Control"))
	}
}
