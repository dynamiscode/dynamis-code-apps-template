package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"golang.org/x/net/html"
)

func tokenScopeInputs(t *testing.T, body string) map[string]bool {
	t.Helper()
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	scopes := make(map[string]bool)
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "input" {
			var name, value string
			checked := false
			for _, attr := range node.Attr {
				switch attr.Key {
				case "name":
					name = attr.Val
				case "value":
					value = attr.Val
				case "checked":
					checked = true
				}
			}
			if name == "scope" {
				scopes[value] = checked
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return scopes
}

func TestPersonalTokenCoreScopesFollowCurrentRole(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, _, workspace, owner := emailWebTest(t)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.RolesCreate)
	user := fixtureInvitedUser(t, auth, principal, "core-token@example.com", identity.Member, identity.WorkspaceRead, identity.WorkspaceUpdate)
	var member identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, user).Scan(&member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/tokens"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	scopes := tokenScopeInputs(t, page.Body.String())
	if page.Code != http.StatusOK || len(scopes) != 2 {
		t.Fatalf("offered scopes = %v, status %d", scopes, page.Code)
	}
	if _, ok := scopes["workspace:read"]; !ok {
		t.Fatal("workspace:read missing")
	}
	if _, ok := scopes["workspace:update"]; !ok {
		t.Fatal("workspace:update missing")
	}
	created := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "name": {"core automation"}, "scope": {"workspace:read"}}, cookies, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("token create = %d", created.Code)
	}
	secret := extractAPITokenSecret(t, created.Body.String())
	if _, err := auth.AuthenticateAPIToken(ctx, secret, identity.WorkspaceRead, identity.AuditContext{}); err != nil {
		t.Fatalf("created token authentication = %v", err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, principal, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.AuthenticateAPIToken(ctx, secret, identity.WorkspaceRead, identity.AuditContext{}); err == nil {
		t.Fatal("token retained removed authority")
	}
	page = request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || len(tokenScopeInputs(t, page.Body.String())) != 0 {
		t.Fatalf("roleless token page = %d", page.Code)
	}
}

func TestPersonalTokenScopesFollowCurrentRole(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, _, workspace, owner := emailWebTest(t)
	ownerPrincipal := mustPrincipal(t, auth, owner.UserID, workspace, identity.RolesCreate)
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name: "Client access", Grants: []identity.RoleGrant{
			{Permission: "clients:create"},
			{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
		},
	}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, ownerPrincipal, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, ownerPrincipal, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, ownerPrincipal)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "client-token@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, workspace, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, ownerPrincipal, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/tokens"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("token page = %d, %s", page.Code, page.Body.String())
	}
	scopes := tokenScopeInputs(t, page.Body.String())
	if len(scopes) != 2 {
		t.Fatalf("offered scopes = %v, want clients:create and clients:read", scopes)
	}
	if _, ok := scopes["clients:create"]; !ok {
		t.Fatalf("clients:create missing: %v", scopes)
	}
	if _, ok := scopes["clients:read"]; !ok {
		t.Fatalf("conditional clients:read missing: %v", scopes)
	}
	if _, ok := scopes["workspace:read"]; ok {
		t.Fatalf("workspace:read offered without authority: %v", scopes)
	}
	created := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "name": {"client automation"}, "scope": {"clients:create"}}, cookies, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("token create = %d, %s", created.Code, created.Body.String())
	}
	secret := extractAPITokenSecret(t, created.Body.String())
	if _, err := auth.AuthenticateAPIToken(ctx, secret, "clients:create", identity.AuditContext{}); err != nil {
		t.Fatalf("created token authentication = %v", err)
	}
	var tokenID identity.APITokenID
	if err := db.QueryRow(`SELECT id FROM api_tokens WHERE user_id = ? AND workspace_id = ?`, user, workspace).Scan(&tokenID); err != nil {
		t.Fatal(err)
	}
	revoked := request(handler, http.MethodPost, path+"/"+tokenID.String(), url.Values{"csrf": {session.CSRFSecret}, "action": {"revoke"}}, cookies, nil)
	if revoked.Code != http.StatusSeeOther {
		t.Fatalf("token revoke = %d, %s", revoked.Code, revoked.Body.String())
	}
	if _, err := auth.AuthenticateAPIToken(ctx, secret, "clients:create", identity.AuditContext{}); err == nil {
		t.Fatal("revoked token still authenticates")
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, ownerPrincipal, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	page = request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || len(tokenScopeInputs(t, page.Body.String())) != 0 {
		t.Fatalf("roleless token page = %d, scopes=%v", page.Code, tokenScopeInputs(t, page.Body.String()))
	}
}
