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

func TestSCIMDeniedMutationsDoNotChangeCredentialOrSettings(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.SCIMManage)
	credential, err := auth.CreateSCIMToken(ctx, principal, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	member := writeOnlySession(t, auth, owner, identity.WorkspaceRead)
	cookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/provisioning"
	for _, action := range []string{"create", "revoke", "default_role"} {
		t.Run(action, func(t *testing.T) {
			response := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {member.CSRFSecret}, "action": {action}, "role_id": {"private-role"}}, cookies, nil)
			body := response.Body.String()
			if response.Code != http.StatusForbidden || strings.Contains(body, credential.Secret) || strings.Contains(body, "private-role") || strings.Contains(body, "scim-default-role-heading") {
				t.Fatalf("denied %s: status %d or confidential data exposed", action, response.Code)
			}
			if _, err := auth.AuthenticateSCIMToken(ctx, credential.Secret, workspace); err != nil {
				t.Fatalf("denied %s changed active credential: %v", action, err)
			}
			var tokens, settings int
			if err := db.QueryRow(`SELECT count(*) FROM scim_tokens WHERE workspace_id = ?`, workspace).Scan(&tokens); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT count(*) FROM scim_workspace_settings WHERE workspace_id = ?`, workspace).Scan(&settings); err != nil {
				t.Fatal(err)
			}
			if tokens != 1 || settings != 0 {
				t.Fatalf("denied %s wrote credentials or settings: %d, %d", action, tokens, settings)
			}
		})
	}
}

func TestSCIMPermissionLossBeforeRetry(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.SCIMManage)
	credential, err := auth.CreateSCIMToken(ctx, principal, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	member := writeOnlySession(t, auth, owner, identity.SCIMManage)
	cookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/provisioning"
	if _, err := db.Exec(`CREATE TRIGGER fail_scim_retry BEFORE INSERT ON scim_tokens BEGIN SELECT RAISE(ABORT, 'private credential failure'); END`); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {member.CSRFSecret}, "action": {"create"}}
	failed := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
	if failed.Code != http.StatusUnprocessableEntity || strings.Contains(failed.Body.String(), "private credential failure") || strings.Contains(failed.Body.String(), credential.Secret) {
		t.Fatalf("failed create: status %d or confidential data exposed", failed.Code)
	}
	if _, err := db.Exec(`DROP TRIGGER fail_scim_retry`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id IN (SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?)`, workspace, workspace, member.UserID); err != nil {
		t.Fatal(err)
	}
	retry := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
	if retry.Code != http.StatusForbidden || strings.Contains(retry.Body.String(), credential.Secret) || strings.Contains(retry.Body.String(), "scim-default-role-heading") {
		t.Fatalf("retry after permission loss: status %d or confidential data exposed", retry.Code)
	}
	if _, err := auth.AuthenticateSCIMToken(ctx, credential.Secret, workspace); err != nil {
		t.Fatalf("retry changed existing credential: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM scim_tokens WHERE workspace_id = ?`, workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("credential count after retry = %d, error %v", count, err)
	}
}

func TestSCIMPermissionLossDuringCreateHidesReadback(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	member := writeOnlySession(t, auth, owner, identity.SCIMManage)
	cookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	if _, err := db.Exec(`CREATE TRIGGER lose_scim_permission AFTER INSERT ON scim_tokens BEGIN DELETE FROM workspace_role_assignments WHERE workspace_id = NEW.workspace_id AND member_id IN (SELECT id FROM workspace_members WHERE workspace_id = NEW.workspace_id AND user_id = NEW.created_by_user_id); END`); err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspace.String() + "/settings/provisioning"
	response := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {member.CSRFSecret}, "action": {"create"}}, cookies, nil)
	var hash string
	var count int
	if err := db.QueryRow(`SELECT count(*), COALESCE(max(secret_hash), '') FROM scim_tokens WHERE workspace_id = ?`, workspace).Scan(&count, &hash); err != nil || count != 1 {
		t.Fatalf("created credential count = %d, error %v", count, err)
	}
	body := response.Body.String()
	if response.Code != http.StatusInternalServerError || strings.Contains(body, "scim-default-role-heading") || strings.Contains(body, "Copy this credential now") {
		t.Fatalf("readback after permission loss: status %d or confidential data exposed", response.Code)
	}
	for _, candidate := range regexp.MustCompile(`[A-Za-z0-9_-]{43}`).FindAllString(body, -1) {
		if identity.SecretHash(candidate) == hash {
			t.Fatal("readback exposed the newly created secret")
		}
	}
	retry := request(h.Routes(), http.MethodPost, path, url.Values{"csrf": {member.CSRFSecret}, "action": {"create"}}, cookies, nil)
	if retry.Code != http.StatusForbidden {
		t.Fatalf("retry after permission loss = %d", retry.Code)
	}
	if err := db.QueryRow(`SELECT count(*) FROM scim_tokens WHERE workspace_id = ?`, workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("credential count after retry = %d, error %v", count, err)
	}
}
