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

func TestMemberTokenManagementBrowser(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, _, workspace, owner, _ := webhookWebTest(t)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	role := fixtureWorkspaceRole(t, auth, principal, identity.WorkspaceRead)
	invitation, err := auth.CreateInvitation(ctx, principal, "recipient@example.com", identity.Member, time.Hour, identity.AuditContext{}, role)
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := auth.CreateInvitedLocalUser(ctx, fixtureInvitationProof(t, auth, invitation.Secret), "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	members, err := auth.ListMembers(ctx, principal)
	if err != nil {
		t.Fatal(err)
	}
	var target identity.MemberID
	for _, member := range members {
		if member.UserID == user {
			target = member.ID
		}
	}
	if target == 0 {
		t.Fatal("recipient membership missing")
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/member-tokens"
	page := request(handler, http.MethodGet, base, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "recipient@example.com") {
		t.Fatalf("member token page = %d, %s", page.Code, page.Body.String())
	}
	var ownerMember identity.MemberID
	for _, member := range members {
		if member.UserID == owner.UserID {
			ownerMember = member.ID
		}
	}
	if ownerMember == 0 || strings.Contains(page.Body.String(), `value="`+ownerMember.String()+`"`) {
		t.Fatalf("owner must not appear as a member token target: %s", page.Body.String())
	}
	if !strings.Contains(page.Body.String(), `href="/workspaces/`+workspace.String()+`/settings/tokens"`) {
		t.Fatal("personal token settings link missing")
	}
	selfList := request(handler, http.MethodGet, base+"?member_id="+ownerMember.String(), nil, cookies, nil)
	if selfList.Code != http.StatusNotFound {
		t.Fatalf("self member token list = %d", selfList.Code)
	}
	selfCreate := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "member_id": {ownerMember.String()}, "name": {"self token"}, "scopes": {"workspace:read"}}, cookies, nil)
	if selfCreate.Code != http.StatusUnprocessableEntity || strings.Contains(selfCreate.Body.String(), "Copy this token now") {
		t.Fatalf("self member token create = %d", selfCreate.Code)
	}
	empty := request(handler, http.MethodGet, base+"?member_id="+target.String(), nil, cookies, nil)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), "No tokens for this member") {
		t.Fatalf("empty member token inventory = %d, %s", empty.Code, empty.Body.String())
	}
	rejected := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "member_id": {target.String()}, "name": {"draft token"}, "scopes": {"clients:delete"}, "expires_at": {"2099-12-31"}}, cookies, nil)
	for _, want := range []string{"Could not create the token", "Each scope must be held by both you and the member", `value="draft token"`, `value="clients:delete"`, `value="2099-12-31"`, `value="` + target.String() + `" selected`} {
		if rejected.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Body.String(), want) {
			t.Fatalf("rejected member token missing %q: %d, %s", want, rejected.Code, rejected.Body.String())
		}
	}
	if strings.Contains(rejected.Body.String(), "Copy this token now") {
		t.Fatal("rejected request displayed a token secret")
	}
	created := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "member_id": {target.String()}, "name": {"recipient token"}, "scopes": {"workspace:read"}}, cookies, nil)
	if created.Code != http.StatusOK || !strings.Contains(created.Body.String(), "Copy this token now") {
		t.Fatalf("member token create = %d", created.Code)
	}
	tokens, err := auth.ListMemberAPITokens(ctx, principal, target)
	if err != nil || len(tokens) != 1 {
		t.Fatalf("member tokens = %v, %v", tokens, err)
	}
	listed := request(handler, http.MethodGet, base+"?member_id="+target.String(), nil, cookies, nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), tokens[0].ID.String()) || strings.Contains(listed.Body.String(), "Copy this token now") {
		t.Fatalf("member token list = %d, %s", listed.Code, listed.Body.String())
	}
	if _, err := db.Exec(`UPDATE api_tokens SET created_at = 'invalid' WHERE id = ?`, tokens[0].ID); err != nil {
		t.Fatal(err)
	}
	failedList := request(handler, http.MethodGet, base+"?member_id="+target.String(), nil, cookies, nil)
	if failedList.Code != http.StatusInternalServerError || strings.Contains(failedList.Body.String(), "invalid") {
		t.Fatalf("member token list service failure = %d", failedList.Code)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET created_at = ? WHERE id = ?`, tokens[0].CreatedAt.UTC().Format(time.RFC3339Nano), tokens[0].ID); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"update", "revoke"} {
		response := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {action}, "member_id": {target.String()}, "token_id": {tokens[0].ID.String()}, "scopes": {"workspace:read"}}, cookies, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("member token %s = %d, %s", action, response.Code, response.Body.String())
		}
	}
}

func TestMemberTokenWriteOnlyConcealsTargetAndSecret(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, _, workspace, owner, _ := webhookWebTest(t)
	session := writeOnlySession(t, auth, owner, "member_tokens:manage_others", identity.WorkspaceRead)
	ownerPrincipal := mustPrincipal(t, auth, owner.UserID, workspace, identity.RolesRead)
	roles, err := auth.ListWorkspaceRoles(ctx, ownerPrincipal)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "target@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, workspace, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, ownerPrincipal, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/member-tokens"
	page := request(handler, http.MethodGet, base+"?member_id="+member.String(), nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "target@example.com") || strings.Contains(page.Body.String(), member.String()) {
		t.Fatalf("write-only page = %d, %s", page.Code, page.Body.String())
	}
	var processed string
	for _, action := range []string{"create", "update", "revoke"} {
		for _, target := range []string{member.String(), "invalid"} {
			for _, scope := range []string{"workspace:read", "clients:delete"} {
				response := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {action}, "member_id": {target}, "name": {"blind"}, "token_id": {"invalid"}, "scopes": {scope}}, cookies, nil)
				body := response.Body.String()
				if response.Code != http.StatusOK || !strings.Contains(body, "Request processed. This does not confirm whether a change was made.") || strings.Contains(body, "Copy this token now") || strings.Contains(body, "target@example.com") || strings.Contains(body, member.String()) {
					t.Fatalf("write-only %s = %d, %s", action, response.Code, body)
				}
				if processed == "" {
					processed = body
				} else if body != processed {
					t.Fatal("write-only response revealed the action outcome")
				}
			}
		}
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND workspace_id = ?`, user, workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("created token count = %d, %v", count, err)
	}
}
