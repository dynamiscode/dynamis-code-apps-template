package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedLimitsDraftRecoveryAndHiddenLimits(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "owner@example.com", identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: true}}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	target, err := auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Managed target", Locale: "en"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	clients, retained := int64(17), int64(42)
	if err := auth.SetManagedLimits(ctx, principal, target, identity.ManagedWorkspaceLimits{Clients: &clients, RetainedBytes: &retained}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + target.String() + "/limits"
	routes := h.Routes()
	initial, err := auth.ManagedLimits(ctx, principal, target)
	if err != nil {
		t.Fatal(err)
	}
	snapshotRevision := strconv.FormatInt(initial.Revision, 10)
	post := func(action, descendants, memberships string) string {
		t.Helper()
		response := request(routes, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {action}, "descendants": {descendants}, "memberships": {memberships}, "snapshotRevision": {snapshotRevision}}, cookies, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("post %s: status %d", action, response.Code)
		}
		return response.Body.String()
	}
	for _, invalid := range []string{"-1", "1.5", "abc", "9223372036854775808"} {
		body := post("save", invalid, "5")
		if !strings.Contains(body, "Enter a non-negative whole number") || !strings.Contains(body, `value="`+invalid+`"`) || !strings.Contains(body, `value="5"`) {
			t.Fatalf("invalid draft %q not retained with error", invalid)
		}
		if invalid == "abc" {
			for _, input := range regexp.MustCompile(`<input[^>]*>`).FindAllString(body, -1) {
				if strings.Contains(input, `name="descendants"`) && !strings.Contains(input, `type="text"`) {
					t.Fatal("browser would discard the invalid draft")
				}
			}
		}
	}
	view, err := auth.ManagedLimits(ctx, principal, target)
	if err != nil || view.Direct.Descendants != nil || view.Direct.Memberships != nil {
		t.Fatal("invalid draft changed limits", err)
	}

	if _, err := db.Exec(`CREATE TRIGGER fail_limit_update BEFORE UPDATE ON managed_workspace_limits BEGIN SELECT RAISE(ABORT, 'limit failure'); END`); err != nil {
		t.Fatal(err)
	}
	body := post("save", "3", "5")
	if !strings.Contains(body, "Limits could not be saved") || !strings.Contains(body, `value="3"`) || !strings.Contains(body, `value="5"`) {
		t.Fatal("failed save lost draft or error")
	}
	if _, err := db.Exec(`DROP TRIGGER fail_limit_update`); err != nil {
		t.Fatal(err)
	}
	if body = post("review", "3", "5"); !strings.Contains(body, `value="save"`) {
		t.Fatal("draft cannot be reviewed after failure")
	}
	if body = post("save", "3", "5"); !strings.Contains(body, "Limits saved.") {
		t.Fatal("retry did not save")
	}
	view, err = auth.ManagedLimits(ctx, principal, target)
	if err != nil {
		t.Fatal(err)
	}
	if view.Direct.Descendants == nil || *view.Direct.Descendants != 3 || view.Direct.Memberships == nil || *view.Direct.Memberships != 5 || view.Direct.Clients == nil || *view.Direct.Clients != clients || view.Direct.RetainedBytes == nil || *view.Direct.RetainedBytes != retained {
		t.Fatalf("saved limits or hidden limits incorrect: %+v", view.Direct)
	}
	snapshotRevision = strconv.FormatInt(view.Revision, 10)
	if _, err := auth.UpdateManagedWorkspaceGrants(ctx, principal, target, 0, identity.ManagementGrants{}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	body = post("save", "8", "9")
	if !strings.Contains(body, "Limits could not be saved") || !strings.Contains(body, `value="8"`) || !strings.Contains(body, `value="9"`) {
		t.Fatal("denied save lost draft or error")
	}
	var descendants, memberships int64
	if err := db.QueryRow(`SELECT descendant_workspace_limit, membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&descendants, &memberships); err != nil {
		t.Fatal(err)
	}
	if descendants != 3 || memberships != 5 {
		t.Fatal("denied save changed limits")
	}
}
