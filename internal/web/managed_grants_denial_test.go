package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedGrantForgedSubmissionsAndStaleAuthority(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, _, workspace, owner := emailWebTest(t)
	var target identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Managed child", now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	const original = `{"limits":{"exercise":true}}`
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, workspace, now, original); err != nil {
		t.Fatal(err)
	}
	assertUnchanged := func() {
		t.Helper()
		var grants string
		var revision int64
		if err := db.QueryRow(`SELECT grants, grants_revision FROM managed_workspace_relationships WHERE workspace_id = ?`, target).Scan(&grants, &revision); err != nil {
			t.Fatal(err)
		}
		if grants != original || revision != 0 {
			t.Fatalf("grants changed: %s, revision %d", grants, revision)
		}
		var pending int
		if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_grant_proposals WHERE workspace_id = ? AND resolved_at IS NULL`, target).Scan(&pending); err != nil {
			t.Fatal(err)
		}
		if pending != 0 {
			t.Fatalf("unexpected pending proposals: %d", pending)
		}
	}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + target.String() + "/grants"
	ownerCookies, ownerCSRF := noJSSession(t, auth, owner.UserID)
	preview := request(handler, http.MethodPost, path, url.Values{"csrf": {ownerCSRF}, "action": {"preview"}, "revision": {"0"}}, ownerCookies, nil)
	token := regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(preview.Body.String())
	if preview.Code != http.StatusOK || len(token) != 2 {
		t.Fatalf("owner review failed: status %d", preview.Code)
	}

	member := writeOnlySession(t, auth, owner, identity.WorkspaceRead, "invitations:read")
	memberCookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	for _, action := range []string{"preview", "apply"} {
		form := url.Values{"csrf": {member.CSRFSecret}, "action": {action}, "revision": {"0"}, "review_token": {token[1]}}
		response := request(handler, http.MethodPost, path, form, memberCookies, nil)
		if response.Code != http.StatusForbidden {
			t.Fatalf("non-manager %s: status %d", action, response.Code)
		}
		assertUnchanged()
	}
	for _, tc := range []struct {
		name    string
		form    url.Values
		status  int
		message string
	}{
		{"invalid csrf", url.Values{"csrf": {"invalid"}, "action": {"apply"}, "revision": {"0"}, "review_token": {token[1]}}, http.StatusForbidden, ""},
		{"stale revision", url.Values{"csrf": {ownerCSRF}, "action": {"apply"}, "revision": {"1"}, "review_token": {token[1]}}, http.StatusOK, "This request or your authority changed"},
		{"altered draft", url.Values{"csrf": {ownerCSRF}, "action": {"apply"}, "revision": {"0"}, "review_token": {token[1]}, "features_exercise": {"yes"}}, http.StatusOK, "This request or your authority changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := request(handler, http.MethodPost, path, tc.form, ownerCookies, nil)
			if response.Code != tc.status || (tc.message != "" && !strings.Contains(response.Body.String(), tc.message)) {
				t.Fatalf("submission: status %d", response.Code)
			}
			assertUnchanged()
		})
	}

	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	invitation, err := auth.CreateInvitation(ctx, principal, "grant-admin@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	adminID, _, err := auth.CreateInvitedLocalUser(ctx, fixtureInvitationProof(t, auth, invitation.Secret), "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	adminCookies, adminCSRF := noJSSession(t, auth, adminID)
	adminReview := request(handler, http.MethodPost, path, url.Values{"csrf": {adminCSRF}, "action": {"preview"}, "revision": {"0"}}, adminCookies, nil)
	adminToken := regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(adminReview.Body.String())
	if adminReview.Code != http.StatusOK || len(adminToken) != 2 {
		t.Fatalf("admin review failed: status %d", adminReview.Code)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, adminID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	for _, role := range []identity.Role{identity.Member, identity.Admin} {
		if err := auth.ChangeMemberRole(ctx, principal, memberID, role, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	response := request(handler, http.MethodPost, path, url.Values{"csrf": {adminCSRF}, "action": {"apply"}, "revision": {"0"}, "review_token": {adminToken[1]}}, adminCookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "This request or your authority changed") {
		t.Fatalf("restored admin used stale review: status %d", response.Code)
	}
	assertUnchanged()
}
