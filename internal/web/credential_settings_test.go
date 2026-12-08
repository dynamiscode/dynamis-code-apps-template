package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestPersonalTokenSecretSurvivesReadbackFailure(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	if _, err := db.Exec(`CREATE TRIGGER token_readback_failure AFTER INSERT ON api_tokens BEGIN UPDATE api_tokens SET created_at = 'invalid' WHERE id = NEW.id; END`); err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspace.String() + "/settings/tokens"
	response := request(raw.Routes(), http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"create"}, "name": {"readback"}, "scope": {"workspace:read"}}, cookies, nil)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), "details could not be loaded") {
		t.Fatalf("token readback failure status = %d", response.Code)
	}
	secret := extractAPITokenSecret(t, response.Body.String())
	if strings.Count(response.Body.String(), secret) != 1 {
		t.Fatal("token secret was not rendered exactly once")
	}
	page := request(raw.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusInternalServerError || strings.Contains(page.Body.String(), secret) {
		t.Fatalf("token readback GET status = %d", page.Code)
	}
}

func TestSCIMSecretSurvivesReadbackFailure(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	if _, err := db.Exec(`DROP TABLE scim_workspace_settings`); err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspace.String() + "/settings/provisioning"
	response := request(raw.Routes(), http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"create"}}, cookies, nil)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), "details could not be loaded") {
		t.Fatalf("SCIM readback failure status = %d", response.Code)
	}
	secret := extractSCIMSecret(t, response.Body.String())
	if strings.Count(response.Body.String(), secret) != 1 {
		t.Fatal("SCIM secret was not rendered exactly once")
	}
	if _, err := auth.AuthenticateSCIMToken(context.Background(), secret, workspace); err != nil {
		t.Fatal("SCIM secret does not authenticate")
	}
	page := request(raw.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusInternalServerError || strings.Contains(page.Body.String(), secret) {
		t.Fatalf("SCIM readback GET status = %d", page.Code)
	}
}

func TestSCIMMutationFailuresDoNotExposeSecrets(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.SCIMManage)
	credential, err := auth.CreateSCIMToken(ctx, principal, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/provisioning"
	if _, err := db.Exec(`CREATE TRIGGER scim_revoke_failure BEFORE UPDATE OF revoked_at ON scim_tokens BEGIN SELECT RAISE(ABORT, 'private scim failure'); END`); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"create", "revoke"} {
		response := request(raw.Routes(), http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {action}}, cookies, nil)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "The SCIM credential could not be "+map[string]string{"create": "created", "revoke": "revoked"}[action]) || strings.Contains(response.Body.String(), "private scim failure") || strings.Contains(response.Body.String(), credential.Secret) {
			t.Fatalf("SCIM %s failure status = %d or unsafe response", action, response.Code)
		}
		if _, err := auth.AuthenticateSCIMToken(ctx, credential.Secret, workspace); err != nil {
			t.Fatalf("SCIM %s failure invalidated existing credential", action)
		}
	}
}
