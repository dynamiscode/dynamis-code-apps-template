package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func TestManagedOverviewDelegatedAdminGrantBoundaries(t *testing.T) {
	raw, auth, workspace, owner, _ := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	parent, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "owner@example.com", identity.ManagementGrants{
		Limits:      identity.ManagementRight{Exercise: true, Delegate: true},
		Features:    identity.ManagementRight{Exercise: true},
		Connections: identity.ManagementRight{Delegate: true},
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, parent.Secret)
	if err != nil {
		t.Fatal(err)
	}
	ownerSession, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.AcceptManagedWorkspaceInvitation(ctx, ownerSession.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Delegated", Locale: "en"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	childOwner := mustPrincipal(t, auth, owner.UserID, child, identity.InvitationsManage)
	admin := fixtureInvitedUser(t, auth, childOwner, "delegated-admin@example.com", identity.Admin)
	cookies, csrf := noJSSession(t, auth, admin)
	routes := raw.Routes()
	path := "/workspaces/" + child.String() + "/settings/managed-workspaces"

	for _, tc := range []struct{ name, field string }{
		{"exercise without delegation", "features_exercise"},
		{"delegation without exercise", "connections_delegate"},
		{"ungranted exercise", "connections_exercise"},
		{"ungranted delegation", "features_delegate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"csrf": {csrf}, "action": {"send"}, "email": {"denied@example.com"}, tc.field: {"yes"}}
			response := request(routes, http.MethodPost, path, form, cookies, nil)
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "The invitation could not be created") || strings.Contains(response.Body.String(), "/managed-invitations/") {
				t.Fatalf("denied grant: status %d or missing safe failure", response.Code)
			}
			invitations, err := auth.ListManagedWorkspaceInvitations(ctx, childOwner)
			if err != nil || len(invitations) != 0 {
				t.Fatalf("denied grant changed invitations: %v, %v", invitations, err)
			}
		})
	}
	allowed := request(routes, http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"send"}, "email": {"allowed@example.com"}, "limits_exercise": {"yes"}, "limits_delegate": {"yes"}}, cookies, nil)
	if allowed.Code != http.StatusOK || !strings.Contains(allowed.Body.String(), "/managed-invitations/") {
		t.Fatalf("allowed grant status = %d", allowed.Code)
	}
	invitations, err := auth.ListManagedWorkspaceInvitations(ctx, childOwner)
	if err != nil || len(invitations) != 1 || invitations[0].Email != "allowed@example.com" {
		t.Fatalf("allowed invitation = %v, %v", invitations, err)
	}
}

func TestManagedOverviewDeliveryRecordingFailure(t *testing.T) {
	mailer := &modeDeliveryMailer{}
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false, mailer)
	raw.publicURL = "https://example.test"
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, principal, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER reject_delivery_record BEFORE UPDATE OF delivery_failed_at ON managed_workspace_invitations BEGIN SELECT RAISE(ABORT, 'private delivery record failure'); END`); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces"
	response := request(raw.Routes(), http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"resend"}, "invitation_id": {id.EncodeKey(id.TypeManagedWorkspaceInvitation, invitation.ID)}}, cookies, nil)
	match := regexp.MustCompile(`/managed-invitations/([A-Za-z0-9_-]+)`).FindStringSubmatch(response.Body.String())
	if response.Code != http.StatusOK || len(match) != 2 || strings.Contains(response.Body.String(), "private delivery record failure") || len(mailer.messages) != 1 {
		t.Fatalf("resend status = %d, link present = %v, messages = %d", response.Code, len(match) == 2, len(mailer.messages))
	}
	if _, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret); err == nil {
		t.Fatal("resend did not invalidate old secret")
	}
	if _, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, match[1]); err != nil {
		t.Fatalf("new link unusable: %v", err)
	}
	page := request(raw.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), match[1]) || strings.Contains(page.Body.String(), invitation.Secret) || strings.Contains(page.Body.String(), "private delivery record failure") {
		t.Fatal("overview leaked invitation secret or storage failure")
	}
	if !strings.Contains(page.Body.String(), raw.catalog.Translate(i18n.English, "managed.delivery_unknown_status", nil)) {
		t.Fatal("resend with an unrecorded result did not retain unknown delivery status")
	}
}

type managedOverviewFailingMailer struct{}

func (managedOverviewFailingMailer) Send(context.Context, string, string, string) error {
	return errors.New("private mail provider failure")
}

func TestManagedOverviewFailedDeliveryAndRecording(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false, managedOverviewFailingMailer{})
	raw.publicURL = "https://example.test"
	if _, err := db.Exec(`CREATE TRIGGER reject_failed_delivery BEFORE UPDATE OF delivery_failed_at ON managed_workspace_invitations BEGIN SELECT RAISE(ABORT, 'private delivery record failure'); END`); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces"
	response := request(raw.Routes(), http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"send"}, "email": {"recipient@example.com"}}, cookies, nil)
	body := response.Body.String()
	match := regexp.MustCompile(`/managed-invitations/([A-Za-z0-9_-]+)`).FindStringSubmatch(body)
	if response.Code != http.StatusOK || len(match) != 2 || !strings.Contains(body, raw.catalog.Translate(i18n.English, "managed.delivery_failed", nil)) || strings.Contains(body, "private mail provider failure") || strings.Contains(body, "private delivery record failure") {
		t.Fatalf("failed delivery status = %d or missing safe recovery", response.Code)
	}
	if _, err := auth.BeginManagedWorkspaceInvitationReturn(context.Background(), match[1]); err != nil {
		t.Fatalf("recovery link unusable: %v", err)
	}
	page := request(raw.Routes(), http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), match[1]) || strings.Contains(page.Body.String(), "private mail provider failure") || strings.Contains(page.Body.String(), "private delivery record failure") {
		t.Fatal("overview leaked secret or failure details")
	}
	if !strings.Contains(page.Body.String(), raw.catalog.Translate(i18n.English, "managed.delivery_unknown_status", nil)) {
		t.Fatal("initial send with an unrecorded result did not retain unknown delivery status")
	}
}
