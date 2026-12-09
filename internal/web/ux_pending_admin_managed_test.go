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

func TestAdminManagedSettingsRejectStaleAndInvalidChanges(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	grants := identity.ManagementGrants{
		Limits:   identity.ManagementRight{Exercise: true},
		Features: identity.ManagementRight{Exercise: true},
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "owner@example.com", grants, identity.AuditContext{})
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
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + target.String()

	stale := request(handler, http.MethodPost, base+"/grants", url.Values{"csrf": {session.CSRFSecret}, "action": {"preview"}, "revision": {"-1"}}, cookies, nil)
	if stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), "Review the current grants and submit a new request.") {
		t.Fatalf("stale grant status = %d or missing recovery message", stale.Code)
	}
	invalid := request(handler, http.MethodPost, base+"/limits", url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "memberships": {"-1"}}, cookies, nil)
	if invalid.Code != http.StatusOK || !strings.Contains(invalid.Body.String(), "Enter a non-negative whole number") || !strings.Contains(invalid.Body.String(), `value="-1"`) {
		t.Fatalf("invalid limit status = %d or lost error/draft", invalid.Code)
	}
	view, err := auth.ManagedLimits(ctx, principal, target)
	if err != nil || view.Direct.Memberships != nil {
		t.Fatal("invalid limit changed persisted membership limit")
	}
	failed := request(handler, http.MethodPost, base+"/features", url.Values{"csrf": {session.CSRFSecret}, "action": {"restrict"}, "feature": {"not-installed"}, "revision": {"0"}}, cookies, nil)
	if failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), "The restriction could not be changed.") {
		t.Fatalf("invalid feature status = %d or missing failure message", failed.Code)
	}
}
