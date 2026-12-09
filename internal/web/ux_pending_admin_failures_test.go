package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestAdminCredentialFailuresAndRetry(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	routes := raw.Routes()
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	base := "/workspaces/" + workspace.String() + "/settings"
	for _, tc := range []struct{ table, path, action, errorText string }{
		{"api_tokens", "/tokens", "create", "The token could not be created."},
		{"scim_tokens", "/provisioning", "create", "The SCIM credential could not be created."},
	} {
		t.Run(tc.table, func(t *testing.T) {
			if _, err := db.Exec("CREATE TRIGGER admin_failure BEFORE INSERT ON " + tc.table + " BEGIN SELECT RAISE(ABORT, 'private storage failure'); END"); err != nil {
				t.Fatal(err)
			}
			form := url.Values{"csrf": {csrf}, "action": {tc.action}, "name": {"retry token"}, "scope": {"workspace:read"}}
			failed := request(routes, http.MethodPost, base+tc.path, form, cookies, nil)
			if failed.Code != http.StatusUnprocessableEntity || !strings.Contains(failed.Body.String(), tc.errorText) || strings.Contains(failed.Body.String(), "private storage failure") {
				t.Fatalf("failed %s status = %d or incorrect error", tc.table, failed.Code)
			}
			if _, err := db.Exec("DROP TRIGGER admin_failure"); err != nil {
				t.Fatal(err)
			}
			retry := request(routes, http.MethodPost, base+tc.path, form, cookies, nil)
			if retry.Code != http.StatusOK {
				t.Fatalf("retry %s status = %d", tc.table, retry.Code)
			}
		})
	}
}

func TestAdminInvitationCreationFailuresPreserveRecovery(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	routes := raw.Routes()
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	base := "/workspaces/" + workspace.String() + "/settings"
	for _, tc := range []struct{ table, path, action, errorText string }{
		{"invitations", "/invitations", "create", "The invitation could not be created."},
		{"managed_workspace_invitations", "/managed-workspaces", "send", "The invitation could not be created."},
	} {
		t.Run(tc.table, func(t *testing.T) {
			if _, err := db.Exec("CREATE TRIGGER admin_failure BEFORE INSERT ON " + tc.table + " BEGIN SELECT RAISE(ABORT, 'private invitation failure'); END"); err != nil {
				t.Fatal(err)
			}
			form := url.Values{"csrf": {csrf}, "action": {tc.action}, "email": {"invitee@example.com"}, "role": {"admin"}}
			failed := request(routes, http.MethodPost, base+tc.path, form, cookies, nil)
			if !strings.Contains(failed.Body.String(), tc.errorText) || strings.Contains(failed.Body.String(), "private invitation failure") {
				t.Fatalf("failed %s status = %d or incorrect error", tc.table, failed.Code)
			}
			if _, err := db.Exec("DROP TRIGGER admin_failure"); err != nil {
				t.Fatal(err)
			}
			retry := request(routes, http.MethodPost, base+tc.path, form, cookies, nil)
			if retry.Code != http.StatusOK {
				t.Fatalf("retry %s status = %d", tc.table, retry.Code)
			}
		})
	}
}

func TestAdminExportFailureIsRedactedAndCanRetry(t *testing.T) {
	raw, auth, workspace, owner, _ := testWebWithMFARawDB(t, 10, false)
	routes := raw.Routes()
	cookies, _ := noJSSession(t, auth, owner.UserID)
	original := raw.exporter
	raw.exporter = deniedExport(func(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error) {
		return nil, errors.New("private export failure")
	})
	path := "/workspaces/" + workspace.String() + "/settings/export/download"
	failed := request(routes, http.MethodGet, path, nil, cookies, nil)
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), "private export failure") {
		t.Fatalf("export failure status = %d or exposed internal error", failed.Code)
	}
	raw.exporter = original
	retry := request(routes, http.MethodGet, path, nil, cookies, nil)
	if retry.Code != http.StatusOK || !strings.Contains(retry.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("export retry status = %d", retry.Code)
	}
}

func TestAdminTokenRevocationFailureKeepsTokenActive(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceRead)
	token, err := auth.CreateAPIToken(ctx, principal, "revoke retry", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/tokens/" + token.ID.String()
	if _, err := db.Exec("CREATE TRIGGER admin_revoke_failure BEFORE UPDATE OF revoked_at ON api_tokens BEGIN SELECT RAISE(ABORT, 'private revoke failure'); END"); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {csrf}, "action": {"revoke"}}
	failed := request(raw.Routes(), http.MethodPost, path, form, cookies, nil)
	if failed.Code != http.StatusUnprocessableEntity || !strings.Contains(failed.Body.String(), "The token could not be revoked.") || strings.Contains(failed.Body.String(), "private revoke failure") || strings.Contains(failed.Body.String(), token.Secret) {
		t.Fatalf("failed token revocation status = %d or unsafe error", failed.Code)
	}
	tokens, err := auth.ListAPITokens(ctx, principal)
	if err != nil || len(tokens) != 1 || tokens[0].RevokedAt != nil {
		t.Fatal("failed revocation changed token")
	}
	if _, err := db.Exec("DROP TRIGGER admin_revoke_failure"); err != nil {
		t.Fatal(err)
	}
	retry := request(raw.Routes(), http.MethodPost, path, form, cookies, nil)
	if retry.Code != http.StatusSeeOther {
		t.Fatalf("token revocation retry status = %d", retry.Code)
	}
}
