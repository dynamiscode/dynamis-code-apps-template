package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type modeDeliveryMailer struct {
	messages []string
}

func (m *modeDeliveryMailer) Send(_ context.Context, _, _, body string) error {
	m.messages = append(m.messages, body)
	return nil
}

func TestManagedCreationMailRequiresExplicitResendAfterSingleMode(t *testing.T) {
	mailer := &modeDeliveryMailer{}
	webHandler, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false, mailer)
	webHandler.publicURL = "https://example.test"
	ctx := context.Background()
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, "recipient@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces"
	invitationID := id.EncodeKey(id.TypeManagedWorkspaceInvitation, invitation.ID)
	webHandler.SetWorkspaceMode(config.WorkspaceModeSingle)
	handler := webHandler.Routes()
	for _, form := range []url.Values{
		{"csrf": {session.CSRFSecret}, "action": {"send"}, "email": {"other@example.com"}},
		{"csrf": {session.CSRFSecret}, "action": {"resend"}, "invitation_id": {invitationID}},
	} {
		if response := request(handler, http.MethodPost, path, form, cookies, nil); response.Code != http.StatusOK {
			t.Fatalf("blocked send returned %d", response.Code)
		}
	}
	pending := request(handler, http.MethodGet, path, nil, cookies, nil)
	if !strings.Contains(pending.Body.String(), "recipient@example.com") || len(mailer.messages) != 0 {
		t.Fatal("pending invitation was hidden or mail was sent in single mode")
	}
	var jobs int
	if err := db.QueryRow(`SELECT COUNT(*) FROM background_jobs WHERE kind = 'email.delivery'`).Scan(&jobs); err != nil || jobs != 0 {
		t.Fatalf("creation mail jobs = %d: %v", jobs, err)
	}
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	auth, err = identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	webHandler, err = NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	webHandler.publicURL = "https://example.test"
	webHandler.mailer = mailer
	webHandler.SetWorkspaceMode(config.WorkspaceModeMulti)
	handler = webHandler.Routes()
	request(handler, http.MethodGet, path, nil, cookies, nil)
	if len(mailer.messages) != 0 {
		t.Fatal("returning to multi mode sent mail without an explicit resend")
	}
	response := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"resend"}, "invitation_id": {invitationID}}, cookies, nil)
	if response.Code != http.StatusOK || len(mailer.messages) != 1 || !strings.Contains(mailer.messages[0], "/managed-invitations/") {
		t.Fatalf("explicit resend: HTTP %d, messages %d", response.Code, len(mailer.messages))
	}
	if _, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret); err == nil {
		t.Fatal("old invitation remained usable after resend")
	}
}
